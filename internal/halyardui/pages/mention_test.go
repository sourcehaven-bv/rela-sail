package pages

import (
	"net/http"
	"testing"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// TestMention pins the @-mention list of core 6.5.2: one block per item
// rela's search finds, labelled id then title, inserting the id as inline
// code; ids that cannot be inline code are left out.
func TestMention(t *testing.T) {
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/_search?limit=20&q=log": v1.ListResponse{Data: []v1.Entity{
			{ID: "T-1", Type: "ticket", Title: "Login fails"},
			{ID: "T-1", Type: "ticket", Title: "Login fails"},
			{ID: "T-2", Type: "ticket"},
			{ID: "bad`id", Type: "ticket", Title: "Odd"},
			{ID: "bad\nid", Type: "ticket", Title: "Odd"},
			{ID: "", Type: "ticket", Title: "None"},
		}},
	}, fail: map[string]*source.APIError{
		"GET /api/v1/_search?limit=20&q=type%3Anope": &source.APIError{Status: http.StatusBadRequest},
	}}
	cfg := &v1.Config{}
	p := build(t, api, cfg, "/s/ops/mention?q=log").Page
	if len(p.Blocks) != 2 || p.Blocks[0].Label != "T-1 Login fails" || p.Blocks[0].Props["insert"] != "`T-1`" ||
		p.Blocks[1].Label != "T-2" || p.Blocks[1].Props["insert"] != "`T-2`" {

		t.Errorf("mention list = %+v", p.Blocks)
	}
	if p := build(t, api, cfg, "/mention").Page; len(p.Blocks) != 0 {
		t.Errorf("empty query = %+v", p.Blocks)
	}
	if p := build(t, api, cfg, "/mention?q=type:nope").Page; len(p.Blocks) != 0 {
		t.Errorf("invalid query = %+v", p.Blocks)
	}
	r, _ := New(api)
	tg, _ := ParseTarget("/mention?q=down")
	if _, err := r.Build(t.Context(), cfg, tg); err == nil {
		t.Error("a failed search built a page")
	}
}

// TestMentionSuggest pins that the Markdown inputs carry the @ suggest
// of their space.
func TestMentionSuggest(t *testing.T) {
	if s := mentionSuggest("ops"); len(s) != 1 || s[0].Trigger != "@" || s[0].Source != "/s/ops/mention" {
		t.Errorf("suggest = %+v", s)
	}
	b := formBuild(t, newFakeAPI(), testConfig(), t.Context(), "/form/new_ticket")
	if in := input(formAct(b, "save"), inContent); in == nil || len(in.Suggest) != 1 || in.Suggest[0].Source != "/mention" {
		t.Errorf("body input = %+v", in)
	}
}
