package pages

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/page"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// viewRela is a fake rela for the view lenses: Do answers GETs from a map
// keyed by path without query (or with query, when that key exists), and
// records every call.
type viewRela struct {
	schema   *v1.Schema
	answers  map[string]any
	errs     map[string]error
	entities map[string]*v1.Entity
	calls    []string
	bodies   []any
	patches  []source.Patch
	patchErr error
	mu       sync.Mutex // Do may run at once for a dashboard's cards
}

func (f *viewRela) Schema(context.Context) (*v1.Schema, error) { return f.schema, nil }

func (f *viewRela) Entity(_ context.Context, _, id string, _ source.Read) (*v1.Entity, error) {
	if e, ok := f.entities[id]; ok {
		return e, nil
	}
	return nil, &source.APIError{Status: http.StatusNotFound}
}

func (f *viewRela) PatchEntity(_ context.Context, _, _ string, p source.Patch) (*v1.Entity, error) {
	f.patches = append(f.patches, p)
	if f.patchErr != nil {
		return nil, f.patchErr
	}
	return &v1.Entity{}, nil
}

func (f *viewRela) Do(_ context.Context, method, path string, in, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method+" "+path)
	f.bodies = append(f.bodies, in)
	base, _, _ := strings.Cut(path, "?")
	for _, key := range []string{method + " " + path, path, method + " " + base, base} {
		if err, ok := f.errs[key]; ok {
			return err
		}
		if a, ok := f.answers[key]; ok {
			if out == nil {
				return nil
			}
			b, err := json.Marshal(a)
			if err != nil {
				return err
			}
			return json.Unmarshal(b, out)
		}
	}
	return &source.APIError{Status: http.StatusNotFound}
}

func (f *viewRela) called(prefix string) bool {
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

// buildAt builds path with the full route table over f and cfg.
func buildAt(t *testing.T, f *viewRela, cfg *v1.Config, path string) Built {
	t.Helper()
	r, err := New(f)
	if err != nil {
		t.Fatal(err)
	}
	target, err := ParseTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Build(context.Background(), cfg, target)
	if err != nil {
		t.Fatalf("Build(%s) = %v", path, err)
	}
	return b
}

func viewCheckLens(t *testing.T, p *halyard.Page, lens string) {
	t.Helper()
	if p.Lens != lens {
		t.Fatalf("lens = %q, want %q", p.Lens, lens)
	}
	if err := page.Validate(p); err != nil {
		t.Fatalf("page invalid: %v", err)
	}
	if ok, code := vocab.CheckLens(p); !ok {
		t.Fatalf("CheckLens = %s on %+v", code, p)
	}
}

func viewBlock(p *halyard.Page, id string) *halyard.Block {
	for i := range p.Blocks {
		if p.Blocks[i].ID == id {
			return &p.Blocks[i]
		}
	}
	return nil
}

func viewAction(p *halyard.Page, id string) *halyard.Action {
	for i := range p.Actions {
		if p.Actions[i].ID == id {
			return &p.Actions[i]
		}
	}
	return nil
}

func ganttFixture() (*viewRela, *v1.Config) {
	f := &viewRela{
		schema: &v1.Schema{Entities: map[string]v1.EntityType{
			"project": {Plural: "projects", Properties: map[string]v1.PropertyDef{"s": {Type: "date"}, "e": {Type: "datetime"}}},
		}},
		answers: map[string]any{"/api/v1/_gantts/plan": v1.GanttResponse{Roots: []v1.GanttNode{{
			ID: "P-1", Type: "project", Title: "Root", Planned: &v1.GanttSpan{Start: "2026-01-01", End: "2026-01-10"},
			Rolled: &v1.GanttSpan{Start: "2026-01-01", End: "2026-01-15"}, Breach: v1.GanttBreach{After: true},
			Children: []v1.GanttNode{{ID: "P-2", Type: "project", Face: "draft", Title: "Child",
				Planned:  &v1.GanttSpan{Start: "2026-01-02", End: "2026-01-15"},
				Children: []v1.GanttNode{{ID: "P-3", Type: "project", Title: "Deep"}}}},
		}}}},
		entities: map[string]*v1.Entity{"P-2@draft": {ID: "P-2", Actions: map[string]bool{"update": true},
			Properties: map[string]any{"s": "2026-01-02", "e": "2026-01-15T09:00:00Z"},
			EditState:  v1.EditState{Versions: &v1.FieldVersions{Properties: map[string]string{"s": "vs", "e": "ve"}}}}},
	}
	cfg := &v1.Config{Gantts: map[string]uiconf.Gantt{"plan": {Title: "Plan", DefaultDepth: 2,
		Sources: map[string]uiconf.GanttSource{"project": {Start: "s", End: "e"}}}}}
	return f, cfg
}

func TestGantt_Page(t *testing.T) {
	f, cfg := ganttFixture()
	b := buildAt(t, f, cfg, "/gantt/plan")
	p := b.Page
	viewCheckLens(t, p, vocab.TypeTimelineV1)
	if len(contentBlocks(p)) != 2 || viewBlock(p, "P-2@draft") == nil {
		t.Fatalf("blocks = %+v, want P-1 and P-2@draft within depth 2", contentBlocks(p))
	}
	if len(contentMarkup(p)) != 2 {
		t.Fatalf("markup = %+v", contentMarkup(p))
	}
	root, child := contentMarkup(p)[0], contentMarkup(p)[1]
	if root.Props["count"] != int64(2) || vocab.DecorTone(root.Decor) != vocab.ToneWarning || child.Parent != root.ID ||
		child.Props["count"] != int64(-1) {

		t.Errorf("groups = %+v", contentMarkup(p))
	}
	if b.Live[0].Path != "/api/v1/_gantts/plan" {
		t.Errorf("live = %+v", b.Live)
	}
	if a := viewAction(p, "drill"); a == nil || !strings.Contains(a.To, "root={id}") {
		t.Errorf("drill = %+v", a)
	}
	view := viewAction(p, "view")
	if vf := inputsOf(p, view); view == nil || len(vf) != 1 || vf[0].Name != "q" || !isQueryForm(p, view) {
		t.Errorf("view form = %+v", view)
	}

	deep := buildAt(t, f, cfg, "/gantt/plan?depth=3&q=x").Page
	if len(contentBlocks(deep)) != 3 || !f.called("GET /api/v1/_gantts/plan?q=x") {
		t.Errorf("depth 3 blocks = %d, calls %v", len(contentBlocks(deep)), f.calls)
	}
}

func TestGantt_Reschedule(t *testing.T) {
	f, cfg := ganttFixture()
	b := buildAt(t, f, cfg, "/gantt/plan")
	submit := func(values map[string]any, pre map[string]string) *halyard.Outcome {
		t.Helper()
		o, err := submitBuilt(context.Background(), b, &halyard.Submit{Path: "/gantt/plan", Action: "reschedule",
			Subject: "P-2@draft", Values: values, Preconditions: pre})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	saw := map[string]string{"start": "2026-01-02", "end": "2026-01-15"}
	if o := submit(map[string]any{"start": "2026-01-04", "end": "2026-01-17"}, saw); o.Outcome != halyard.Stored {
		t.Fatalf("move = %+v", o)
	}
	got := f.patches[0]
	if got.Properties["s"] != "2026-01-04" || got.Properties["e"] != "2026-01-17T09:00:00Z" ||
		got.Preconditions["s"] != "vs" || got.Read.World != "" {

		t.Errorf("patch = %+v", got)
	}
	if o := submit(map[string]any{"start": "2026-01-04", "end": "2026-01-01"}, saw); o.Refused[0].Code != halyard.CodeInvalid {
		t.Errorf("end before start = %+v", o)
	}
	if o := submit(map[string]any{"start": "2026-01-04", "end": "2026-01-17"},
		map[string]string{"start": "2025-01-01", "end": "2026-01-15"}); o.Refused[0].Code != halyard.CodeStale {
		t.Errorf("old version = %+v", o)
	}
	// The stored date moved after the page was built: stale, no write.
	f.entities["P-2@draft"].Properties["s"] = "2026-02-01"
	n := len(f.patches)
	if o := submit(map[string]any{"start": "2026-01-04", "end": "2026-01-17"}, saw); o.Refused[0].Code != halyard.CodeStale || len(f.patches) != n {
		t.Errorf("moved since = %+v", o)
	}
	f.entities["P-2@draft"].Actions["update"] = false
	if o := submit(map[string]any{"start": "2026-01-04", "end": "2026-01-17"}, saw); o.Refused[0].Code != halyard.CodeForbidden {
		t.Errorf("no update = %+v", o)
	}
	// rela refuses the write: the refusal is mapped.
	f.entities["P-2@draft"].Actions["update"] = true
	f.entities["P-2@draft"].Properties["s"] = "2026-01-02"
	f.patchErr = &source.APIError{Status: http.StatusPreconditionFailed}
	if o := submit(map[string]any{"start": "2026-01-04", "end": "2026-01-17"}, saw); o.Refused[0].Code != halyard.CodeStale {
		t.Errorf("412 = %+v", o)
	}
}

func TestGantt_AsOfIsReadOnly(t *testing.T) {
	f, cfg := ganttFixture()
	p := buildAt(t, f, cfg, "/gantt/plan?as_of=2026-01-01").Page
	if viewAction(p, "reschedule") != nil || !f.called("GET /api/v1/_gantts/plan?as_of=") {
		t.Errorf("as-of page offers a drag or misses the as-of: %v", f.calls)
	}
}

func TestGantt_NotFound(t *testing.T) {
	f, cfg := ganttFixture()
	r, _ := New(f)
	for _, path := range []string{"/gantt/ghost"} {
		target, _ := ParseTarget(path)
		if _, err := r.Build(context.Background(), cfg, target); err == nil {
			t.Errorf("%s built", path)
		}
	}
	f.errs = map[string]error{"/api/v1/_gantts/plan": &source.APIError{Status: http.StatusForbidden}}
	target, _ := ParseTarget("/gantt/plan")
	if _, err := r.Build(context.Background(), cfg, target); err == nil {
		t.Error("a refused read built")
	}
	_ = url.Values{}
}

// TestGantt_Period pins the period controls the timeline draws: a period
// form with view and anchor, previous and next links for a scale, and a
// window that leaves out nodes outside it.
func TestGantt_Period(t *testing.T) {
	f, cfg := ganttFixture()
	all := buildAt(t, f, cfg, "/gantt/plan").Page
	per := viewAction(all, "period")
	pf := inputsOf(all, per)
	if per == nil || !isQueryForm(all, per) || pf[0].Name != "view" || pf[0].Value != "all" ||
		pf[1].Name != "anchor" || viewAction(all, "prev") != nil {
		t.Fatalf("period = %+v", per)
	}
	p := buildAt(t, f, cfg, "/gantt/plan?view=month&anchor=1990-01-15&q=x").Page
	prev, next := viewAction(p, "prev"), viewAction(p, "next")
	if prev == nil || next == nil || !strings.Contains(prev.To, "anchor=1989-12-01") || !strings.Contains(next.To, "anchor=1990-02-01") ||
		!strings.Contains(next.To, "q=x") {
		t.Errorf("prev, next = %+v, %+v", prev, next)
	}
	for _, b := range contentBlocks(p) {
		if b.Type == vocab.TypeRecordV1 {
			t.Errorf("bar %s shown in a month without its dates", b.ID)
		}
	}
}

// TestGantt_Dutch: the timeline's query form and legend follow the
// project's language.
func TestGantt_Dutch(t *testing.T) {
	f, cfg := ganttFixture()
	cfg.App.Language = "nl"
	p := buildAt(t, f, cfg, "/gantt/plan").Page
	view := viewAction(p, "view")
	if view == nil || view.Label != "Filteren" {
		t.Fatalf("view = %+v", view)
	}
	if in := inputsOf(p, view); len(in) != 1 || in[0].Label != "Zoeken" {
		t.Errorf("inputs = %+v", in)
	}
	for _, m := range p.Markup {
		if m.ID == formID("view") && m.Label != "Filteren" {
			t.Errorf("form label = %q", m.Label)
		}
	}
	if tl, _, _ := vocab.DecodeTimelineV1(p.Props); !strings.Contains(tl.Footer, "**Legenda:**") {
		t.Errorf("footer = %q", tl.Footer)
	}
}

// TestViewToday_LocalZone: the default anchor and the Today action of the
// timeline and calendar are today in the server's zone, not in UTC.
func TestViewToday_LocalZone(t *testing.T) {
	ams, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skip(err)
	}
	old := viewNow
	// 00:30 on 6 December in Amsterdam is still 5 December in UTC.
	viewNow = func() time.Time { return time.Date(2026, 12, 6, 0, 30, 0, 0, ams) }
	defer func() { viewNow = old }()

	f, cfg := ganttFixture()
	g := buildAt(t, f, cfg, "/gantt/plan?view=week").Page
	if in := inputsOf(g, viewAction(g, "period")); len(in) < 2 || in[1].Value != "2026-12-06" {
		t.Errorf("gantt anchor = %+v", in)
	}
	cf, ccfg := calendarFixture()
	c := buildAt(t, cf, ccfg, "/calendar/cal").Page
	if c.Props["anchor"] != "2026-12-06" {
		t.Errorf("calendar anchor = %v", c.Props["anchor"])
	}
	if a := viewAction(c, "today"); a == nil || !strings.Contains(a.To, "anchor=2026-12-06") {
		t.Errorf("calendar today = %+v", a)
	}
}

func TestEmptyGantt(t *testing.T) {
	f, cfg := ganttFixture()
	f.answers["/api/v1/_gantts/plan"] = v1.GanttResponse{}
	p := buildAt(t, f, cfg, "/gantt/plan").Page
	viewCheckLens(t, p, vocab.TypeTimelineV1)
	if len(contentBlocks(p)) != 0 || p.Props["footer"] != "Nothing to show on this timeline." {
		t.Fatalf("expected a message without bars, got %+v", p)
	}
}
