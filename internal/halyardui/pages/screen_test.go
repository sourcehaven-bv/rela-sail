package pages

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"gopkg.in/yaml.v3"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

func TestNamedReadApply(t *testing.T) {
	in := url.Values{"list_id": {"x"}, "filter[secret]": {"1"}, "filter[status][in]": {"a,b"}, "page": {"2"}, "q": {"audit"}, "query_scope": {"s"}}
	n := &namedRead{query: "open", params: map[string][]string{"mine": {"true"}}, via: 1, context: "PRJ-1",
		props: map[string]string{"status": "state"}}
	got := n.apply(in)
	want := url.Values{"query_id": {"open"}, "page": {"2"}, "q": {"audit"}, "p.mine": {"true"},
		"p.state": {"a", "b"}, "filter[secret]": {"1"}, // rela refuses the undeclared filter
		"via": {"1"}, "context": {"PRJ-1"}}
	if got.Encode() != want.Encode() {
		t.Errorf("apply = %s, want %s", got.Encode(), want.Encode())
	}
	if (*namedRead)(nil).apply(in).Get("list_id") != "x" {
		t.Error("nil named read changed the read")
	}
}

func queryRead() *namedRead {
	n := &namedRead{}
	if err := yaml.Unmarshal([]byte(`
facets: [status]
sort: [{property: due, direction: desc}]
filters: [{property: status, operator: "!=", value: done}, {property: kind, operator: in, value: "a,b"}]
params: {state: {property: status}, mine: {query_scope: mine}}
`), &n.def); err != nil {
		panic(err)
	}
	return n
}

// A query read offers only the sorts its query allows, and its default is
// what the query allows of the list's own.
func TestQueryReadSorts(t *testing.T) {
	col := func(p string) uiconf.ListColumn { return uiconf.ListColumn{Property: p, Sortable: true} }
	l := &listDef{cfg: v1.List{List: uiconf.List{Columns: []uiconf.ListColumn{col("title"), col("status"), col("due"), col("size")},
		Sort: []uiconf.SortSpec{{Property: "size"}}}}}
	if !l.sortable("size") || l.sortParam(url.Values{}) != "size" {
		t.Error("a configured list lost a sort")
	}
	l.named = queryRead()
	for prop, want := range map[string]bool{"title": true, "status": true, "due": true, "size": false} {
		if l.sortable(prop) != want {
			t.Errorf("sortable(%s) = %t", prop, !want)
		}
	}
	if got := l.sortParam(url.Values{"sort": {"-size"}}); got != "" {
		t.Errorf("sort = %q, want the query's own", got)
	}
	l.cfg.GroupBy = &uiconf.ListGroupBy{Property: "status"}
	if got := l.sortParam(url.Values{}); got != "status,-due" {
		t.Errorf("grouped sort = %q", got)
	}
	l.cfg.GroupBy.Property = "size"
	if got := l.sortParam(url.Values{}); got != "-due" {
		t.Errorf("sort grouped by no facet = %q", got)
	}
	b := &boardDef{listDef: listDef{named: queryRead()}, board: kanbanCfg{CardTitle: "name",
		CardFields: []uiconf.KanbanCardField{{Property: "due"}, {Property: "size"}}}}
	if got := b.sortFields(); len(got) != 1 || got[0] != "due" {
		t.Errorf("board sorts = %v", got)
	}
}

func TestNamedReadAdmits(t *testing.T) {
	for _, tc := range []struct {
		rq          url.Values
		prop, value string
		want        bool
	}{
		{nil, "status", "open", true},
		{nil, "status", "done", false}, // the query's own filter
		{nil, "kind", "b", true},
		{nil, "kind", "c", false},
		{url.Values{"p.state": {"open"}}, "status", "doing", false},
		{url.Values{"p.state": {"open", "doing"}}, "status", "doing", true},
		{url.Values{"p.state": {"done"}}, "status", "done", false}, // both apply
		{url.Values{"p.mine": {"true"}}, "status", "open", true},
	} {
		if got := queryRead().admits(tc.rq, tc.prop, tc.value); got != tc.want {
			t.Errorf("admits(%v, %s, %s) = %t", tc.rq, tc.prop, tc.value, got)
		}
	}
	if (*namedRead)(nil).admits(url.Values{"filter[status]": {"open"}}, "status", "doing") {
		t.Error("a configured list ignored its filter")
	}
}

func TestItemScreenTarget(t *testing.T) {
	sail := &sailconf.Config{Screens: map[string]sailconf.Screen{"proj": {For: "project"}}}
	r := &Router{}
	r.SetSail(func() *sailconf.Config { return sail })
	got := r.itemScreenTarget(Target{Segs: []string{"entity", "project", "PRJ-1"}})
	if formPath(got) != "/screen/proj/PRJ-1" {
		t.Errorf("item screen path = %s", formPath(got))
	}
	other := Target{Segs: []string{"entity", "task", "T-1"}}
	if formPath(r.itemScreenTarget(other)) != "/entity/task/T-1" {
		t.Error("type without an item screen moved")
	}
}

// A list a screen replaces keeps its page and reads its rows by query
// name: its filter control becomes the query's param, and its own static
// filters and list_id are left to the query.
func TestReplacedListReadsByQuery(t *testing.T) {
	cfg := groupedCfg(map[string]any{"property": "status", "max_rows": 100})
	rest := "/api/v1/tickets?include=%2A&p.status=open&p.status=doing&per_page=100&query_id=open&sort=status%2Ctitle"
	api := &fakeAPI{schema: groupSchema(), gets: map[string]any{
		rest:             listRead{ListResponse: v1.ListResponse{Data: []v1.Entity{ticketRow("T-1", "doing", true)}}},
		"/api/v1/_piles": v1.PileList{},
	}}
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{
			Screens: map[string]sailconf.Screen{"open": {Replaces: "list:t", Show: sailconf.Show{Query: "open"}}},
			Queries: map[string]uiconf.Query{"open": {EntityType: "ticket", Facets: []string{"status"},
				Params: map[string]uiconf.QueryParam{"status": {Property: "status"}}}},
		}
	})
	tg, err := ParseTarget("/list/t?filter_status=open&filter_status=doing")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Build(context.Background(), cfg, tg)
	if err != nil {
		t.Fatalf("build: %v (the read must be %s)", err, rest)
	}
	if len(contentBlocks(b.Page)) != 1 {
		t.Errorf("rows = %d, want 1", len(contentBlocks(b.Page)))
	}
	// done is empty and ruled out by the param, so it has no section.
	if ms := contentMarkup(b.Page); len(ms) != 2 || ms[0].ID != "value:open" || ms[1].ID != "value:doing" {
		t.Errorf("sections = %+v", ms)
	}
}

// A query read offers only the filter controls its query has a free param
// for, retaining the configured groups and manual order.
func TestQueryReadKeepsListPresentation(t *testing.T) {
	n := queryRead()
	n.props = map[string]string{"status": "state", "kind": "kind"}
	n.params = map[string][]string{"kind": {"a"}}
	l := &listDef{}
	if err := yaml.Unmarshal([]byte(`
order: manual
group_by: {groups: [{id: late, label: Late, condition: "true"}]}
filter_controls: [{property: status}, {property: kind}, {property: size}]
`), &l.cfg.List); err != nil {
		t.Fatal(err)
	}
	if !l.cfg.GroupBy.Computed() || len(l.filterControls()) != 3 {
		t.Fatalf("configured list = %+v", l.cfg.List)
	}
	fcs := l.filterControls()
	l.readBy(n)
	l.id = "tasks"
	rq := l.restQuery(nil, "")
	if rq.Get("presentation_list") != "tasks" || rq.Get("manual_order") != "1" || rq.Has("list_id") {
		t.Errorf("presentation: %v", rq)
	}
	if l.cfg.Order != "manual" || !l.cfg.GroupBy.Computed() {
		t.Errorf("order %q, groups %+v lost on a query read", l.cfg.Order, l.cfg.GroupBy)
	}
	b := &boardDef{board: kanbanCfg{Filters: fcs}}
	b.readBy(n)
	for _, got := range [][]filterControl{l.filterControls(), b.board.Filters} {
		if len(got) != 1 || got[0].Property != "status" {
			t.Errorf("controls = %+v, want status: kind is preset and size has no param", got)
		}
	}
	// A filter on a preset param goes to rela, which refuses it.
	got := n.apply(url.Values{"filter[kind]": {"b"}})
	if got.Get("p.kind") != "a" || got.Get("filter[kind]") != "b" {
		t.Errorf("apply = %s", got.Encode())
	}
}

func TestToneOfScalars(t *testing.T) {
	var sail sailconf.Config
	if err := yaml.Unmarshal([]byte(`types: {task: {tones: {late: {true: danger}, size: {3: info}}}}`), &sail); err != nil {
		t.Fatal(err)
	}
	v := Values{schema: &v1.Schema{}, sail: &sail}
	if v.Tone("task", "late", true) != "danger" || v.Tone("task", "size", float64(3)) != "info" || v.Tone("task", "late", false) != "" {
		t.Error("tones of a boolean and a number")
	}
}

// itemAPI is a fakeAPI that also has one item.
type itemAPI struct {
	*fakeAPI
	item *v1.Entity
}

func (a itemAPI) Entity(context.Context, string, string, source.Read) (*v1.Entity, error) {
	return a.item, nil
}

// The links to the other tabs keep the world and moment the reader looks at.
func TestItemScreenTabLinksKeepTheRead(t *testing.T) {
	item := ticketRow("T-1", "open", true)
	api := itemAPI{&fakeAPI{schema: groupSchema(), gets: map[string]any{
		"/api/v1/tickets?context=T-1&per_page=50&query_id=open&via=0&world=draft": listRead{},
		"/api/v1/_piles": v1.PileList{},
	}}, &item}
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	show := sailconf.Show{Query: "open", As: sailconf.AsTable, Via: "parent"}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{
			Screens: map[string]sailconf.Screen{"one": {For: "ticket", Mode: "steps", Details: sailconf.Details{After: "a", Label: "About"}, Tabs: []sailconf.Tab{{ID: "a", Show: show}, {ID: "b", Show: show}}}},
			Queries: map[string]uiconf.Query{"open": {EntityType: "ticket", Anchors: []uiconf.QueryAnchor{{Relation: "parent"}}}},
		}
	})
	tg, err := ParseTarget("/screen/one/T-1/a?world=draft")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Build(context.Background(), &v1.Config{}, tg)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, a := range b.Page.Actions {
		got[a.ID] = a.To
	}
	if got["step:back"] != "" || got["step:next"] != got["tab:details"] || act(b.Page, "tab:details").Label != "About" || got["tab:details"] != "/screen/one/T-1/details?world=draft" || got["tab:b"] != "/screen/one/T-1/b?world=draft" {
		t.Errorf("tab links = %v", got)
	}
}

// A filter of a link that the query has no free param for reaches rela,
// which refuses it. Dropping it would show more rows than the link asks for.
func TestQueryReadKeepsLinkFilters(t *testing.T) {
	def := v1.EntityType{Properties: map[string]v1.PropertyDef{"kind": {}, "status": {}}}
	n := queryRead()
	n.props = map[string]string{"status": "state"}
	fcs := []filterControl{{Property: "kind"}, {Property: "status"}}
	for q, want := range map[string]string{
		"filter_kind=a":                 "filter[kind]=a",
		"filter_kind=a&filter_kind=b":   "filter[kind][in]=a,b",
		"filter_status=a&filter_kind=b": "filter[kind]=b",
	} {
		vals, err := url.ParseQuery(q)
		if err != nil {
			t.Fatal(err)
		}
		l := &listDef{def: def}
		l.readBy(n)
		b := &boardDef{listDef: listDef{def: def}, col: "status", board: kanbanCfg{Filters: slices.Clone(fcs)}}
		b.readBy(n)
		key, val, _ := strings.Cut(want, "=")
		for what, got := range map[string]url.Values{"list": l.restQuery(vals, ""), "board": b.restQuery(vals, "")} {
			if got.Get(key) != val {
				t.Errorf("%s ?%s reads %v, want %s", what, q, got, want)
			}
		}
	}
}

// What the reader puts in the address stays a value of the read.
func TestNamedReadEscapes(t *testing.T) {
	n := queryRead()
	n.query, n.via, n.context = "open", 0, "x&query_id=other#/../y"
	n.props = map[string]string{"status": "state"}
	got, err := url.Parse(apiPath(n.apply(url.Values{"filter[status]": {"a&p.mine=true"}, "q": {"z&via=1"}}), "tickets"))
	if err != nil {
		t.Fatal(err)
	}
	want := url.Values{"query_id": {"open"}, "via": {"0"}, "context": {n.context}, "p.state": {"a&p.mine=true"}, "q": {"z&via=1"}}
	if got.Path != "/api/v1/tickets" || got.Query().Encode() != want.Encode() {
		t.Errorf("read = %s", got)
	}
}

func TestScreenFormNavigation(t *testing.T) {
	for _, tc := range []struct {
		out  halyard.Outcome
		want string
	}{
		{halyard.Outcome{Outcome: halyard.Stored, Dismiss: true}, "/screen/work/list"},
		{halyard.Outcome{Outcome: halyard.Stored, To: "/form/new?keep=x"}, "/form/new?keep=x"},
		{halyard.Outcome{Outcome: halyard.Stored, To: "/entity/task/A", Dismiss: true}, "/entity/task/A"},
		{halyard.Outcome{}, ""},
	} {
		submit := screenFormSubmit(func(context.Context, *halyard.Action, *halyard.Submit) (*halyard.Outcome, error) { return &tc.out, nil }, "/screen/work/list")
		got, err := submit(context.Background(), nil, nil)
		if err != nil || got.To != tc.want || got.Dismiss {
			t.Fatalf("outcome = %+v, %v, want %q", got, err, tc.want)
		}
	}
}

func TestCalendarTabKeepsItsScreen(t *testing.T) {
	f, cfg := calendarFixture()
	r, err := New(f)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{Screens: map[string]sailconf.Screen{
			"plan": {Title: "Planning", Mode: "steps", Tabs: []sailconf.Tab{{ID: "week", Calendar: "cal"}, {ID: "add", Form: "new_task"}}},
		}}
	})
	target, err := ParseTarget("/screen/plan/week?view=week&anchor=2026-03-11")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Build(context.Background(), cfg, target)
	if err != nil {
		t.Fatal(err)
	}
	viewCheckLens(t, b.Page, "halyard-components.calendar@1")
	for id, to := range map[string]string{"next": "/screen/plan/week?anchor=2026-03-18&view=week", "step:next": "/screen/plan/add", "new": "/form/new_task"} {
		if a := viewAction(b.Page, id); a == nil || a.To != to {
			t.Errorf("%s = %+v want %s", id, a, to)
		}
	}
}

func TestItemActivityTabs(t *testing.T) {
	item := ticketRow("T-1", "open", true)
	api := itemAPI{&fakeAPI{schema: groupSchema(), gets: map[string]any{
		entityViewPath("ticket", "T-1", source.Read{}): v1.ViewResponse{},
		"/api/v1/_history/ticket/T-1":                  map[string]any{"versions": []any{}},
		commentsPath("ticket", "T-1"):                  map[string]any{"comments": []comment{}},
	}}, &item}
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{Screens: map[string]sailconf.Screen{"one": {For: "ticket", Open: "talk", Tabs: []sailconf.Tab{{ID: "talk", Item: "comments"}, {ID: "versions", Item: "history"}}}}}
	})
	for _, name := range []string{"talk", "versions"} {
		target, err := ParseTarget("/screen/one/T-1/" + name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := r.Build(t.Context(), &v1.Config{}, target)
		if err != nil {
			t.Fatal(err)
		}
		if name == "talk" {
			viewCheckLens(t, b.Page, "halyard-components.thread@1")
			if a := act(b.Page, "entity"); a == nil || a.To != "/screen/one/T-1/details" {
				t.Fatal(a)
			}
		} else {
			viewCheckLens(t, b.Page, "halyard-components.item@1")
		}
		if act(b.Page, "tab:details") == nil {
			t.Fatal(b.Page.Actions)
		}
	}
}

func TestScreenDocumentsAndTools(t *testing.T) {
	item := ticketRow("T-1", "open", true)
	item.Actions = map[string]bool{"update": true}
	api := itemAPI{&fakeAPI{schema: groupSchema(), gets: map[string]any{
		"/api/v1/_documents/summary/T-1?format=markdown": v1.DocumentResponse{Markdown: "Summary"},
		"/api/v1/_documents/overview?format=markdown":    v1.DocumentResponse{Markdown: "Overview"},
		"/api/v1/_inbox": v1.Inbox{UnreadChannels: []v1.InboxUnread{{Channel: v1.InboxChannel{Anchor: "T-1", EntityType: "ticket", Type: "discussion"}, Seq: 4}}},
	}}, &item}
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{Screens: map[string]sailconf.Screen{
			"one":  {For: "ticket", Tabs: []sailconf.Tab{{ID: "report", Document: "summary"}, {ID: "chat", Item: "channels"}}},
			"desk": {Title: "Desk", Tabs: []sailconf.Tab{{ID: "all", Document: "overview"}, {ID: "find", Tool: "search"}, {ID: "mail", Tool: "inbox"}}},
		}}
	})
	var doc uiconf.DocumentConfig
	if err := yaml.Unmarshal([]byte("entity_type: ticket\nedit: {form: revise, label: Revise}"), &doc); err != nil {
		t.Fatal(err)
	}
	cfg := &v1.Config{Documents: map[string]uiconf.DocumentConfig{"overview": {}, "summary": doc}}
	for _, tc := range []struct{ path, lens, id, to string }{
		{"/screen/one/T-1/report", "item", "edit", "/form/revise/T-1"},
		{"/screen/desk/all", "item", "refresh", "/screen/desk/all?refresh=1"},
		{"/screen/desk/find", "table", "search", "/screen/desk/find"},
		{"/screen/desk/mail", "table", "tab:find", "/screen/desk/find"},
		{"/screen/desk/mail", "table", "open:unread:0", "/screen/one/T-1/chat?channel=discussion%2F&seq=4"},
	} {
		tg, err := ParseTarget(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		b, err := r.Build(t.Context(), cfg, tg)
		if err != nil {
			t.Fatal(tc.path, err)
		}
		viewCheckLens(t, b.Page, "halyard-components."+tc.lens+"@1")
		if a := act(b.Page, tc.id); a == nil || a.To != tc.to {
			t.Errorf("%s: %+v", tc.path, a)
		}
	}
}

func TestLayoutRoutesLocalSelectionAndDirectLink(t *testing.T) {
	c := &sailconf.Config{Groups: map[string][]sailconf.Area{"browse": {
		{ID: "rows", View: "list:t", Select: "detail"},
		{ID: "detail", Entity: "ticket", Presentation: map[string]string{"slim": "drill", "expanded": "inline"}},
	}}, Screens: map[string]sailconf.Screen{"work": {Layout: []sailconf.Area{{ID: "first", Use: "browse"}, {ID: "second", Use: "browse"}}}}}
	sc := c.Screens["work"]
	target, _ := ParseTarget("/s/team/screen/work?area=second.detail&selected=T-1&world=published")
	b, err := buildAreas(t.Context(), Input{Sail: c, Target: target}, "work", sc)
	if err != nil {
		t.Fatal(err)
	}
	p := b.Page
	if problems := halyard.RegionProblems(p.Regions); len(problems) != 0 {
		t.Fatal(problems)
	}
	if len(p.Markup) != 3 || len(p.Blocks) != 4 {
		t.Fatalf("layout %+v", p.Markup)
	}
	second := sailconf.RegionID("second.detail")
	initial := act(p, "selected-"+second)
	if initial == nil || initial.Region != second || initial.To != "/s/team/entity/ticket/T-1?world=published&panel=1" {
		t.Fatalf("selection: %+v", initial)
	}
	for _, instance := range []string{"first", "second"} {
		name := instance + ".rows"
		src := act(p, "visit-"+sailconf.RegionID(name))
		child, err := ParseTarget(src.To)
		if err != nil {
			t.Fatal(err)
		}
		list := &halyard.Page{Actions: []halyard.Action{inPanel(halyard.Action{Kind: halyard.KindOpen, To: viewEntityPattern(child, "ticket")}), {Kind: halyard.KindOpen, To: "/s/team/list/t?page=2"}}}
		routeArea(c, child, list)
		if list.Actions[0].Region != sailconf.RegionID(instance+".detail") || !strings.Contains(list.Actions[1].To, "layout_area="+name) {
			t.Errorf("actions %+v", list.Actions)
		}
		child.Segs[1] = "unrelated"
		list.Actions[0].Region = InspectorRegion
		routeArea(c, child, list)
		if list.Actions[0].Region != InspectorRegion {
			t.Fatal("routed another list")
		}
	}
}
