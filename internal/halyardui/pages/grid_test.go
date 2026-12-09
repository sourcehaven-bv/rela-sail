package pages

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

func TestGrid_Page(t *testing.T) {
	ts := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	f := &viewRela{
		schema: &v1.Schema{Entities: map[string]v1.EntityType{"person": {Plural: "people"}}},
		answers: map[string]any{
			"/api/v1/_records": map[string]any{"types": []map[string]any{{"key": "hours", "fields": map[string]any{"h": map[string]any{"type": "decimal"}}}}},
			"/api/v1/people":   v1.ListResponse{Data: []v1.Entity{{ID: "P-1", Title: "Ann"}, {ID: "P-2", Title: "Bob"}}},
			"/api/v1/_records/hours/_batch": map[string]any{"records": []gridRecord{
				{ID: "r1", Owner: "P-1", TS: ts, Revision: 2, Fields: map[string]any{"h": "3"}},
				{ID: "r2", Owner: "P-2", TS: ts, Fields: map[string]any{"h": "1"}},
				{ID: "r3", Owner: "P-2", TS: ts, Fields: map[string]any{"h": "2"}},
			}},
			"/api/v1/_records/hours/_aggregate": map[string]any{"points": []map[string]any{{"owner": "P-1", "sum": "3"}}},
			"/api/v1/_records/hours/_aggregate?bucket=day&field=h&from=2026-03-09T00%3A00%3A00Z&owner=P-1&owner=P-2&per_owner=true&to=2026-03-16T00%3A00%3A00Z": map[string]any{
				"points": []map[string]any{{"owner": "P-1", "start": "2026-03-10T00:00:00Z", "sum": "3"},
					{"owner": "P-2", "start": "2026-03-10T00:00:00Z", "sum": "3"}}},
			"POST /api/v1/_records/hours": map[string]any{},
		},
		errs: map[string]error{"PATCH /api/v1/_records/hours/r1": &source.APIError{Status: http.StatusConflict}},
	}
	cfg := &v1.Config{
		Grids: map[string]uiconf.Grid{"week": {Records: "hours", Value: "h", Owners: "people"}},
		Lists: map[string]v1.List{"people": {List: uiconf.List{EntityType: "person"}}},
	}
	b := buildAt(t, f, cfg, "/grid/week?week=2026-03-11")
	p := b.Page
	viewCheckLens(t, p, vocab.TypeTableV1)
	ann, bob := viewBlock(p, "P-1"), viewBlock(p, "P-2")
	if ann.V["d2026-03-10"] != "r1:2" || !strings.Contains(ann.Class, "d2026-03-10") {
		t.Errorf("Ann = %+v", ann)
	}
	if strings.Contains(bob.Class, "d2026-03-10") {
		t.Errorf("a cell with two records is editable: %+v", bob)
	}
	if r, _, _ := decodeRec(ann); r.Fields[1].Kind != "number" || r.Fields[1].Raw != "3" {
		t.Errorf("Ann Tuesday = %+v, want a raw number", r.Fields[1])
	}
	row, _, _ := decodeRec(bob)
	if row.Fields[1].Value != "3" {
		t.Errorf("Bob Tuesday = %q, want rela's cell sum", row.Fields[1].Value)
	}
	if ann, _, _ := decodeRec(viewBlock(p, "P-1")); ann.Fields[daysPerWeek].Value != "3" {
		t.Errorf("Ann's total = %q, want rela's row total", ann.Fields[daysPerWeek].Value)
	}
	submit := func(field, value, pre string) *halyard.Outcome {
		o, err := submitBuilt(context.Background(), b, &halyard.Submit{Path: "/grid/week", Action: "cell:" + field,
			Subject: "P-1", Field: field, Values: map[string]any{"value": value}, Preconditions: map[string]string{field: pre}})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	if o := submit("d2026-03-11", "4", "empty"); o.Outcome != halyard.Stored || !f.called("POST /api/v1/_records/hours") {
		t.Errorf("append = %+v %v", o, f.calls)
	}
	if o := submit("d2026-03-10", "5", "r1:2"); o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeStale {
		t.Errorf("409 = %+v", o)
	}
	if o := submit("d2026-03-10", "x", "r1:2"); o.Refused[0].Code != halyard.CodeInvalid {
		t.Errorf("not a number = %+v", o)
	}
	if o := submit("d2026-03-10", "5", "r1:1"); o.Refused[0].Code != halyard.CodeStale {
		t.Errorf("old revision = %+v", o)
	}
	a := viewAction(p, "cell:d2026-03-10")
	if e, ok := vocab.ActionEdit(a); !ok || e.Input != vocab.EditInputNumber || e.Step != "" || a.Optimistic != "set" {
		t.Fatalf("cell action = %+v, edit %+v", a, e)
	}
	// A whole-number value field steps by one.
	f.answers["/api/v1/_records"] = map[string]any{"types": []map[string]any{{"key": "hours", "fields": map[string]any{"h": map[string]any{"type": "integer"}}}}}
	if e, _ := vocab.ActionEdit(viewAction(buildAt(t, f, cfg, "/grid/week?week=2026-03-11").Page, "cell:d2026-03-10")); e.Step != "1" {
		t.Errorf("integer cell edit = %+v", e)
	}
	o, err := submitBuilt(context.Background(), b, &halyard.Submit{Path: "/grid/week", Action: "cell:d2026-03-10",
		Subject: "P-1", Field: "d2026-03-10", Preconditions: map[string]string{"d2026-03-10": "r1:2"}})
	if to, ok := action.NeedsInput(o); err != nil || !ok || !strings.Contains(to, "a=cell%3Ad2026-03-10") {
		t.Errorf("a submit without a value = %+v, %v; want needs_input with the form page", o, err)
	}
}
