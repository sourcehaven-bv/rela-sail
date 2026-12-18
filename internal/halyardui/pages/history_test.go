package pages

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

func TestAdmLineDiff(t *testing.T) {
	join := func(hs []vocab.Hunk) string {
		var b strings.Builder
		for _, h := range hs {
			b.WriteString(h.Op[:1] + "[" + h.Text + "]")
		}
		return b.String()
	}
	tests := []struct{ a, b, want string }{
		{"", "", ""},
		{"a\nb\nc\n", "a\nx\nc\n", "e[a\n]d[b\n]i[x\n]e[c\n]"},
		{"a\n", "a\nb\n", "e[a\n]i[b\n]"},
		{"a\nb", "b", "d[a\n]e[b]"},
		{"same", "same", "e[same]"},
	}
	for _, tt := range tests {
		if got := join(admLineDiff(tt.a, tt.b)); got != tt.want {
			t.Errorf("diff(%q, %q) = %s, want %s", tt.a, tt.b, got, tt.want)
		}
	}
	// Over the line cap the middle is one deletion and one insertion.
	big := strings.Repeat("x\n", admDiffMaxLines+1)
	if hs := admLineDiff("a\n"+big, "b\n"+big+"y\n"); len(hs) > 3 {
		t.Errorf("capped diff has %d hunks", len(hs))
	}
}

func historyAnswers() map[string]any {
	return map[string]any{
		"GET /api/v1/_history/ticket/TKT-1": map[string]any{"versions": []map[string]any{
			{"version": 1, "op": "create", "created_at": "2026-12-01T10:00:00Z", "principal": map[string]any{"user": "ann"}},
			{"version": 2, "op": "update", "created_at": "2026-12-02T10:00:00Z", "principal": map[string]any{"user": "bob", "tool": "mcp"},
				"origin": map[string]any{"kind": "copy", "source": "TKT-9"}},
		}},
		"GET /api/v1/_history/ticket/TKT-1/1": map[string]any{"entity": map[string]any{"id": "TKT-1",
			"properties": map[string]any{"title": "Zero", "state": "new"}, "content": "line one\n"}},
		"GET /api/v1/_history/ticket/TKT-1/2": map[string]any{"entity": map[string]any{"id": "TKT-1",
			"properties": map[string]any{"title": "One"}, "content": "line one\nline two\n"}},
		"POST /api/v1/_history/ticket/TKT-1/1/restore": map[string]any{},
	}
}

func TestHistory(t *testing.T) {
	f := newAdmFake(historyAnswers())
	f.entity.Content = "line one\nline two\n"
	b := admBuild(t, f, "/history/ticket/TKT-1?base=1&target=current", "history")
	if admBlock(b.Page, "diff:content") == nil || admBlock(b.Page, "prop:points") == nil {
		t.Fatalf("diff blocks missing: %+v", b.Page.Blocks)
	}
	when := admBlock(b.Page, "v:1").Props["fields"].([]any)[1].(map[string]any)
	if when["kind"] != "instant" || when["raw"] != "2026-12-01T10:00:00Z" {
		t.Errorf("version time = %+v", when)
	}
	if !admHasAction(b.Page, "restore:v:1") || !admHasAction(b.Page, "compare") || !admHasAction(b.Page, "swap") {
		t.Fatalf("actions %+v", b.Page.Actions)
	}
	o := admSubmit(t, b, &halyard.Submit{Action: "restore:v:1", Subject: "v:1"})
	if o.Outcome != halyard.Stored || f.posts()[0].path != "/api/v1/_history/ticket/TKT-1/1/restore" {
		t.Fatalf("restore = %+v %+v", o, f.posts())
	}
	// The default pair is the newest version against the live entity.
	b = admBuild(t, f, "/history/ticket/TKT-1", "")
	if a := viewAction(b.Page, "swap"); a == nil || a.Scope.Target == nil || a.Scope.Target.ID != formID("compare") || a.Props["icon"] != "swap" || !strings.Contains(a.To, "base=current&target=2") {
		t.Fatalf("default swap: %+v", a)
	}
	if b.Page.Props["navigate"] == nil {
		t.Fatal("missing change navigation")
	}
	// Same sides compare nothing.
	b = admBuild(t, f, "/history/ticket/TKT-1?base=2&target=2", "")
	if admBlock(b.Page, "diff:none") == nil {
		t.Fatal("no notice for equal sides")
	}
}

func TestHistoryNoRestoreWithoutUpdate(t *testing.T) {
	f := newAdmFake(historyAnswers())
	f.entity = ticket(false)
	b := admBuild(t, f, "/history/ticket/TKT-1", "")
	if admHasAction(b.Page, "restore:v:1") {
		t.Fatal("restore offered without update")
	}
}

func TestHistoryUnavailable(t *testing.T) {
	f := newAdmFake(map[string]any{
		"GET /api/v1/_history/ticket/TKT-1":                       &source.APIError{Status: http.StatusNotImplemented},
		"GET /api/v1/_relation_history/ticket/TKT-1/blocks/TKT-2": &source.APIError{Status: http.StatusNotImplemented},
	})
	b := admBuild(t, f, "/history/ticket/TKT-1", "")
	if admBlock(b.Page, "notice") == nil {
		t.Fatal("no notice")
	}
	admBuild(t, f, "/relation-history/ticket/TKT-1/blocks/TKT-2", "")
}

func TestRelationHistory(t *testing.T) {
	base := "/api/v1/_relation_history/ticket/TKT-1/blocks/TKT-2"
	f := newAdmFake(map[string]any{
		"GET " + base: map[string]any{"versions": []map[string]any{
			{"version": 1, "op": "create", "principal": map[string]any{"user": "ann"}},
			{"version": 2, "op": "update", "principal": map[string]any{"user": "ann"}},
		}},
		"GET " + base + "/1":          map[string]any{"relation": map[string]any{"content": "a", "meta": map[string]any{"w": 1}}},
		"GET " + base + "/2":          map[string]any{"relation": map[string]any{"content": "b", "meta": map[string]any{"w": 2}}},
		"POST " + base + "/2/restore": map[string]any{},
	})
	b := admBuild(t, f, "/relation-history/ticket/TKT-1/blocks/TKT-2", "relation-history")
	if admBlock(b.Page, "prop:w") == nil || admBlock(b.Page, "diff:content") == nil {
		t.Fatalf("blocks %+v", b.Page.Blocks)
	}
	if o := admSubmit(t, b, &halyard.Submit{Action: "restore:v:2", Subject: "v:2"}); o.Outcome != halyard.Stored {
		t.Fatalf("restore = %+v", o)
	}
}
