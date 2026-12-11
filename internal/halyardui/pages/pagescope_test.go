package pages

import (
	"net/url"
	"testing"
)

// A list or board shown as a relation tab of an entity page reads only the
// anchor's rows: the tab scope travels on the read and its live path.
func TestRestQueryCarriesPageScope(t *testing.T) {
	q := url.Values{"scope_page": {"initiatief"}, "scope_tab": {"taken"}, "anchor": {"INIT-1"}}
	l := &listDef{id: "all_taken"}
	b := &boardDef{id: "board", listDef: listDef{}}
	for name, rq := range map[string]url.Values{
		"list":  l.restQuery(q, ""),
		"board": b.restQuery(q, ""),
		"live":  mustParseQuery(t, livePathOf(b.restQuery(q, ""), "tasks")),
	} {
		for k, want := range map[string]string{"scope_page": "initiatief", "scope_tab": "taken", "anchor": "INIT-1"} {
			if got := rq.Get(k); got != want {
				t.Errorf("%s: %s = %q, want %q", name, k, got, want)
			}
		}
	}
	if rq := l.restQuery(url.Values{}, ""); rq.Has("anchor") || rq.Has("scope_page") {
		t.Errorf("unscoped list read carries a scope: %v", rq)
	}
}

func mustParseQuery(t *testing.T, path string) url.Values {
	t.Helper()
	u, err := url.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}
