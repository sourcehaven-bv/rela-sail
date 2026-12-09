package pages

import (
	"context"
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

func TestDocument_Page(t *testing.T) {
	f := &viewRela{
		schema: &v1.Schema{Entities: map[string]v1.EntityType{"ticket": {Plural: "tickets"}}},
		answers: map[string]any{
			"/api/v1/_documents/report?format=markdown":      v1.DocumentResponse{Markdown: "# Report\n\nSee [T-1](/entity/ticket/T-1)."},
			"/api/v1/_documents/summary/T-1?format=markdown": v1.DocumentResponse{Markdown: "One", Cached: true},
			"/api/v1/_transforms":                            []map[string]string{{"name": "pdf", "produces": "application/pdf"}},
		},
	}
	cfg := &v1.Config{Documents: map[string]uiconf.DocumentConfig{
		"report": {Title: "Report"}, "summary": {Title: "Summary", EntityType: "ticket"}}}
	b := buildAt(t, f, cfg, "/document/report")
	p := b.Page
	viewCheckLens(t, p, vocab.TypeItemV1)
	text, _, _ := vocab.DecodeTextV1(viewBlock(p, "body").Props)
	if !strings.Contains(text.Markdown, "# Report") || !strings.Contains(text.Markdown, "[T-1](/entity/ticket/T-1)") ||
		text.Text != text.Markdown || !f.called("GET /api/v1/_documents/report?format=markdown") {

		t.Errorf("markdown = %q", text.Markdown)
	}
	if len(p.Links) != 1 || p.Links[0].Kind != vocab.TypeDownloadV1 ||
		p.Links[0].Props["path"] != "/download/document/report?transform=pdf" {

		t.Errorf("links = %+v", p.Links)
	}
	if len(p.Blocks) != 2 || p.Blocks[0].Label != "" || p.Blocks[1].Label != "" || len(p.Markup) != 0 ||
		p.Links[0].Label != "Export as pdf" || p.Links[0].To != "body" {

		t.Errorf("blocks = %+v, markup %+v, link %+v", p.Blocks, p.Markup, p.Links[0])
	}
	e := buildAt(t, f, cfg, "/document/summary/T-1")
	if len(e.Live) != 1 || e.Live[0].Path != "/api/v1/_documents/summary/T-1" {
		t.Errorf("anchored live = %+v", e.Live)
	}
	r, _ := New(f)
	for _, path := range []string{"/document/summary", "/document/report/T-1", "/document/ghost"} {
		target, _ := ParseTarget(path)
		if _, err := r.Build(context.Background(), cfg, target); err == nil {
			t.Errorf("%s built", path)
		}
	}
}
