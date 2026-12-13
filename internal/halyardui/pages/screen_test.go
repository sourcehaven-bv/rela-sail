package pages

import (
	"context"
	"net/url"
	"testing"

	"gopkg.in/yaml.v3"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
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
