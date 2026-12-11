package pages

import (
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	"github.com/vloothuis-lieuwes/halyard/go/domain/page"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

func TestTabs_Page(t *testing.T) {
	f, cfg := calendarFixture()
	f.answers["/api/v1/_sidebar"] = v1.SidebarResponse{Pages: map[string]v1.SidebarPage{"up": {
		PageHeader: uiconf.PageHeader{Label: "Upcoming"}, Mode: "steps",
		Tabs: []v1.SidebarPageTab{
			{ID: "list", Label: "List", View: "list", Target: "x"},
			{ID: "cal", Label: "Calendar", View: "calendar", Target: "cal", Prompt: "When?", DoneCheck: true},
			{ID: "doc", Label: "Doc", View: "document", Target: "d"},
		}}}}
	f.answers["/api/v1/_page_status"] = v1.PageStatusResponse{Steps: map[string]v1.PageStepStatus{"cal": {Done: true}}}
	cfg.Pages = map[string]uiconf.Page{"up": {PageHeader: uiconf.PageHeader{Label: "Upcoming"}}}
	b := buildAt(t, f, cfg, "/p/up/cal?view=week&anchor=2026-03-11")
	p := b.Page
	if p.Lens != vocab.TypeCalendarV1 || p.Title != "Upcoming" {
		t.Fatalf("lens %q title %q", p.Lens, p.Title)
	}
	viewCheckLens(t, p, vocab.TypeCalendarV1)
	// The prompt leads the page, at the root before the tabs.
	if cb := contentBlocks(p); cb[0].ID != "prompt" || cb[0].Type != vocab.TypeTextV1 ||
		p.Markup[0].At == "" || p.Markup[1].Start != "T-1" || p.Markup[1].Props["open"] != true ||
		p.Markup[2].At != "" || !strings.HasSuffix(p.Markup[1].Label, "(done)") {

		t.Errorf("tabs = %+v, first block %+v", p.Markup[:3], contentBlocks(p)[0])
	}
	if a := viewAction(p, "next"); a == nil || !strings.HasPrefix(a.To, "/p/up/cal?") {
		t.Errorf("calendar next not rebased: %+v", a)
	}
	if a := viewAction(p, "tab:list"); a == nil || a.To != "/p/up/list" {
		t.Errorf("tab action = %+v", a)
	}
	if viewAction(p, "step:back") == nil || viewAction(p, "step:next") == nil || b.Submit == nil {
		t.Error("steps or submit missing")
	}
}

func TestStepBar(t *testing.T) {
	tabs := []v1.SidebarPageTab{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "c", Label: "C"}}
	b := stepBar(LangNL, tabs, 1, map[string]bool{"a": true, "c": true}, func(t v1.SidebarPageTab) string { return "/p/x/" + t.ID })
	s, _, ok := vocab.DecodeStepsV1(b.Props)
	if !ok || !s.Numbered || b.Label != "Stappen" || len(s.Steps) != 3 {
		t.Fatalf("steps = %+v", s)
	}
	for i, want := range []vocab.Step{{Label: "A", State: vocab.StepStateDone, Path: "/p/x/a"},
		{Label: "B", State: vocab.StepStateCurrent, Path: "/p/x/b"}, {Label: "C", State: vocab.StepStateDone, Path: "/p/x/c"}} {
		if s.Steps[i] != want {
			t.Errorf("step %d = %+v, want %+v", i, s.Steps[i], want)
		}
	}
}

func TestTabs_StepBarOnDocument(t *testing.T) {
	f, cfg := calendarFixture()
	f.answers["/api/v1/_documents/report?format=markdown"] = v1.DocumentResponse{Markdown: "# Report"}
	f.answers["/api/v1/_transforms"] = []map[string]string{}
	f.answers["/api/v1/_sidebar"] = v1.SidebarResponse{Pages: map[string]v1.SidebarPage{"up": {
		PageHeader: uiconf.PageHeader{Label: "Upcoming"}, Mode: "steps",
		Tabs: []v1.SidebarPageTab{
			{ID: "cal", Label: "Calendar", View: "calendar", Target: "cal"},
			{ID: "doc", Label: "Doc", View: "document", Target: "report", Prompt: "Read it."},
		}}}}
	cfg.Pages = map[string]uiconf.Page{"up": {PageHeader: uiconf.PageHeader{Label: "Upcoming"}}}
	cfg.Documents = map[string]uiconf.DocumentConfig{"report": {Title: "Report"}}
	p := buildAt(t, f, cfg, "/p/up/doc").Page
	if err := page.Validate(p); err != nil {
		t.Fatal(err)
	}
	// The step bar and the prompt lead the page, before the header.
	if p.Blocks[0].Type != vocab.TypeStepsV1 || p.Blocks[1].ID != "prompt" || p.Blocks[2].ID != "header" {
		t.Fatalf("blocks = %+v", p.Blocks)
	}
	s, _, _ := vocab.DecodeStepsV1(p.Blocks[0].Props)
	if s.Steps[1].State != vocab.StepStateCurrent || s.Steps[0].Path != "/p/up/cal" {
		t.Errorf("steps = %+v", s)
	}
}
