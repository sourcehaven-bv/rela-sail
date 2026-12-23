package pages

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// The page tabs (S9) draw a configured page, `/p/<page>[/<entity>]/<tab>`:
// the open tab's view is built by its own route and embedded under a
// tab@1 markup; the other tabs are empty tab@1 markup with a navigation
// action that opens them. The page keeps the embedded view's lens
// (vocabulary section 1, tabbed pages). The tabs come from rela's
// `_sidebar`, which leaves out the tabs the user may not see.

func buildTabs(ctx context.Context, in Input) (Built, error) {
	if err := viewRequireConfig(in); err != nil {
		return Built{}, err
	}
	id := in.Args["id"]
	cfg, ok := in.Config.Pages[id]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	anchor, rest, ok := tabRoute(in.Args["..."], cfg.EntityType != "")
	if !ok {
		return Built{}, server.ErrNotFound
	}
	var side v1.SidebarResponse
	if err := in.API.Do(ctx, "GET", viewAPIPath(nil, source.Read{}, "_sidebar"), nil, &side); err != nil {
		return Built{}, viewErrorf("sidebar", err)
	}
	sp, ok := side.Pages[id]
	if !ok || len(sp.Tabs) == 0 {
		return Built{}, server.ErrNotFound
	}
	tabs := sp.Tabs
	open := 0
	if len(rest) == 1 {
		open = slices.IndexFunc(tabs, func(t v1.SidebarPageTab) bool { return t.ID == rest[0] })
		if open < 0 {
			return Built{}, server.ErrNotFound
		}
	}
	tab := tabs[open]

	item, err := tabAnchor(ctx, in, cfg, anchor)
	if err != nil {
		return Built{}, err
	}
	title, live := item.title, item.live

	tabPath := func(t v1.SidebarPageTab) string {
		segs := []string{"p", id}
		if anchor != "" {
			segs = append(segs, anchor)
		}
		return viewPath(in.Target, nil, append(segs, t.ID)...)
	}
	innerPath, ok := tabInnerPath(in, id, tab, cfg.EntityType, anchor)
	if !ok {
		return Built{}, server.ErrNotFound
	}
	var inner Built
	if tab.Walk && sp.Mode == "steps" && tab.View == "list" {
		inner, err = walkStep(ctx, in, tab, innerPath, tabPath(tab))
	} else {
		inner, err = buildInner(ctx, in, innerPath)
	}
	if err != nil {
		return Built{}, err
	}
	p := inner.Page
	p.Title = title
	if item.e != nil {
		p.Facts = itemFacts(in, item.schema, cfg.EntityType, item.e, in.Sail.Facts(cfg.EntityType, ""))
	}
	// An empty board still has its lanes. A text sibling invalidates the board lens.
	if len(p.Blocks) == 0 && p.Lens != vocab.TypeBoardV1 {
		p.Blocks = append(p.Blocks, viewText("empty", T(ctx, "Nothing here"), T(ctx, "This view is empty.")))
	}

	// Steps: the prompt above the view, and Back and Next.
	done := map[string]bool{}
	if sp.Mode == "steps" {
		if tab.Prompt != "" && p.Lens != vocab.TypeItemV1 {
			leadText(p, "prompt", T(ctx, "Prompt"), tab.Prompt)
		}
		if slices.ContainsFunc(tabs, func(t v1.SidebarPageTab) bool { return t.DoneCheck }) {
			done = pageStatus(ctx, in, id, anchor)
		}
	}

	// On an item the step bar and the prompt lead the page, before the
	// header (vocabulary 1, Lead).
	if sp.Mode == "steps" && p.Lens == vocab.TypeItemV1 {
		leadText(p, "prompt", T(ctx, "Prompt"), tab.Prompt)
		p.Blocks = slices.Insert(p.Blocks, 0, stepBar(ctx, tabs, open, done, tabPath))
	}
	pageHeader(ctx, p, cfg.Header)
	tabMarkup(p, tabs, open, done)

	// Inner navigation to the inner view itself stays on this tab.
	innerBase, _, _ := strings.Cut(innerPath, "?")
	outerBase, _, _ := strings.Cut(tabPath(tab), "?")
	rebaseTab(&inner, innerBase, outerBase)
	if anchor != "" && cfg.EntityType != "" {
		p.Actions = anchorCreateActions(ctx, in, cfg.EntityType, anchor, p.Actions)
	}
	p.Actions = append(p.Actions, tabActions(langOf(ctx), tabs, open, sp.Mode == "steps", tabPath)...)
	live = append(live, inner.Live...)
	return Built{Page: p, Live: live, Submit: inner.Submit}, nil
}

// pageHeaderBlock is the id of a configured page's `header:` text.
const pageHeaderBlock = "page:header"

// pageHeader puts the page's `header:` Markdown below its title as text@1;
// clients render it without raw HTML (vocabulary 15). On another lens it
// leads the page, before the tabs. On an item it follows the subject and
// its notices, so the type notice stays first. Empty md adds nothing.
func pageHeader(l any, p *halyard.Page, md string) {
	if strings.TrimSpace(md) == "" {
		return
	}
	if p.Lens != vocab.TypeItemV1 {
		leadText(p, pageHeaderBlock, T(l, "About"), md)
		return
	}
	at := slices.IndexFunc(p.Blocks, func(b halyard.Block) bool { return b.ID == p.Subject })
	if at < 0 {
		leadText(p, pageHeaderBlock, T(l, "About"), md)
		return
	}
	at++
	for at < len(p.Blocks) && (p.Blocks[at].ID == typeNoticeBlock || p.Blocks[at].ID == noticeBlock) {
		at++
	}
	b := halyard.Block{ID: pageHeaderBlock, Type: vocab.TypeTextV1, Label: T(l, "About"),
		Props: vocab.TextV1{Text: md, Markdown: md}.Encode()}
	p.Blocks = slices.Insert(p.Blocks, at, b)
}

// tabView is the route path and query of the view a tab shows.
func tabView(t v1.SidebarPageTab, entityType, anchor string) ([]string, url.Values, bool) {
	q := url.Values{}
	root := anchor != "" && t.Scope == "root"
	switch t.View {
	case "list", "kanban", "calendar", "gantt":
		if t.Target == "" {
			return nil, nil, false
		}
		if t.View == "gantt" && root {
			q.Set("root", anchor)
		}
		return []string{t.View, t.Target}, q, true
	case "document":
		if root {
			return []string{"document", t.Target, anchor}, q, true
		}
		return []string{"document", t.Target}, q, true
	case "dashboard":
		if root {
			q.Set("anchor", anchor)
		}
		if t.Target == "" {
			return []string{"dashboard"}, q, true
		}
		return []string{"dashboard", t.Target}, q, true
	case "detail":
		if anchor == "" {
			return nil, nil, false
		}
		return []string{"entity", entityType, anchor}, q, true
	}
	return nil, nil, false
}

// buildInner builds the page at path with the routes of the table, except
// page tabs, which do not nest.
func buildInner(ctx context.Context, in Input, path string) (Built, error) {
	t, err := ParseTarget(path)
	if err != nil {
		return Built{}, err
	}
	if len(t.Segs) > 0 && t.Segs[0] == "p" {
		return Built{}, server.ErrNotFound
	}
	for _, r := range Routes() {
		if args, ok := matchPattern(r.Pattern, t.Segs); ok {
			sub := in
			sub.Target, sub.Args = t, args
			return r.Build(ctx, sub)
		}
	}
	return Built{}, server.ErrNotFound
}

// rebaseTab keeps self-navigation inside a tab, including destinations
// returned after saving a filter or changing a preset. Other links keep
// their original destinations.
func rebaseTab(inner *Built, from, to string) {
	for i := range inner.Page.Actions {
		a := &inner.Page.Actions[i]
		a.To = rebase(a.To, from, to)
	}
	if submit := inner.Submit; submit != nil {
		inner.Submit = func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
			o, err := submit(ctx, a, s)
			if o != nil {
				o.To = rebase(o.To, from, to)
			}
			return o, err
		}
	}
}

// rebase moves a path under from (exactly, or followed by a query) to to.
func rebase(p, from, to string) string {
	if p == from {
		return to
	}
	if rest, ok := strings.CutPrefix(p, from+"?"); ok {
		return to + "?" + rest
	}
	return p
}

// pageStatus reads which steps are done; an error reads as none.
func pageStatus(ctx context.Context, in Input, page, anchor string) map[string]bool {
	q := url.Values{"page": {page}}
	if anchor != "" {
		q.Set("entity", anchor)
	}
	var res v1.PageStatusResponse
	if err := in.API.Do(ctx, "GET", viewAPIPath(q, in.Target.Read, "_page_status"), nil, &res); err != nil {
		return nil
	}
	out := map[string]bool{}
	for id, s := range res.Steps {
		out[id] = s.Done
	}
	return out
}

// tabRoute splits the rest of a page path into the anchor (on an entity
// page) and the tab id, which may be absent.
func tabRoute(rest string, entity bool) (anchor string, tab []string, ok bool) {
	var segs []string
	if rest != "" {
		segs = strings.Split(rest, "/")
	}
	if entity {
		if len(segs) == 0 {
			return "", nil, false
		}
		anchor, segs = segs[0], segs[1:]
	}
	return anchor, segs, len(segs) <= 1
}

// anchorItem is the title of a page and, on an entity page, the entity it is
// about, the schema and the entity's live subscription.
type anchorItem struct {
	title  string
	e      *v1.Entity
	schema *v1.Schema
	live   []uihost.LiveSub
}

// tabAnchor reads the title of a page and, on an entity page, its anchor.
// The anchor is read like any entity: hidden and missing alike are not
// found.
func tabAnchor(ctx context.Context, in Input, cfg uiconf.Page,
	anchor string) (anchorItem, error) {
	title := cfg.Label
	if anchor == "" {
		return anchorItem{title: title}, nil
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return anchorItem{}, ReadError(err)
	}
	def, known := schema.Entities[cfg.EntityType]
	if !known || def.Plural == "" {
		return anchorItem{}, server.ErrNotFound
	}
	e, err := in.Reads.Entity(ctx, def.Plural, anchor, in.Target.Read)
	if err != nil {
		return anchorItem{}, ReadError(err)
	}
	if e.Title != "" && e.Title != e.ID {
		title = e.Title
	}
	if b := viewValue(e.Properties[cfg.Badge]); cfg.Badge != "" && b != "" {
		title += " (" + b + ")"
	}
	return anchorItem{title: title, e: e, schema: schema,
		live: []uihost.LiveSub{{Key: "anchor", Path: source.EntityPath(def.Plural, anchor, in.Target.Read)}}}, nil
}

// tabMarkup puts a tab@1 per tab before p's markup. The open tab holds the
// view, and the view's root markup moves under it. The page's lead stays
// before the tabs, at the root.
func tabMarkup(p *halyard.Page, tabs []v1.SidebarPageTab, open int, done map[string]bool) {
	n := leadLen(p)
	openID := "tab:" + tabs[open].ID
	for i := range p.Markup {
		if p.Markup[i].Parent == "" {
			p.Markup[i].Parent = openID
		}
	}
	marks := make([]halyard.Markup, 0, len(tabs)+len(p.Markup))
	for i, t := range tabs {
		label := t.Label
		if done[t.ID] {
			label += " (done)"
		}
		m := halyard.Markup{ID: "tab:" + t.ID, Kind: vocab.TypeTabV1, Label: label,
			Props: vocab.TabV1{Count: -1, Open: i == open}.Encode()}
		switch {
		case n == len(p.Blocks):
		case i == open:
			m.Start, m.End = p.Blocks[n].ID, p.Blocks[len(p.Blocks)-1].ID
		case i < open:
			m.At = p.Blocks[n].ID
		}
		marks = append(marks, m)
	}
	p.Markup = append(marks, p.Markup...)
}

// stepBar is the numbered steps@1 of a steps page (vocabulary 11.7): one
// step per tab, the open one current, a step whose done check holds done,
// each a link to its tab.
func stepBar(l any, tabs []v1.SidebarPageTab, open int, done map[string]bool, path func(v1.SidebarPageTab) string) halyard.Block {
	steps := make([]vocab.Step, 0, len(tabs))
	for i, t := range tabs {
		st := vocab.StepStateTodo
		switch {
		case i == open:
			st = vocab.StepStateCurrent
		case done[t.ID]:
			st = vocab.StepStateDone
		}
		steps = append(steps, vocab.Step{Label: t.Label, State: st, Path: path(t)})
	}
	return halyard.Block{ID: "steps", Type: vocab.TypeStepsV1, Label: T(l, "Steps"),
		Props: vocab.StepsV1{Numbered: true, Steps: steps}.Encode()}
}

// tabActions open the other tabs and, on a steps page, the previous and
// next step.
func tabActions(l Lang, tabs []v1.SidebarPageTab, open int, steps bool, path func(v1.SidebarPageTab) string) []halyard.Action {
	var out []halyard.Action
	for i, t := range tabs {
		if i == open {
			continue
		}
		out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "tab:" + t.ID, Label: t.Label,
			Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: "tab:" + t.ID}}, To: path(t)})
	}
	if !steps {
		return out
	}
	pageScope := halyard.Scope{Level: halyard.LevelPage}
	if open > 0 {
		out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "step:back", Label: T(l, "Back"), Key: "PageUp", Scope: pageScope,
			To: path(tabs[open-1])})
	}
	if open < len(tabs)-1 {
		out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "step:next", Label: T(l, "Next"), Key: "PageDown", Weight: "main",
			Scope: pageScope, To: path(tabs[open+1])})
	}
	return out
}

func scopedTab(tab v1.SidebarPageTab) bool {
	return tab.Scope == "relation" || tab.Scope == "along"
}

// tabInnerPath is the path of the view a tab embeds: the tab's view with
// the page's query and, on a relation tab of an entity page, the scope.
func tabInnerPath(in Input, page string, tab v1.SidebarPageTab, entityType, anchor string) (string, bool) {
	segs, q, ok := tabView(tab, entityType, anchor)
	if !ok {
		return "", false
	}
	for k, v := range in.Target.Query {
		if k != "world" && k != "as_of" && q.Get(k) == "" {
			q[k] = v
		}
	}
	if anchor != "" && scopedTab(tab) {
		q.Set("scope_page", page)
		q.Set("scope_tab", tab.ID)
		q.Set("anchor", anchor)
	}
	return viewPath(in.Target, q, segs...), true
}

// anchorCreateActions replaces the space-wide Create menu of the inner view
// of a page about entity typ/anchor with the anchor's contextual one, as
// the SPA offers it (B-24). A failed read keeps the actions as they are.
func anchorCreateActions(ctx context.Context, in Input, typ, anchor string, actions []halyard.Action) []halyard.Action {
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return actions
	}
	view, err := readView(ctx, in.API, typ, anchor, source.Read{})
	if err != nil {
		return actions
	}
	out := slices.DeleteFunc(actions, func(a halyard.Action) bool {
		return strings.HasPrefix(a.ID, "create:") && a.Props["menu"] == T(in, "Create")
	})
	var side *v1.SidebarResponse
	if in.Target.Space != "" {
		side, _ = getJSON[v1.SidebarResponse](ctx, in.API, sidebarPath(in.Target.Space))
	}
	return append(out, contextCreateActions(in, schema, side, view.Create, typ, anchor)...)
}

// A walk reads one list member at a time. Resolve the visible tab and the
// reader's current position before fetching any entity named by a deep link.
func walkStep(ctx context.Context, in Input, tab v1.SidebarPageTab, inner, outer string) (Built, error) {
	target, err := ParseTarget(inner)
	if err != nil {
		return Built{}, err
	}
	sub := in
	sub.Target = target
	sub.Args = map[string]string{"id": tab.Target}
	l, err := configuredList(ctx, sub)
	if err != nil {
		return Built{}, err
	}
	q := url.Values{}
	if scopedTab(tab) {
		setPageScope(q, target.Query)
	}
	rq := l.restQuery(q, target.Read.World)
	if l.orderedTab(sub) {
		rq.Del("sort")
	}
	rq.Set("per_page", "1")
	path := apiPath(rq, l.plural)
	live := uihost.LiveSub{Key: "walk", Path: path}
	id := target.Query.Get("item")
	if id == "" {
		first, err := getJSON[listRead](ctx, in.API, path)
		if err != nil {
			return Built{}, ReadError(err)
		}
		if len(first.Data) == 0 {
			return Built{Page: admNoticePage(T(ctx, "Steps"), T(ctx, "This view is empty.")), Live: []uihost.LiveSub{live}}, nil
		}
		id = rowAddr(&first.Data[0])
	}
	scope := scopeDescriptor{Source: "list", Type: l.typ, ListID: l.id, Sort: rq.Get("sort"), QueryScope: l.scope, Filters: staticParams(l.static), ScopePage: q.Get("scope_page"), ScopeTab: q.Get("scope_tab"), Anchor: q.Get("anchor")}
	pos := readPosition(ctx, in.API, id, scope, target.Read.World)
	if pos == nil || pos.Current < 1 || pos.Total < pos.Current {
		page := admNoticePage(T(ctx, "Steps"), T(ctx, "This item is unavailable in this step."))
		page.Actions = append(page.Actions, pageNav("walk:first", T(ctx, "First item"), outer))
		return Built{Page: page, Live: []uihost.LiveSub{live}}, nil
	}
	b, err := buildInner(ctx, in, viewPath(in.Target, nil, "entity", l.typ, id))
	if err != nil {
		return Built{}, err
	}
	b.Live = append(b.Live, live)
	p := b.Page
	leadText(p, "walk:position", T(ctx, "Progress"), Tf(ctx, "Item %d of %d", pos.Current, pos.Total))
	for _, nav := range []struct {
		id, label string
		ref       *positionRef
	}{{"walk:prev", T(ctx, "Previous item"), pos.Prev}, {"walk:next", T(ctx, "Next item"), pos.Next}} {
		if nav.ref == nil {
			continue
		}
		u, _ := url.Parse(outer)
		v := u.Query()
		v.Set("item", orStr(nav.ref.Address, nav.ref.ID))
		u.RawQuery = v.Encode()
		p.Actions = append(p.Actions, pageNav(nav.id, nav.label, u.String()))
	}
	return b, nil
}
