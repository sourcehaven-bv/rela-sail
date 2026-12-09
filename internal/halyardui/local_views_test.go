package halyardui_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// viewCaps holds every vocabulary type, so pages keep their lens.
var viewCaps = strings.Join(append(append([]string{}, vocab.Names...), "nav@1", "halyard-components.sidebar@1"), ",")

// ganttSchema is a self-referential containment schema: project contains
// project, project has-epic epic. The gantt maps each type's date roles
// under different property names, as real schemas do.
const ganttSchema = `version: "1.0"
entities:
  project:
    label: Project
    id_prefix: PRJ-
    display_property: title
    properties:
      title: {type: string, required: true}
      planned_start: {type: date}
      planned_end: {type: date}
      target_date: {type: date}
      status: {type: string}
  epic:
    label: Epic
    id_prefix: EPIC-
    display_property: title
    properties:
      title: {type: string, required: true}
      start: {type: date}
      end: {type: date}
relations:
  contains: {label: contains, from: [project], to: [project]}
  has-epic: {label: has epic, from: [project], to: [epic]}
`

const ganttDataEntry = `app:
  name: Gantt Test
gantts:
  plan:
    title: Plan
    hierarchy: [contains, has-epic]
    sources:
      project: {start: planned_start, end: planned_end, committed: target_date}
      epic: {start: start, end: end}
`

// The gantt page is a timeline with server spans, and a drag writes the
// planned dates through rela with the version the user saw.
func TestLocalViews_GanttDrag(t *testing.T) {
	h := openProject(t, fixture{
		schema:    ganttSchema,
		dataEntry: ganttDataEntry,
		entities: []testEntity{
			ent("PRJ-1", "project", "title", "Launch", "planned_start", "2026-01-05", "planned_end", "2026-01-20"),
			ent("EPIC-1", "epic", "title", "Design", "start", "2026-01-05", "end", "2026-01-25"),
			ent("PRJ-2", "project", "title", "Docs", "planned_start", "2026-01-05", "planned_end", "2026-01-20"),
		},
		relations: [][3]string{{"PRJ-1", "has-epic", "EPIC-1"}},
	}).handler

	p := decodePage(t, halyardPage(h, "/gantt/plan", viewCaps))
	if ok, code := vocab.CheckLens(p); !ok || p.Lens != vocab.TypeTimelineV1 {
		t.Fatalf("lens %q check %q", p.Lens, code)
	}
	// A project whose epics end after its plan shows the rolled span with
	// the plan beside it, and cannot be dragged.
	prj := blockByID(p, "PRJ-1")
	if prj == nil {
		t.Fatalf("no PRJ-1 in %+v", p.Blocks)
	}
	if bar, _, _ := vocab.DecodeRecordV1(prj.Props); prj.Type != vocab.TypeRecordV1 || bar.Plan == nil ||
		bar.Plan.End != "2026-01-20" || bar.Span.End != "2026-01-25" || prj.V["start"] != "" {

		t.Fatalf("PRJ-1 = %+v", prj)
	}
	if prj := blockByID(p, "PRJ-2"); prj == nil || prj.V["start"] != "2026-01-05" {
		t.Fatalf("PRJ-2 = %+v", prj)
	}
	if p.Markup[0].ID != "g:PRJ-1" || p.Markup[0].Props["span"] == nil || slices.ContainsFunc(p.Markup[1:], func(m halyard.Markup) bool {
		return m.Kind != baseline.TypeFormV1
	}) {
		t.Fatalf("markup = %+v, want one group with the rolled span", p.Markup)
	}
	if got := vocab.DecorTone(p.Markup[0].Decor); got != vocab.ToneWarning {
		t.Errorf("group tone = %v, want warning for the breach after the plan", got)
	}

	move := halyard.Submit{Path: "/gantt/plan", Action: "reschedule", Subject: "PRJ-2",
		Values:        map[string]any{"start": "2026-01-07", "end": "2026-01-22"},
		Preconditions: map[string]string{"start": "2026-01-05", "end": "2026-01-20"}}
	if o := submit(t, h, move, viewCaps); o.Outcome != halyard.Stored {
		t.Fatalf("move = %+v", o)
	}
	after := blockByID(decodePage(t, halyardPage(h, "/gantt/plan", viewCaps)), "PRJ-2")
	if after == nil || after.V["start"] != "2026-01-07" || after.V["end"] != "2026-01-22" {
		t.Fatalf("PRJ-2 after the move = %+v", after)
	}
	if o := submit(t, h, move, viewCaps); o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeStale {
		t.Errorf("move with the old versions = %+v, want stale", o)
	}
	move.Preconditions = nil
	if o := submit(t, h, move, viewCaps); o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeInvalid {
		t.Errorf("move without versions = %+v, want invalid", o)
	}
}

const sankeySchema = `version: "1.0"
entities:
  risk: {label: RISK, id_prefix: RISK-, display_property: title, properties: {title: {type: string, required: true}, status: {type: string}, num: {type: string}}}
  control: {label: CTL, id_prefix: CTL-, display_property: title, properties: {title: {type: string, required: true}, status: {type: string}, num: {type: string}}}
  clause: {label: CL, id_prefix: CL-, display_property: title, properties: {title: {type: string, required: true}, status: {type: string}, num: {type: string}}}
  evidence: {label: EV, id_prefix: EV-, display_property: title, properties: {title: {type: string, required: true}, status: {type: string}, num: {type: string}}}
relations:
  mitigated-by: {label: mitigated by, from: [risk], to: [control]}
  covers: {label: covers, from: [control], to: [clause]}
  evidenced-by: {label: evidenced by, from: [control], to: [evidence]}
`

const sankeyDataEntry = `app:
  name: Sankey Test
sankeys:
  flow:
    title: Flow
    columns: [[risk], [control], [clause]]
    edges: [mitigated-by, covers]
    types:
      control: {order: num, color_by: status}
`

// The sankey page draws rela's nodes and links as one flow block and lists
// every node so it can be opened.
func TestLocalViews_Sankey(t *testing.T) {
	h := openProject(t, fixture{
		schema:    sankeySchema,
		dataEntry: sankeyDataEntry,
		entities: []testEntity{
			ent("RISK-1", "risk", "title", "Phishing"),
			ent("RISK-2", "risk", "title", "Loss"),
			ent("CTL-1", "control", "title", "MFA", "status", "done", "num", "1.1"),
			ent("CTL-2", "control", "title", "Backups", "status", "planned", "num", "1.2"),
			ent("CL-1", "clause", "title", "A.5"),
		},
		relations: [][3]string{
			{"RISK-1", "mitigated-by", "CTL-1"},
			{"RISK-2", "mitigated-by", "CTL-2"},
			{"CTL-1", "covers", "CL-1"},
		},
	}).handler
	p := decodePage(t, halyardPage(h, "/sankey/flow", viewCaps))
	flow, _, ok := vocab.DecodeFlowV1(p.Blocks[0].Props)
	if !ok || len(flow.Nodes) != 5 || len(flow.Edges) != 3 {
		t.Fatalf("flow = %+v", flow)
	}
	for _, e := range flow.Edges {
		if e.Value != 1 {
			t.Errorf("edge %+v, want value 1", e)
		}
	}
	if blockByID(p, "CTL-1") == nil {
		t.Errorf("no entry for CTL-1 in %+v", p.Blocks)
	}
	if rec := halyardPage(h, "/sankey/ghost", viewCaps); rec.Code != http.StatusNotFound {
		t.Errorf("unknown sankey = %d", rec.Code)
	}
}

// A download path that no route serves, or that rela refuses, is the same
// 404, and never served inline.
func TestLocalViews_DownloadNotFound(t *testing.T) {
	h := openProject(t, fixture{}).handler
	for _, path := range []string{"/download/nope", "/download/document/ghost?transform=pdf",
		"/download/document/ghost?transform=..%2Fx"} {
		rec := serveGet(h, halyardui.Prefix+path)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), halyard.CodeNotFound) {
			t.Errorf("%s = %d %s, want 404 not_found", path, rec.Code, rec.Body)
		}
	}
}
