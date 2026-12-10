package pages

import (
	"net/url"
	"testing"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
)

func TestNamedReadApply(t *testing.T) {
	in := url.Values{"list_id": {"x"}, "filter[secret]": {"1"}, "page": {"2"}, "q": {"audit"}, "query_scope": {"s"}}
	n := &namedRead{query: "open", params: map[string][]string{"mine": {"true"}}, via: 1, context: "PRJ-1"}
	got := n.apply(in)
	want := url.Values{"query_id": {"open"}, "page": {"2"}, "q": {"audit"}, "p.mine": {"true"},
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
