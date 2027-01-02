package pages

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// The side page (design section 3): the sidebar as a `nav@1` page at
// /_side and /s/<space>/_side. Its structure comes from rela's
// GET /_sidebar, which is the same for every principal; badges come from
// GET /_nav_status and generated entries from GET /_nav_items, both per
// principal. The mapper counts nothing itself.

// sideEntitiesPage is how many rows an `entities:` entry lists, as in the
// SPA (useNavEntities).
const sideEntitiesPage = 100

// sideBuild is one side page build: what it read and the page it grows.
type sideBuild struct {
	ctx    context.Context
	in     Input
	space  string
	schema *v1.Schema
	sb     *v1.SidebarResponse
	piles  []v1.PileSummary
	status map[string]v1.NavStatus
	items  map[string]v1.NavItemList

	ids   ids
	page  *halyard.Page
	live  []uihost.LiveSub
	runs  map[string]string // run action id to config action id
	parts int
	// subs are the indexes in page.Markup of the nested groups of the
	// section being built; section gives them their parent.
	subs []int
	// numbered are the entry actions of the top-level view entries of the
	// navigation (not in a group), in sidebar order; the first nine get the
	// keys 1 to 9 (core 10.4). top is set while those are built.
	numbered []string
	top      bool
}

type appLibraryKey struct{}

// WithAppLibrary marks embedded documents whose settings and connections
// are managed by the native app library. This only changes presentation.
func WithAppLibrary(ctx context.Context) context.Context {
	return context.WithValue(ctx, appLibraryKey{}, true)
}

func buildSide(ctx context.Context, in Input) (Built, error) {
	space := in.Target.Space
	sb, err := getJSON[v1.SidebarResponse](ctx, in.API, sidebarPath(space))
	if err != nil {
		return Built{}, ReadError(err)
	}
	if sb.Space != "" {
		space = sb.Space
	}
	b := &sideBuild{
		ctx: ctx, in: in, space: space, sb: sb, ids: ids{}, runs: map[string]string{},
		page: &halyard.Page{Title: orStr(sb.App.Name, "rela"), Lens: vocab.TypeNavV1, Blocks: []halyard.Block{}},
	}
	if err := b.readExtras(); err != nil {
		return Built{}, err
	}
	// Named navigation and the piles section must reflect the same
	// principal-specific list, even when access has just been lost.
	if sb.PilesAvailable {
		b.watch("piles", "/api/v1/_piles")
		if pl, err := getJSON[v1.PileList](ctx, in.API, "/api/v1/_piles"); err == nil {
			b.piles = pl.Piles
		}
	}
	b.addSwitch()
	b.addReadOnly()
	b.addPinned()
	b.addSailMenu()
	if err := b.addGroups(); err != nil {
		return Built{}, err
	}
	if !b.configured() {
		b.addViews()
	}
	b.addPiles()
	b.addFooter()
	b.addQuick()
	b.addCommands()
	b.addKeys()
	return Built{Page: b.page, Live: b.live, Submit: b.submit}, nil
}

func orStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// readExtras reads the badges and generated entries when the sidebar has
// entries that use them.
func (b *sideBuild) readExtras() error {
	hasStatus, hasItems := false, false
	for _, g := range b.sb.Navigation {
		hasItems = hasItems || g.ItemsKey != ""
		for _, it := range g.Items {
			hasStatus = hasStatus || it.StatusKey != ""
		}
	}
	if hasStatus {
		st, err := getJSON[v1.NavStatusResponse](b.ctx, b.in.API, navStatusPath(b.space))
		if err != nil {
			return ReadError(err)
		}
		b.status = st.Items
		b.watch("nav_status", navStatusPath(b.space))
	}
	if hasItems {
		ni, err := getJSON[v1.NavItemsResponse](b.ctx, b.in.API, navItemsPath(b.space))
		if err != nil {
			return ReadError(err)
		}
		b.items = ni.Items
		b.watch("nav_items", navItemsPath(b.space))
	}
	return nil
}

// href is a sidebar href in the page's space; empty when h breaks the
// core 10.1 path rules, so the entry gets no action.
func (b *sideBuild) href(h string) string {
	if !validPath(h) {
		return ""
	}
	return inSpace(b.space, h)
}

// item adds one nav entry, a record@1 block, with a navigation action to
// `to`. A badge of 0 or more is a Count field, which the nav lens draws
// as a badge; -1 is none. tone colours the entry and its badge.
func (b *sideBuild) item(base, label, icon, to string, badge int, tone string) string {
	return b.itemLabeled(base, label, icon, to, badge, tone, "", "")
}

// itemLabeled is item with a badge text, such as "2 te laat", drawn in
// place of the count.
func (b *sideBuild) itemLabeled(base, label, icon, to string, badge int, tone, badgeLabel, initial string) string {
	id := b.ids.next(base)
	r := rec{Tone: tone, Icon: icon}
	r.field("initial", T(b.in, "Initial"), initial)
	if badge >= 0 {
		r.field("count", T(b.in, "Count"), orStr(badgeLabel, strconv.Itoa(badge)))
	}
	b.page.Blocks = append(b.page.Blocks, r.block(id, label))
	if to != "" && validPath(to) {
		b.page.Actions = append(b.page.Actions, navAction("go:"+id, label, id, to))
	}
	return id
}

// itemAt is item with an external href (vocabulary section 15), and
// nested one level under the entry before it when sub is set: in an
// unlabelled group@1 that indents its entries (vocabulary 11.1).
func (b *sideBuild) itemAt(base, label, icon, to string, sub bool, href string) string {
	id := b.item(base, label, icon, to, -1, "")
	last := &b.page.Blocks[len(b.page.Blocks)-1]
	r := rec{Icon: icon, Href: href}
	last.Props, last.Decor = r.props(), r.decor()
	if !sub {
		return id
	}
	prev := ""
	if n := len(b.page.Blocks); n > 1 {
		prev = b.page.Blocks[n-2].ID
	}
	if k := len(b.subs); k > 0 && b.page.Markup[b.subs[k-1]].End == prev {
		b.page.Markup[b.subs[k-1]].End = id
		return id
	}
	b.subs = append(b.subs, len(b.page.Markup))
	b.page.Markup = append(b.page.Markup, halyard.Markup{ID: "sub:" + id, Kind: vocab.TypeGroupV1,
		Start: id, End: id, Props: vocab.GroupV1{Count: -1}.Encode()})
	return id
}

// externalHref is h when it is an absolute path or an http(s) URL without
// credentials in it, else "". A client opens it in the browser.
func externalHref(h string) string {
	if h == "" || strings.ContainsAny(h, "\x00\r\n") {
		return ""
	}
	if strings.HasPrefix(h, "/") && !strings.HasPrefix(h, "//") {
		return h
	}
	u, err := url.Parse(h)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return h
}

// section closes a group@1 over the blocks from first to the end, with
// the nested groups built since the last section inside it. A section
// over no block is left out, as the SPA leaves out an empty group.
func (b *sideBuild) section(label string, first int) string {
	subs := b.subs
	b.subs = nil
	if first >= len(b.page.Blocks) {
		return ""
	}
	b.parts++
	id := "part:" + strconv.Itoa(b.parts)
	m := halyard.Markup{
		ID: id, Kind: vocab.TypeGroupV1, Label: label,
		Start: b.page.Blocks[first].ID, End: b.page.Blocks[len(b.page.Blocks)-1].ID,
		Props: vocab.GroupV1{Count: -1}.Encode(),
	}
	at := len(b.page.Markup)
	for _, i := range subs {
		b.page.Markup[i].Parent = id
		at = min(at, i)
	}
	b.page.Markup = slices.Insert(b.page.Markup, at, m)
	return id
}

func (b *sideBuild) addSwitch() {
	if len(b.sb.Spaces) == 0 {
		return
	}
	sw := vocab.PlacesV1{Selected: -1}
	label := ""
	for _, sp := range b.sb.Spaces {
		home := sp.Home
		if home == "" || !strings.HasPrefix(home, "/") {
			home = "/dashboard"
		}
		path := inSpace(sp.ID, home)
		if !validPath(path) {
			continue
		}
		if sp.ID == b.space {
			sw.Selected, label = int64(len(sw.Options)), orStr(sp.Label, sp.ID)
		}
		sw.Options = append(sw.Options, vocab.Option{Label: orStr(sp.Label, sp.ID), Path: path})
	}
	if len(sw.Options) < 2 {
		return
	}
	b.page.Blocks = append(b.page.Blocks, halyard.Block{
		ID: "spaces", Type: vocab.TypePlacesV1, Label: orStr(label, T(b.in, "Space")), Props: sw.Encode(),
	})
}

// addReadOnly puts a banner on top when the workspace takes no writes.
func (b *sideBuild) addReadOnly() {
	var ts struct {
		Status string `json:"status"`
	}
	if err := b.in.API.Do(b.ctx, http.MethodGet, "/api/v1/_tenant", nil, &ts); err != nil {
		return
	}
	if ts.Status != "read_only" {
		return
	}
	first := len(b.page.Blocks)
	b.item("readonly", T(b.in, "Read-only workspace"), "lock", "", -1, vocab.ToneWarning)
	b.section("", first)
}

// addPinned adds the built-in rows above the config groups: Search, Inbox,
// Analysis and Audit.
func (b *sideBuild) addPinned() {
	first := len(b.page.Blocks)
	if !b.hiddenRow("search") {
		b.item("search", T(b.in, "Search"), "search", b.href("/search"), -1, "")
	}
	if len(b.in.Config.Channels) > 0 && !b.hiddenRow("inbox") {
		badge, tone := -1, ""
		if sum, err := getJSON[v1.InboxSummary](b.ctx, b.in.API, inboxSummaryPath); err == nil {
			if n := sum.Waiting + sum.Mentions + sum.UnreadChannels; n > 0 {
				badge, tone = n, vocab.ToneActive
			}
			b.watch("inbox", inboxSummaryPath)
		}
		b.item("inbox", T(b.in, "Inbox"), "inbox", b.href("/inbox"), badge, tone)
	}
	if b.hasFlows() {
		if !b.hiddenRow("flow_tasks") {
			b.item("flow-tasks", T(b.in, "Flow tasks"), "list", b.href("/flows/tasks"), -1, "")
		}
		if !b.hiddenRow("flow_runs") {
			b.item("flow-runs", T(b.in, "Flow runs"), "flow", b.href("/flows/runs"), -1, "")
		}
	}
	if !b.hiddenRow("analysis") {
		b.item("analysis", T(b.in, "Analysis"), "bell", b.href("/analyze"), -1, "")
	}
	if b.sb.Audit.Global {
		b.item("audit", T(b.in, "Audit"), "clock", b.href("/audit"), -1, "")
	}
	b.section("", first)
}

// hasFlows reports whether the user may see any flow: GET /_flows lists
// one. A server without flows answers 404, which reads as none.
func (b *sideBuild) hasFlows() bool {
	var res struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := b.in.API.Do(b.ctx, http.MethodGet, "/api/v1/_flows", nil, &res); err != nil {
		return false
	}
	b.watch("flows", "/api/v1/_flows")
	return len(res.Data) > 0
}

func (b *sideBuild) hiddenRow(row string) bool {
	for _, r := range b.sb.HiddenBuiltins {
		if string(r) == row {
			return true
		}
	}
	return false
}

// addGroups adds one group@1 per sidebar group, with `entities:` entries
// and generated groups expanded as the SPA expands them.
func (b *sideBuild) addGroups() error {
	for gi, g := range b.sb.Navigation {
		first := len(b.page.Blocks)
		if g.ItemsKey != "" {
			b.addGenerated(g)
		} else {
			b.top = g.Group == ""
			for _, it := range g.Items {
				if err := b.addItem(it); err != nil {
					return err
				}
			}
			b.top = false
		}
		part := b.section(g.Group, first)
		if part == "" && g.ItemsCreate != nil {
			// A generated group that offers a create stays, since its "+" is
			// how the first entry gets made.
			b.item("empty:"+strconv.Itoa(gi), T(b.in, "Nothing here yet"), "", "", -1, "")
			part = b.section(g.Group, first)
		}
		if part != "" && g.ItemsCreate != nil && g.ItemsCreate.Form != "" && !b.readOnly() {
			b.page.Actions = append(b.page.Actions, halyard.Action{Kind: halyard.KindOpen,
				ID: "new:" + part, Label: Tf(b.in, "New %s", g.ItemsCreate.Label),
				Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: part}},
				To:    b.href(spaceCreatePath(EntryPath("form", g.ItemsCreate.Form), b.sb)), Intent: "task",
			})
		}
	}
	return nil
}

func (b *sideBuild) readOnly() bool { return isViewer(b.ctx) }

// addItem adds one configured entry.
func (b *sideBuild) addItem(it v1.SidebarItem) error {
	switch {
	case it.Entities != nil:
		return b.addEntities(it)
	case it.Action != "":
		id := b.item("action:"+it.Action, it.Label, iconOf(it.Icon), "", -1, "")
		run := "run:" + id
		b.runs[run] = it.Action
		b.page.Actions = append(b.page.Actions, halyard.Action{
			ID: run, Label: it.Label, Kind: halyard.KindSubmit,
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: id}},
		})
		b.classAction(id, run)
	case it.Pile != "":
		if !slices.ContainsFunc(b.piles, func(p v1.PileSummary) bool {
			return p.ID == it.Pile || p.Key == it.Pile || strings.EqualFold(p.Name, it.Pile)
		}) {
			return nil
		}
		id := b.item("pile-name:"+it.Pile, it.Label, orStr(iconOf(it.Icon), "archive"),
			b.href("/pile/"+url.PathEscape(it.Pile)), -1, "")
		b.setMain(id, it.Weight)
	case it.Href != "":
		badge, tone, badgeLabel := -1, "", ""
		if st, ok := b.status[it.StatusKey]; ok && it.StatusKey != "" {
			badge, tone, badgeLabel = st.Count, toneOf(st.Tone), st.Label
		}
		icon := iconOf(it.Icon)
		if icon == "" {
			icon = iconOf(it.DerivedIcon)
		}
		if icon == "" {
			icon = hrefIcon(it.Href)
		}
		id := b.itemLabeled("href:"+it.Href, it.Label, icon, b.href(it.Href), badge, tone, badgeLabel, "")
		if b.top && isViewHref(it.Href) {
			b.numbered = append(b.numbered, "go:"+id)
		}
		if it.Flyout != nil {
			// `open: flyout`, such as "Mijn taken": the view opens in the
			// flyout region, and its rows open beside it there. A client
			// without flyout@1 opens it as a screen (core 10.2.3).
			b.inPeek("go:" + id)
			return nil
		}
		b.setMain(id, it.Weight)
	}
	return nil
}

// addSailMenu adds the operator's `ui.sail.menu` as the first section:
// one entry per screen.
func (b *sideBuild) addSailMenu() {
	if len(b.in.Sail.Menu) == 0 {
		return
	}
	first := len(b.page.Blocks)
	for _, m := range b.in.Sail.Menu {
		sc := b.in.Sail.Screens[m.Screen]
		to := EntryPath("screen", m.Screen)
		if kind, id, ok := strings.Cut(sc.Replaces, ":"); ok {
			to = EntryPath(kind, id)
		}
		id := b.item("sail:"+m.Screen, orStr(m.Label, orStr(sc.Title, m.Screen)), orStr(iconOf(m.Icon), "list"),
			b.href(to), -1, "")
		b.setMain(id, m.Weight)
	}
	b.section("", first)
}

// addViews adds the dashboard and every configured view, one section per
// kind, for a project whose config has no `navigation:`, so the menu
// still reaches them (core 10.6). The views get no digit keys.
func (b *sideBuild) addViews() {
	cfg := b.in.Config
	first := len(b.page.Blocks)
	b.item("view:dashboard", T(b.in, "Dashboard"), "dashboard", b.href("/dashboard"), -1, "")
	b.section("", first)
	b.addViewGroup(T(b.in, "Lists"), "list", "list", viewTitles(cfg.Lists))
	b.addViewGroup(T(b.in, "Boards"), "kanban", "board", viewTitles(cfg.Kanbans))
	b.addViewGroup(T(b.in, "Timelines"), "gantt", "gantt", viewTitles(cfg.Gantts))
	b.addViewGroup(T(b.in, "Calendars"), "calendar", "calendar", viewTitles(cfg.Calendars))
	b.addViewGroup(T(b.in, "Grids"), "grid", "grid", viewTitles(cfg.Grids))
	b.addViewGroup(T(b.in, "Flows"), "sankey", "flow", viewTitles(cfg.Sankeys))
	b.addViewGroup(T(b.in, "Dashboards"), "dashboard", "dashboard", viewTitles(cfg.Dashboards))
	b.addViewGroup(T(b.in, "Documents"), "document", "document", viewTitles(cfg.Documents))
	b.addViewGroup(T(b.in, "Pages"), "p", "document", viewTitles(cfg.Pages))
}

// addViewGroup adds one section of views under prefix, in id order.
func (b *sideBuild) addViewGroup(label, prefix, icon string, titles [][2]string) {
	first := len(b.page.Blocks)
	for _, t := range titles {
		b.item("view:"+prefix+":"+t[0], t[1], icon, b.href(EntryPath(prefix, t[0])), -1, "")
	}
	b.section(label, first)
}

// viewTitles is the id and title of each view of m, in id order.
func viewTitles[T any](m map[string]T) [][2]string {
	out := make([][2]string, 0, len(m))
	for _, id := range slices.Sorted(maps.Keys(m)) {
		title, _ := titled(m, id)
		out = append(out, [2]string{id, title})
	}
	return out
}

// inPeek makes navigation action id open its page in the flyout region.
func (b *sideBuild) inPeek(id string) {
	for i := range b.page.Actions {
		if a := &b.page.Actions[i]; a.ID == id && a.To != "" {
			*a = inRegion(*a, PeekRegion, panelPeek)
		}
	}
}

// setMain makes entry id a main entry, which a phone shows as a tab (core
// 10.6), when weight is main: its entry action gets weight main.
func (b *sideBuild) setMain(id, weight string) {
	if weight != weightMain {
		return
	}
	for i := range b.page.Actions {
		if a := &b.page.Actions[i]; a.ID == "go:"+id {
			a.Weight = weightMain
		}
	}
}

// viewKinds are the first path segments of the view pages.
var viewKinds = map[string]bool{"list": true, "kanban": true, "gantt": true, "calendar": true, "grid": true,
	"sankey": true, "dashboard": true, "document": true, "p": true}

// isViewHref reports whether sidebar href h opens a configured view, such
// as /list/open: those top-level entries get the digit keys, as the
// SPA's g-sequences do.
func isViewHref(h string) bool {
	segs := strings.Split(strings.TrimPrefix(h, "/"), "/")
	return len(segs) == 2 && viewKinds[segs[0]] && segs[1] != ""
}

// configured reports whether the config of the side page's space has a
// `navigation:`. It reads the config, not GET /_sidebar, which leaves out
// the entries the user may not see: navigation filtered to nothing is
// still configured, so it never falls back to listing every view.
func (b *sideBuild) configured() bool {
	cfg := b.in.Config
	if cfg == nil {
		return true
	}
	if len(cfg.Spaces) == 0 {
		return len(cfg.Navigation) > 0
	}
	for _, sp := range cfg.Spaces {
		if sp.ID == b.space {
			return len(sp.Navigation) > 0
		}
	}
	return true
}

// letterKeys are the navigation keys of the built-in entries, by path:
// the letters of the SPA's g-sequences (core 10.4).
var letterKeys = map[string]string{"/dashboard": "d", "/search": "s", "/analyze": "a", "/inbox": "i"}

// addKeys gives the entry actions their navigation keys (core 10.4): the
// built-in entries their letters, and the first nine configured entries
// the keys 1 to 9, in sidebar order. An entry that opens in the flyout
// keeps its key; core opens it there.
func (b *sideBuild) addKeys() {
	byID := map[string]*halyard.Action{}
	for i := range b.page.Actions {
		a := &b.page.Actions[i]
		byID[a.ID] = a
		for path, k := range letterKeys {
			if a.Kind == halyard.KindOpen && a.Scope.Level == halyard.LevelBlock && strings.HasPrefix(a.ID, "go:") && a.To == b.href(path) {
				a.Key = k
			}
		}
	}
	next := '1'
	for _, id := range b.numbered {
		if a := byID[id]; a != nil && a.Key == "" && next <= '9' {
			a.Key = string(next)
			next++
		}
	}
}

// weightMain is the `weight` of a sidebar entry the user needs in reach.
const weightMain = "main"

// addQuick adds the space's quick create actions: page actions of weight
// main, which a phone shows as a "+" on its Home tab (vocabulary 17.1).
func (b *sideBuild) addQuick() {
	for _, q := range b.sb.QuickCreate {
		to := b.href(EntryPath("form", q.Form))
		if q.Form == "" || to == "" {
			continue
		}
		b.page.Actions = append(b.page.Actions, halyard.Action{Kind: halyard.KindOpen,
			ID: "quick:" + q.Type, Label: orStr(q.Label, Tf(b.in, "New %s", orStr(q.TypeLabel, q.Type))),
			Scope: halyard.Scope{Level: halyard.LevelPage}, To: to, Intent: "task", Weight: "main",
		})
		describeCreate(&b.page.Actions[len(b.page.Actions)-1], b.in, q.Form, q.Type)
	}
}

// classAction lets block id run submit action run.
func (b *sideBuild) classAction(id, run string) {
	if b.page.Classes == nil {
		b.page.Classes = map[string]halyard.Class{}
	}
	cls := "c:" + id
	b.page.Classes[cls] = halyard.Class{Actions: []string{run}}
	for i := range b.page.Blocks {
		if b.page.Blocks[i].ID == id {
			b.page.Blocks[i].Class = cls
		}
	}
}

// watch subscribes path under key, once per path. A key already taken
// gets a number, since two entries may share a type.
func (b *sideBuild) watch(key, path string) {
	if slices.ContainsFunc(b.live, func(s uihost.LiveSub) bool { return s.Path == path }) {
		return
	}
	k := key
	for n := 2; slices.ContainsFunc(b.live, func(s uihost.LiveSub) bool { return s.Key == k }); n++ {
		k = key + ":" + strconv.Itoa(n)
	}
	b.live = append(b.live, uihost.LiveSub{Key: k, Path: path})
}

func (b *sideBuild) plural(typ string) (string, error) {
	if b.schema == nil {
		s, err := b.in.Reads.Schema(b.ctx)
		if err != nil {
			return "", err
		}
		b.schema = s
	}
	return b.schema.Entities[typ].Plural, nil
}

// addEntities lists the rows of an `entities:` entry, one entry each.
func (b *sideBuild) addEntities(it v1.SidebarItem) error {
	plural, err := b.plural(it.Entities.Type)
	if err != nil {
		return ReadError(err)
	}
	if plural == "" {
		return nil
	}
	q := url.Values{"per_page": {strconv.Itoa(sideEntitiesPage)}}
	if it.Entities.QueryScope != "" {
		q.Set("query_scope", it.Entities.QueryScope)
	}
	if it.Entities.Sort != "" {
		q.Set("sort", it.Entities.Sort)
	}
	path := apiPath(q, plural)
	list, err := getJSON[v1.ListResponse](b.ctx, b.in.API, path)
	if err != nil {
		// A sort or scope the server refuses for this reader leaves the
		// entry out, as the SPA does, rather than failing the sidebar.
		return nil
	}
	b.watch("entities:"+it.Entities.Type, path)
	icon := orStr(iconOf(it.Icon), "document")
	for _, e := range list.Data {
		b.item("entity:"+e.Type+"/"+e.ID, recordTitle(b.in, e.Title, e.ID), icon, b.href(entityHref(e.Type, e.ID)), -1, "")
	}
	return nil
}

// entityHref is the Halyard path of an entity page.
func entityHref(typ, id string) string {
	return "/entity/" + url.PathEscape(typ) + "/" + url.PathEscape(id)
}

// addGenerated fills a generated group from GET /_nav_items.
func (b *sideBuild) addGenerated(g v1.SidebarGroup) {
	list, ok := b.items[g.ItemsKey]
	if !ok {
		return
	}
	// An item screen for the entry's type is where its items open, as
	// entity links do (entityRel).
	hrefOf := func(e v1.NavItem, page string) string {
		if sc := b.in.Sail.ItemScreen(e.Type); sc != "" {
			return "/screen/" + url.PathEscape(sc) + "/" + url.PathEscape(e.ID)
		}
		if page != "" {
			return "/p/" + url.PathEscape(page) + "/" + url.PathEscape(e.ID)
		}
		return entityHref(e.Type, e.ID)
	}
	for _, e := range list.Entries {
		badge, tone := -1, ""
		if e.Status != nil {
			badge, tone = e.Status.Count, toneOf(e.Status.Tone)
		}
		b.itemLabeled("gen:"+e.Type+"/"+e.ID, e.Label, "document", b.href(hrefOf(e, g.ItemsPage)), badge, tone, "", e.Initial)
		for _, c := range e.Children {
			b.itemAt("gen:"+c.Type+"/"+c.ID, c.Label, "", b.href(hrefOf(c, g.ItemsChildPage)), true, "")
		}
		if e.ChildrenTruncated {
			b.itemAt("more:"+e.ID, T(b.in, "Show all"), "list", b.href(hrefOf(e, g.ItemsPage)), true, "")
		}
	}
	if list.Truncated && g.ItemsList != "" {
		b.item("all:"+g.ItemsKey, T(b.in, "Show all"), "list", b.href(EntryPath("list", g.ItemsList)), -1, "")
	}
}

// addPiles adds the declared piles and the user's own piles, each with
// its count (unread on a pile with read state), as the SPA does.
func (b *sideBuild) addPiles() {
	if len(b.piles) == 0 {
		return
	}
	pinned := map[string]bool{}
	for _, g := range b.sb.Navigation {
		for _, it := range g.Items {
			if it.Pile != "" {
				pinned[strings.ToLower(it.Pile)] = true
			}
		}
	}
	add := func(p v1.PileSummary) {
		n := p.Count
		if p.ReadState {
			n = p.Unread
		}
		badge, tone := -1, ""
		if n > 0 {
			badge, tone = n, vocab.ToneActive
		}
		b.item("pile:"+p.ID, p.Name, orStr(iconOf(p.Icon), "archive"),
			b.href("/pile/"+url.PathEscape(p.ID)), badge, tone)
	}
	first := len(b.page.Blocks)
	for _, p := range b.piles {
		if p.Key != "" && !pinned[strings.ToLower(p.Key)] && !pinned[strings.ToLower(p.Name)] {
			add(p)
		}
	}
	b.section("", first)
	first = len(b.page.Blocks)
	for _, p := range b.piles {
		if p.Key == "" && !pinned[strings.ToLower(p.Name)] {
			add(p)
		}
	}
	b.section(T(b.in, "Piles"), first)
}

// addFooter adds the status and chrome rows: the next action suggestion,
// git status, Settings, Remotes, About and the user.
func (b *sideBuild) addFooter() {
	first := len(b.page.Blocks)
	if na, err := getJSON[nextAction](b.ctx, b.in.API, "/api/v1/_next_action?surface=sidebar"); err == nil &&
		na.Suggestion != nil && na.Suggestion.Message != "" {

		to := ""
		if s := na.Suggestion; strings.Count(s.EntityID, "/") == 1 {
			typ, id, _ := strings.Cut(s.EntityID, "/")
			to = b.href(entityHref(typ, id))
		}
		b.item("next-action", na.Suggestion.Message, "star", to, -1, vocab.ToneActive)
	}
	if gs, err := getJSON[gitStatus](b.ctx, b.in.API, "/api/v1/_git/status"); err == nil && gs.Available {
		b.watch("git", "/api/v1/_git/status")
		b.item("git", gitLabel(gs), "link", "", -1, gitTone(gs))
		if gs.Conflict && gs.CanSync {
			b.item("conflicts", T(b.in, "Resolve conflicts"), "bell", b.href("/conflicts"), -1, vocab.ToneDanger)
		}
	}
	embedded := b.ctx.Value(appLibraryKey{}) != nil
	var me *meResponse
	if !embedded {
		me, _ = getJSON[meResponse](b.ctx, b.in.API, "/api/v1/_me")
	}
	if me != nil {
		b.watch("me", "/api/v1/_me")
	}
	if me != nil && me.CanConfigure && b.in.Target.Read.AsOf == "" {
		b.item("configure", T(b.in, "Configure"), "settings", b.href("/configure"), -1, "")
	}
	if !embedded && !b.hiddenRow("settings") {
		b.item("settings", T(b.in, "Settings"), "settings", b.href("/settings"), -1, "")
	}
	if me != nil && me.CanRemoteSync {
		b.item("remotes", T(b.in, "Remotes"), "folder", b.href("/remotes"), -1, "")
	}
	if b.in.Config.AboutDescription != "" || b.in.Config.App.About != nil || b.sb.App.Description != "" {
		b.item("about", T(b.in, "About"), "document", b.href("/about"), -1, "")
	}
	b.section("", first)
	if me != nil {
		b.addAccount(me)
	}
}

// addAccount adds the account menu as the SPA's AccountMenu builds it from
// _me: a part headed by the user's name with the profile, the proxy's
// account links and sign out. The entries are not indented: the heading
// already groups them. Without any entry the name is an entry of its own.
func (b *sideBuild) addAccount(me *meResponse) {
	name := orStr(me.Email, me.User)
	if me.Person != nil && me.Person.Title != "" {
		name = me.Person.Title
	}
	name = orStr(name, "unknown")
	first := len(b.page.Blocks)
	if me.Person != nil && me.Person.Type != "" && me.Person.ID != "" {
		if to := b.href(entityHref(me.Person.Type, me.Person.ID)); to != "" {
			b.itemAt("profile", T(b.in, "Profile"), "user", to, false, "")
		}
	}
	for _, l := range []struct{ id, label, icon, href string }{
		{"account", T(b.in, "Account"), "settings", me.Links.Account},
		{"switch-org", T(b.in, "Switch organization"), "users", me.Links.SwitchOrg},
		{"admin", T(b.in, "Admin"), "lock", me.Links.Admin},
		{"sign-out", T(b.in, "Sign out"), "", me.Links.SignOut},
	} {
		if h := externalHref(l.href); h != "" {
			b.itemAt(l.id, l.label, l.icon, "", false, h)
		}
	}
	if first == len(b.page.Blocks) {
		b.item("me", name, "user", "", -1, "")
		b.section("", first)
		return
	}
	b.section(name, first)
}

func gitLabel(gs *gitStatus) string {
	parts := []string{orStr(gs.Branch, "git")}
	switch {
	case gs.Syncing:
		parts = append(parts, "syncing")
	case gs.Conflict:
		parts = append(parts, "conflict")
	default:
		if gs.LocalChanges > 0 {
			parts = append(parts, strconv.Itoa(gs.LocalChanges)+" local")
		}
		if gs.RemoteAhead > 0 {
			parts = append(parts, strconv.Itoa(gs.RemoteAhead)+" behind")
		}
		if gs.LocalChanges == 0 && gs.RemoteAhead == 0 {
			parts = append(parts, "in sync")
		}
	}
	return strings.Join(parts, " · ")
}

func gitTone(gs *gitStatus) string {
	switch {
	case gs.Conflict:
		return vocab.ToneDanger
	case gs.Syncing:
		return vocab.ToneActive
	case gs.LocalChanges > 0 || gs.RemoteAhead > 0:
		return vocab.ToneWaiting
	}
	return vocab.ToneSuccess
}

// submit runs a configured action of a sidebar entry.
func (b *sideBuild) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	id, ok := b.runs[a.ID]
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
			Detail: T(ctx, "This action is not available.")}), nil
	}
	return runConfigAction(ctx, b.in.API, id, nil, s.Subject)
}

// runConfigAction runs configured action id, on run's entity when set, and
// maps a redirect to the outcome's `to`.
func runConfigAction(ctx context.Context, api API, id string, run *actionRun, subject string) (*halyard.Outcome, error) {
	var res actionResult
	var body any
	if run != nil {
		body = run
	}
	if err := api.Do(ctx, http.MethodPost, apiPath(nil, "_action", id), body, &res); err != nil {
		return WriteOutcome(langOf(ctx), subject, err)
	}
	out := Stored(subject, nil)
	if to := relaHref(res.Redirect); to != "" {
		out.To = to
	}
	if res.Message != "" {
		out.Warnings = append(out.Warnings, halyard.Problem{Code: "message", Subject: subject, Detail: res.Message})
	}
	return out, nil
}

// relaHref is a redirect from rela as a Halyard path, or empty when it is
// not a path on this server.
func relaHref(h string) string {
	if !validPath(h) || strings.HasPrefix(h, "/api/") {
		return ""
	}
	return h
}

// aboutEntry is the About page: the deployment's description, version and
// links, as the SPA's About dialog shows them.
func buildAbout(_ context.Context, in Input) (Built, error) {
	cfg := in.Config
	if cfg == nil {
		return Built{}, server.ErrNotFound
	}
	e := baseline.EntryV1{Text: orStr(cfg.AboutDescription, cfg.App.Description), Fields: []baseline.Field{}}
	if cfg.App.About != nil {
		if cfg.App.About.Version != "" {
			e.Fields = append(e.Fields, baseline.Field{Label: T(in, "Version"), Value: cfg.App.About.Version})
		}
		for _, l := range cfg.App.About.Links {
			e.Fields = append(e.Fields, baseline.Field{Label: l.Label, Value: l.URL})
		}
	}
	title := orStr(cfg.App.Name, "rela")
	p := &halyard.Page{
		Title:  Tf(in, "About %s", title),
		Blocks: []halyard.Block{{ID: "about", Type: baseline.TypeEntryV1, Label: title, Props: e.Encode()}},
	}
	return Built{Page: withSide(p, in.Target)}, nil
}
