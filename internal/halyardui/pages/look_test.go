package pages

import (
	"reflect"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

func lookSchema() *v1.Schema {
	schema := navSchema()
	tk := schema.Entities["ticket"]
	tk.Properties["tags"] = v1.PropertyDef{Type: "enum", List: true, Values: []string{"red", "blue", "x"},
		Labels: map[string]string{"red": "Rood"}}
	tk.Properties["site"] = v1.PropertyDef{Type: "string", Display: &v1.PropertyDisplay{LinkDisplay: v1.LinkDisplay{Link: true}}}
	tk.Properties["mail"] = v1.PropertyDef{Type: "string",
		Display: &v1.PropertyDisplay{LinkDisplay: v1.LinkDisplay{Link: true, LinkText: "Mail us"}}}
	tk.Properties["jira"] = v1.PropertyDef{Type: typeExternalRef, System: "Jira"}
	tk.Properties["photo"] = v1.PropertyDef{Type: "file", Display: &v1.PropertyDisplay{Image: true}}
	tk.Properties["doc"] = v1.PropertyDef{Type: "file"}
	schema.Entities["ticket"] = tk
	return schema
}

// swatch is a test swatch.
func swatch(slot, of int) *vocab.Swatch {
	return &vocab.Swatch{Slot: int64(slot), Of: int64(of)}
}

func TestDecorate(t *testing.T) {
	cfg := &v1.Config{Styles: map[string]map[string]string{
		"tags": {"red": "badge-red"}, "status": {"open": "badge-blue"},
	}}
	v := NewValues(lookSchema(), cfg, LangEN)
	var lk FieldLook
	v.Decorate("ticket", "tags", []any{"red", "x", ""}, &lk)
	v.Decorate("ticket", "status", "open", &lk)
	v.Decorate("ticket", "site", "https://example.com/a?b=1", &lk)
	v.Decorate("ticket", "mail", "mailto:a@example.com?bcc=evil@example.com", &lk)
	v.Decorate("ticket", "jira", map[string]any{"id": "ABC-1", "url": "https://jira.example/browse/ABC-1"}, &lk)
	v.Decorate("ticket", "title", "plain", &lk)
	v.Decorate("ticket", "tags", nil, nil)

	// A styled value gets its slot in the enum; an unstyled one none.
	wantTags := []vocab.Fieldtag{{Field: "tags", Label: "Rood", Color: swatch(1, 3)}, {Field: "tags", Label: "X"}}
	if !reflect.DeepEqual(lk.Tags, wantTags) {
		t.Errorf("tags = %+v", lk.Tags)
	}
	if want := []vocab.Look{vocab.ColorLook("status", *swatch(1, 3))}; !reflect.DeepEqual(lk.Looks, want) {
		t.Errorf("looks = %+v (a multi-select gets tags, not a look)", lk.Looks)
	}
	want := map[string]string{"site": "https://example.com/a?b=1", "mail": "mailto:a@example.com",
		"jira": "https://jira.example/browse/ABC-1"}
	if len(lk.Links) != len(want) {
		t.Fatalf("links = %+v", lk.Links)
	}
	for _, l := range lk.Links {
		if want[l.Field] != l.Href {
			t.Errorf("link %s = %q, want %q", l.Field, l.Href, want[l.Field])
		}
	}
	if got := v.Text("ticket", "mail", "mailto:a@example.com"); got != "Mail us" {
		t.Errorf("link text = %q", got)
	}
	if got := v.Text("ticket", "jira", map[string]any{"id": "ABC-1"}); got != "ABC-1" {
		t.Errorf("external ref text = %q", got)
	}
}

func TestLinkHref(t *testing.T) {
	for in, want := range map[string]string{
		"https://x.example/a":        "https://x.example/a",
		"http://x.example":           "http://x.example",
		"mailto:a@b.example?cc=c":    "mailto:a@b.example",
		"javascript:alert(1)":        "",
		"data:text/html,x":           "",
		"https://u:p@x.example":      "",
		"https:///nohost":            "",
		"mailto:":                    "",
		"ftp://x.example":            "",
		"x.example":                  "",
		"https://x.example/\r\nSet:": "",
		"":                           "",
		"%zz":                        "",
	} {
		if got := linkHref(in); got != want {
			t.Errorf("linkHref(%q) = %q, want %q", in, got, want)
		}
	}
	v := NewValues(lookSchema(), nil, LangEN)
	var lk FieldLook
	v.Decorate("ticket", "jira", map[string]any{"id": "A", "url": "mailto:a@b.example"}, &lk)
	v.Decorate("ticket", "jira", []any{"A"}, &lk)
	v.Decorate("ticket", "site", []any{"javascript:x"}, &lk)
	v.Decorate("ticket", "site", []any{"https://x.example"}, &lk)
	if len(lk.Links) != 1 || lk.Links[0].Href != "https://x.example" {
		t.Errorf("links = %+v (an external ref links only http and https)", lk.Links)
	}
}

func TestThumb(t *testing.T) {
	v := NewValues(lookSchema(), nil, LangEN)
	got := v.Thumb("ticket", "tickets", "T-1", map[string]any{
		"doc":   "attachments/T-1/doc/aa/report.pdf",
		"photo": []any{`attachments\T-1\photo\bb\z.png`, "attachments/T-1/photo/cc/a b.png", "./"},
	})
	if want := "/download/file/tickets/T-1/photo/a%20b.png"; got != want {
		t.Errorf("Thumb = %q, want %q", got, want)
	}
	for _, props := range []map[string]any{{}, {"photo": ".."}, {"doc": "x.pdf"}} {
		if got := v.Thumb("ticket", "tickets", "T-1", props); got != "" {
			t.Errorf("Thumb(%v) = %q, want none", props, got)
		}
	}
	if NewValues(nil, nil, LangEN).Thumb("ticket", "tickets", "T-1", nil) != "" {
		t.Error("Thumb without a schema")
	}
}

func TestGantt_PlanAndMarkers(t *testing.T) {
	f, cfg := ganttFixture()
	root := &f.answers["/api/v1/_gantts/plan"].(v1.GanttResponse).Roots[0]
	root.Committed = "2026-01-12"
	p := buildAt(t, f, cfg, "/gantt/plan").Page
	b := viewBlock(p, "P-1")
	if b == nil {
		t.Fatal("no bar P-1")
	}
	bar, _, ok := decodeRec(b)
	if !ok || bar.Plan == nil || bar.Plan.Start != "2026-01-01" || bar.Plan.End != "2026-01-10" ||
		bar.Span.End != "2026-01-15" {

		t.Fatalf("bar = %+v plan %+v", bar, bar.Plan)
	}
	if len(bar.Markers) != 1 || bar.Markers[0].At != "2026-01-12" || bar.Markers[0].Tone != vocab.MarkerToneWarning {
		t.Errorf("markers = %+v", bar.Markers)
	}
	if b.V != nil {
		t.Errorf("a bar drawn over its rolled span is not dragged: v = %+v", b.V)
	}
	child, _, _ := decodeRec(viewBlock(p, "P-2@draft"))
	if child.Plan != nil || len(child.Markers) != 0 {
		t.Errorf("child = %+v", child)
	}
}
