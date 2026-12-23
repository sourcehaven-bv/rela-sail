package pages

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
)

// Screens of `ui.sail:` (/screen/<id>): an operator-defined view over a rela
// named query. The page reuses the list and board builders; only the read
// differs: it names the query and its params, and rela applies the rest
// (condition, filters, scope, ACL). rela-sail adds only what the reader asks
// for.

// namedRead is the named query a list or board reads its rows from.
type namedRead struct {
	query  string
	params map[string][]string
	// via and context narrow to one item over the query's anchor via;
	// via is -1 for none.
	via     int
	context string
	// self is the space-relative path of the page.
	self string
	// props maps a property to the query param that filters it, so a
	// replaced view's filter controls become params.
	props map[string]string
	// def is the query's definition.
	def uiconf.Query
}

// newNamedRead is the read of show's query for the page at path self.
func newNamedRead(in Input, show sailconf.Show, self string) *namedRead {
	q := in.Sail.Queries[show.Query]
	props := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(q.Params)) {
		if p := q.Params[name].Property; p != "" {
			props[p] = name
		} else if rel := q.Params[name].Relation; rel != "" {
			props[rel] = name
		}
	}
	return &namedRead{query: show.Query, params: show.ParamValues(), via: -1, self: self, props: props, def: q}
}

// controls are the filter controls of fcs the reader can use on the read:
// those on a property with a param that the screen does not preset. rela
// would refuse a filter on another property, and a preset param would
// override the reader's choice.
func (n *namedRead) controls(fcs []filterControl) []filterControl {
	return slices.DeleteFunc(fcs, func(fc filterControl) bool {
		if fc.Relation != "" {
			p := n.def.Params[n.props[fc.Relation]]
			return !n.filters(fc.Relation) || p.Relation != fc.Relation || (p.Direction == "incoming") != (fc.Direction == "incoming")
		}
		return fc.Property != "" && !n.filters(fc.Property)
	})
}

// filters reports whether a reader may filter by prop.
func (n *namedRead) filters(prop string) bool {
	name, ok := n.props[prop]
	_, preset := n.params[name]
	return ok && !preset
}

// readBy changes membership while retaining the configured presentation.
func (l *listDef) readBy(n *namedRead) { l.named = n }

// readBy makes the board read its cards through n; nil keeps the configured
// read.
func (b *boardDef) readBy(n *namedRead) {
	if n == nil {
		return
	}
	b.named = n
	b.board.Filters = n.controls(b.board.Filters)
}

// sorts reports whether a read may sort by prop: rela takes the query's
// facets, the properties of its own sort, and title. A nil n, the read of a
// configured view, may sort by any property.
func (n *namedRead) sorts(prop string) bool {
	return n == nil || prop == "title" || slices.Contains(n.def.Facets, prop) ||
		slices.ContainsFunc(n.def.Sort, func(s uiconf.SortSpec) bool { return s.Property == prop })
}

// admits reports whether the read rq can have rows with value for prop:
// rq's own filters and, on a query read, the query's filters and the params
// given. A condition of the query is not read, as on a configured view.
func (n *namedRead) admits(rq url.Values, prop, value string) bool {
	if n == nil {
		return filtersAdmit(rq, prop, value)
	}
	static, given := url.Values{}, url.Values{}
	fs := make([]staticFilter, 0, len(n.def.Filters))
	for _, f := range n.def.Filters {
		fs = append(fs, staticFilter(f))
	}
	setStatic(static, fs, "")
	for name, p := range n.def.Params {
		if vs := nonEmpty(rq["p."+name]); p.Property == prop && len(vs) > 0 {
			given["filter["+prop+"]"] = vs
			if !filtersAdmit(given, prop, value) {
				return false
			}
		}
	}
	return filtersAdmit(static, prop, value)
}

// replacingRead is the named read of the screen that replaces configured
// view id of kind, or nil when none does.
func replacingRead(in Input, kind, id string) *namedRead {
	sid := in.Sail.Replacing(kind, id)
	if sid == "" {
		return nil
	}
	return newNamedRead(in, in.Sail.Screens[sid].Show, EntryPath(kind, id))
}

// namedPassThrough are the list and board read params a query read keeps.
var namedPassThrough = []string{
	"page", "per_page", "per_group", "include", "field_verdicts", "comment_counts", "busy", "world", "group_by", "sort", "q",
	"summary", "manual_order", "presentation_list", "scope_page", "scope_tab", "anchor",
}

// apply rewrites a list or board read rq into a query read. A filter on a
// property without a param, or whose param the screen presets, stays a
// filter, which rela refuses: dropping it would show rows the user filtered
// out. Nil n returns rq unchanged.
func (n *namedRead) apply(rq url.Values) url.Values {
	if n == nil {
		return rq
	}
	out := url.Values{"query_id": {n.query}}
	for _, k := range namedPassThrough {
		if v, ok := rq[k]; ok {
			out[k] = v
		}
	}
	for k, vs := range rq {
		prop, ok := strings.CutPrefix(k, "filter[")
		if !ok {
			continue
		}
		prop, in := strings.CutSuffix(prop, "][in]")
		if !in {
			prop = strings.TrimSuffix(prop, "]")
		}
		if !n.filters(prop) {
			out[k] = vs
			continue
		}
		if in {
			vs = strings.Split(vs[0], ",")
		}
		out["p."+n.props[prop]] = vs
	}
	for k, vs := range n.params {
		out["p."+k] = vs
	}
	if n.via >= 0 {
		out.Set("via", strconv.Itoa(n.via))
		out.Set("context", n.context)
	}
	return out
}

// entry is the menu path of the page: its screen for a named read, else
// the configured view's.
func (l *listDef) entry(kind, id string) string {
	if l.named != nil {
		return l.named.self
	}
	return EntryPath(kind, id)
}

func buildScreen(ctx context.Context, in Input) (Built, error) {
	id := in.Args["id"]
	sc, ok := in.Sail.Screens[id]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	rest := in.Args["..."]
	if sc.For != "" || len(sc.Tabs) > 0 {
		return buildTabbedScreen(ctx, in, id, sc, rest)
	}
	if rest != "" || sc.Replaces != "" { // a replaced view has its own address
		return Built{}, server.ErrNotFound
	}
	if sc.Layout != nil {
		return buildAreas(ctx, in, id, sc)
	}
	b, err := buildShow(ctx, in, sc.Show, orStr(sc.Title, id),
		newNamedRead(in, sc.Show, EntryPath("screen", id)))
	if err == nil {
		pageHeader(ctx, b.Page, sc.Header)
	}
	return b, err
}

// buildTabShow builds the table or board of query tab t over the named read
// n: as the configured list or board t names, else as its show says.
func buildTabShow(ctx context.Context, in Input, t sailconf.Tab, title string, n *namedRead) (Built, error) {
	kind, id := t.Presents()
	in.Args = map[string]string{"id": id}
	switch kind {
	case "kanban":
		b, err := configuredBoard(ctx, in)
		if err != nil {
			return Built{}, err
		}
		b.readBy(n)
		return buildBoardOf(ctx, in, b)
	case "list":
		l, err := configuredList(ctx, in)
		if err != nil {
			return Built{}, err
		}
		l.readBy(n)
		lb, path, err := makeListOf(ctx, in, l)
		if err != nil {
			return Built{}, err
		}
		return listBuilt(lb, path, in), nil
	}
	return buildShow(ctx, in, t.Show, title, n)
}

// buildShow builds the table or board of show, titled title, over the
// named read n.
func buildShow(ctx context.Context, in Input, show sailconf.Show, title string, n *namedRead) (Built, error) {
	q, ok := in.Sail.Queries[show.Query]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	def, ok := schema.Entities[q.EntityType]
	if !ok || def.Plural == "" {
		return Built{}, server.ErrNotFound
	}
	id := show.Query
	base := listDef{id: id, typ: q.EntityType, plural: def.Plural, def: def, schema: schema, named: n}
	// Offer each unpinned property or relation once, in stable order. The
	// query owns the parameter names, while forms use property names.
	var controls []uiconf.FilterControl
	for _, prop := range slices.Sorted(maps.Keys(n.props)) {
		if n.filters(prop) {
			param := q.Params[n.props[prop]]
			if param.Relation != "" {
				controls = append(controls, uiconf.FilterControl{Relation: param.Relation, Direction: param.Direction})
			} else {
				controls = append(controls, uiconf.FilterControl{Property: prop})
			}
		}
	}
	base.cfg.FilterControls = controls
	if show.As == sailconf.AsBoard {
		b := &boardDef{listDef: base, id: id, col: show.Group,
			board: kanbanCfg{Title: title, Filters: base.filterControls(), CardFields: cardFields(show.Fields)}}
		return buildBoardOf(ctx, in, b)
	}
	base.cfg = v1.List{List: uiconf.List{
		EntityType: q.EntityType, Title: title, FilterControls: controls, Columns: listColumns(def.Primary, show.Fields), Sort: q.Sort,
	}}
	if show.Group != "" {
		base.cfg.GroupBy = &uiconf.ListGroupBy{Property: show.Group}
	}
	lb, path, err := makeListOf(ctx, in, &base)
	if err != nil {
		return Built{}, err
	}
	return listBuilt(lb, path, in), nil
}

// buildTabbedScreen builds only the active view. Item screens additionally
// read their anchor and start with an implicit details tab.
func buildTabbedScreen(ctx context.Context, in Input, id string, sc sailconf.Screen, rest string) (Built, error) {
	anchor, tabSeg := "", rest
	base := []string{"screen", id}
	var tabs []v1.SidebarPageTab
	if sc.For != "" {
		anchor, tabSeg, _ = strings.Cut(rest, "/")
		if anchor == "" {
			return Built{}, server.ErrNotFound
		}
		base = append(base, anchor)
		tabs = append(tabs, v1.SidebarPageTab{ID: sailconf.DetailsTab, Label: orStr(sc.Details.Label, T(ctx, "Details")), Prompt: sc.Details.Prompt})
	}
	if strings.Contains(tabSeg, "/") {
		return Built{}, server.ErrNotFound
	}
	offset := len(tabs)
	for _, t := range sc.Tabs {
		tabs = append(tabs, v1.SidebarPageTab{ID: t.ID, Label: orStr(t.Label, t.ID), Prompt: t.Prompt})
	}
	open := 0
	if tabSeg == "" {
		tabSeg = sc.Open
	}
	if tabSeg != "" {
		open = slices.IndexFunc(tabs, func(t v1.SidebarPageTab) bool { return t.ID == tabSeg })
		if open < 0 {
			return Built{}, server.ErrNotFound
		}
	}
	item, err := tabAnchor(ctx, in, uiconf.Page{PageHeader: uiconf.PageHeader{EntityType: sc.For, Label: sc.Title}}, anchor)
	if err != nil {
		return Built{}, err
	}
	title, live := orStr(item.title, id), item.live
	if b := itemBadge(in, item.schema, sc.For, item.e, sc.Badge); b != "" {
		title += " (" + b + ")"
	}
	tabRel := func(t v1.SidebarPageTab) string { return viewPath(Target{}, nil, append(base, t.ID)...) }

	// Details and configured views embed an existing page;
	// a query tab builds its own.
	var inner Built
	innerBase := ""
	embed := func(q url.Values, segs ...string) {
		for k, v := range in.Target.Query {
			if k != "world" && k != "as_of" && q.Get(k) == "" {
				q[k] = v
			}
		}
		innerPath := viewPath(in.Target, q, segs...)
		innerBase, _, _ = strings.Cut(innerPath, "?")
		inner, err = buildInner(ctx, in, innerPath)
	}
	var kind, vid string
	if open >= offset {
		kind, vid = sc.Tabs[open-offset].Embedded()
		in.relationTags = sc.Tabs[open-offset].RelationTags
	}
	switch {
	case open < offset:
		in.separateComments = slices.ContainsFunc(sc.Tabs, func(t sailconf.Tab) bool { return t.Item == "comments" })
		embed(url.Values{}, "entity", sc.For, anchor)
	case kind == "page_tab":
		pageID, tabID, _ := strings.Cut(vid, "/")
		if in.Config == nil || in.Config.Pages[pageID].EntityType != sc.For || anchor == "" {
			return Built{}, server.ErrNotFound
		}
		side, readErr := getJSON[v1.SidebarResponse](ctx, in.API, sidebarPath(in.Target.Space))
		if readErr != nil {
			return Built{}, ReadError(readErr)
		}
		tabs := side.Pages[pageID].Tabs
		i := slices.IndexFunc(tabs, func(tab v1.SidebarPageTab) bool { return tab.ID == tabID })
		if i < 0 || !scopedTab(tabs[i]) || (tabs[i].View != "list" && tabs[i].View != "kanban") {
			return Built{}, server.ErrNotFound
		}
		path, ok := tabInnerPath(in, pageID, tabs[i], sc.For, anchor)
		if !ok {
			return Built{}, server.ErrNotFound
		}
		innerBase, _, _ = strings.Cut(path, "?")
		inner, err = buildInner(ctx, in, path)
	case kind == "tool" && anchor == "":
		embed(url.Values{}, vid)
	case kind == "document":
		if in.Config == nil {
			return Built{}, server.ErrNotFound
		}
		doc, ok := in.Config.Documents[vid]
		if !ok || doc.EntityType != sc.For {
			return Built{}, server.ErrNotFound
		}
		if anchor == "" {
			embed(url.Values{}, "document", vid)
		} else {
			embed(url.Values{}, "document", vid, anchor)
		}
	case kind != "" && anchor == "":
		embed(url.Values{}, kind, vid)
	case kind == "item" && vid == "comments":
		embed(url.Values{}, "entity", sc.For, anchor, "comments")
		if errors.Is(err, server.ErrNotFound) {
			// The reader can open the item even when comments are unavailable.
			inner, err = Built{Page: admNoticePage(T(ctx, "Comments"), T(ctx, "Comments are unavailable."))}, nil
		}
	case kind == "item" && vid == "channels":
		embed(url.Values{}, "entity", sc.For, anchor, "channels")
		if errors.Is(err, server.ErrNotFound) {
			inner, err = Built{Page: admNoticePage(T(ctx, "Channels"), T(ctx, "No channels here."))}, nil
		}
	case kind == "item" && vid == "history":
		embed(url.Values{}, "history", sc.For, anchor)
	case kind == "form":
		embed(url.Values{}, "form", vid, anchor)
	case kind == "dashboard":
		embed(url.Values{"anchor": {anchor}}, "dashboard", vid)
	case kind == "gantt":
		embed(url.Values{"root": {anchor}}, "gantt", vid)
	default:
		t := sc.Tabs[open-offset]
		n := newNamedRead(in, t.Show, tabRel(tabs[open]))
		if anchor != "" {
			n.via, n.context = in.Sail.Via(t.Show.Query, t.Show.Via), anchor
		}
		inner, err = buildTabShow(ctx, in, t, title, n)
	}
	if err != nil {
		return Built{}, err
	}
	p := inner.Page
	p.Title = title
	if anchor != "" {
		p.Facts = itemFacts(in, item.schema, sc.For, item.e, in.Sail.Facts(sc.For, id))
	}
	if len(p.Blocks) == 0 && p.Lens != vocab.TypeThreadV1 && p.Lens != vocab.TypeBoardV1 {
		p.Blocks = append(p.Blocks, viewText("empty", T(ctx, "Nothing here"), T(ctx, "This view is empty.")))
	}
	tabPath := func(t v1.SidebarPageTab) string {
		var q url.Values
		if anchor == "" {
			for _, dest := range sc.Tabs {
				if dest.ID == t.ID {
					q = sharedFilters(in, sc.Tabs[open], dest)
					break
				}
			}
		}
		return viewPath(in.Target, q, append(base, t.ID)...)
	}
	// Rendering and step navigation use display order. Keep the original
	// indexes for lookups into sc.Tabs, which omits the built-in tab.
	display, active := tabs, open
	if anchor != "" && sc.Details.After != "" {
		if i := slices.IndexFunc(tabs, func(t v1.SidebarPageTab) bool { return t.ID == sc.Details.After }); i > 0 {
			display = slices.Clone(tabs)
			copy(display[:i], tabs[1:i+1])
			display[i] = tabs[0]
			active = slices.IndexFunc(display, func(t v1.SidebarPageTab) bool { return t.ID == tabs[open].ID })
		}
	}
	steps := sc.Mode == "steps"
	leadText(p, "prompt", T(ctx, "Prompt"), tabs[open].Prompt)
	if steps && p.Lens == vocab.TypeItemV1 {
		p.Blocks = slices.Insert(p.Blocks, 0, stepBar(ctx, display, active, nil, tabPath))
	}
	pageHeader(ctx, p, sc.Header)
	// Include the input blocks in the tab's range. The router otherwise
	// appends them after the tab, outside the active panel.
	if kind == "form" {
		placeForms(ctx, in.Target, &inner)
		// The screen owns the form. Dismissing a task here would leave
		// the screen, possibly returning to an unrelated page.
		next := sc.Tabs[open-offset].AfterSave
		if next == "" {
			if anchor != "" {
				next = sailconf.DetailsTab
			} else {
				next = tabs[open].ID
			}
		}
		inner.Submit = screenFormSubmit(inner.Submit, viewPath(in.Target, nil, append(base, next)...))
	}
	tabMarkup(p, display, active, nil)
	if innerBase != "" {
		outer := inSpace(in.Target.Space, tabRel(tabs[open]))
		rebaseTab(&inner, innerBase, outer)
	}
	if open < offset {
		for i, t := range sc.Tabs {
			target := inSpace(in.Target.Space, tabRel(tabs[i+offset]))
			switch t.Item {
			case "history":
				rebaseTab(&inner, viewPath(Target{Space: in.Target.Space}, nil, "history", sc.For, anchor), target)
			case "channels":
				rebaseTab(&inner, viewPath(Target{Space: in.Target.Space}, nil, "entity", sc.For, anchor, "channels"), target)
			}
		}
	}
	if kind == "item" {
		// The entity link should lead to details even when this tab opens by default.
		details := inSpace(in.Target.Space, tabRel(tabs[0]))
		rebaseTab(&inner, EntityPath(in, sc.For, anchor), details)
		for i := range p.Actions {
			if p.Actions[i].ID == "entity" {
				p.Actions[i].Label = tabs[0].Label
			}
		}
	}
	if anchor != "" {
		p.Actions = anchorCreateActions(ctx, in, sc.For, anchor, p.Actions)
	}
	p.Actions = append(p.Actions, tabActions(langOf(ctx), display, active, steps, tabPath)...)
	inner.Live = append(live, inner.Live...)
	return inner, nil
}

func screenFormSubmit(submit SubmitFunc, next string) SubmitFunc {
	return func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		o, err := submit(ctx, a, s)
		if err == nil && o != nil && o.Outcome == halyard.Stored && o.Dismiss {
			o.Dismiss = false
			if o.To == "" {
				o.To, o.Intent = next, "replace"
			}
		}
		return o, err
	}
}

// Keep a reader's search across lenses of the same query. Never carry
// pagination, lane state, or an operator preset into another tab.
func sharedFilters(in Input, from, to sailconf.Tab) url.Values {
	if from.Show.Query == "" || from.Show.Query != to.Show.Query {
		return nil
	}
	q := url.Values{}
	if term := in.Target.Query.Get("q"); term != "" {
		q.Set("q", term)
	}
	if to.List != "" || to.Kanban != "" {
		return q
	}
	for name, p := range in.Sail.Queries[to.Show.Query].Params {
		_, srcFixed := from.Show.Params[name]
		_, dstFixed := to.Show.Params[name]
		key := "filter_" + p.Property
		if p.Property != "" && !srcFixed && !dstFixed && in.Target.Query.Has(key) {
			q[key] = slices.Clone(in.Target.Query[key])
		}
	}
	return q
}

func listColumns(primary string, fields []string) []uiconf.ListColumn {
	var out []uiconf.ListColumn
	if primary != "" && !slices.Contains(fields, primary) {
		out = append(out, uiconf.ListColumn{Property: primary, Sortable: true})
	}
	for _, f := range fields {
		out = append(out, uiconf.ListColumn{Property: f, Sortable: true})
	}
	return out
}

func cardFields(fields []string) []uiconf.KanbanCardField {
	out := make([]uiconf.KanbanCardField, 0, len(fields))
	for _, f := range fields {
		out = append(out, uiconf.KanbanCardField{Property: f})
	}
	return out
}
