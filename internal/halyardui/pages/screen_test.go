package pages

import (
	"context"
	"net/url"
	"testing"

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
			Queries: map[string]uiconf.Query{"open": {EntityType: "ticket",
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
}
