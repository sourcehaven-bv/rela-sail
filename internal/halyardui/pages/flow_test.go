package pages

import (
	"net/http"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

var flowDefs = map[string]any{"data": []map[string]any{{"name": "review", "label": "Review", "subject": "ticket"}}}

func flowRunAnswer() map[string]any {
	return map[string]any{
		"id": "R1", "flow": "review", "flow_label": "Review", "subject": "TKT-1", "subject_title": "One",
		"state": "check", "state_label": "Check", "status": "input_required", "generation": 4,
		"started": "2026-12-01T10:00:00Z", "active": true,
		"waiting": map[string]any{"roles": []string{"lead"}, "you_hold": true, "fields": []string{"title", "points", "done"},
			"branches": []map[string]any{{"to": "done", "guard": "entity.done", "holds": false}}},
		"log":      []map[string]any{{"at": "2026-12-01T10:00:00Z", "state": "check", "label": "Check", "via": "start", "by": "ann"}},
		"diagram":  "stateDiagram-v2\n  check --> done",
		"_actions": map[string]any{"complete": true, "manage": true, "cancel": true, "retry": false},
	}
}

func TestFlowTasks(t *testing.T) {
	f := newAdmFake(map[string]any{
		"GET /api/v1/_flows": flowDefs,
		"GET /api/v1/_flows/tasks?page=1&per_page=25": map[string]any{"total": 1,
			"tasks":  []map[string]any{{"run": "R1", "flow": "review", "flow_label": "Review", "state": "check", "subject": "TKT-1", "subject_title": "One"}},
			"failed": []map[string]any{{"run": "R2", "flow": "review", "state": "job", "subject": "TKT-2"}}},
		"POST /api/v1/_flows/runs/R2/_retry": struct{}{},
	})
	b := admBuild(t, f, "/flows/tasks", "flow-tasks")
	if !admHasAction(b.Page, "open:task:0") || !admHasAction(b.Page, "subject:task:0") || !admHasAction(b.Page, "filter") {
		t.Fatalf("actions %+v", b.Page.Actions)
	}
	o := admSubmit(t, b, &halyard.Submit{Action: "retry:failed:0", Subject: "failed:0"})
	if o.Outcome != halyard.Stored || f.posts()[0].path != "/api/v1/_flows/runs/R2/_retry" {
		t.Fatalf("retry = %+v %+v", o, f.posts())
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "retry:failed:0", Subject: "task:0"})
	if o.Outcome != halyard.Refused {
		t.Fatalf("retry on a waiting task = %+v", o)
	}
}

func TestFlowRunsFilterAndPaging(t *testing.T) {
	runs := make([]map[string]any, 0)
	runs = append(runs, flowRunAnswer(), map[string]any{"id": "R3", "flow": "review", "status": "completed"})
	f := newAdmFake(map[string]any{
		"GET /api/v1/_flows": flowDefs,
		"GET /api/v1/_flows/runs?flow=review&page=2&per_page=25&status=completed": map[string]any{"runs": runs, "total": 80},
	})
	b := admBuild(t, f, "/flows/runs?flow=review&status=completed&page=2", "flow-runs")
	var next string
	for _, a := range b.Page.Actions {
		if a.ID == "page:next" {
			next = a.To
		}
		if a.ID == "filter" && inputsOf(b.Page, &a)[1].Value != "completed" {
			t.Errorf("status filter value %v", inputsOf(b.Page, &a)[1].Value)
		}
	}
	if next != "/flows/runs?flow=review&page=3&status=completed" {
		t.Fatalf("next = %q", next)
	}
	if admHasAction(b.Page, "subject:run:R3") {
		t.Fatal("a run without a readable subject links to it")
	}
}

func TestFlowsNotDeclared(t *testing.T) {
	r, _ := New(newAdmFake(nil))
	for _, p := range []string{"/flows/tasks", "/flows/runs", "/flows/runs/R1"} {
		tg, _ := ParseTarget(p)
		if _, err := r.Build(t.Context(), nil, tg); err == nil {
			t.Errorf("%s built without flows", p)
		}
	}
}

func TestFlowRunStep(t *testing.T) {
	f := newAdmFake(map[string]any{
		"GET /api/v1/_flows":         flowDefs,
		"GET /api/v1/_flows/runs/R1": flowRunAnswer(),
		"POST /api/v1/_flows/runs/R1/_complete": map[string]any{"moved": false, "problem": "blocked",
			"warnings": []map[string]any{{"field": "title", "message": "too short"}}},
		"POST /api/v1/_flows/runs/R1/_cancel": struct{}{},
	})
	b := admBuild(t, f, "/flows/runs/R1", "flow-run")
	if len(b.Live) != 2 || b.Live[0].Path != "/api/v1/_flows/runs/R1" || b.Live[1].Path != "/api/v1/tickets/TKT-1" {
		t.Fatalf("live = %+v", b.Live)
	}
	var step *halyard.Action
	for i := range b.Page.Actions {
		if b.Page.Actions[i].ID == "complete" {
			step = &b.Page.Actions[i]
		}
	}
	sf := declared(b, "complete")
	if step == nil || len(sf) != 3 || sf[0].Value != "One" || sf[1].Type != "number" || sf[2].Type != "boolean" {

		t.Fatalf("step = %+v", step)
	}
	if admHasAction(b.Page, "retry") || !admHasAction(b.Page, "cancel") || !admHasAction(b.Page, "subject") {
		t.Fatalf("actions %+v", b.Page.Actions)
	}
	// Without the generation the user saw, the step is stale.
	o := admSubmit(t, b, &halyard.Submit{Action: "complete", Subject: "run", Values: map[string]any{"title": "Two"}})
	if o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeStale {
		t.Fatalf("no generation = %+v", o)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "complete", Subject: "run",
		Preconditions: map[string]string{"generation": "3"},
		Values:        map[string]any{"title": "Two", "points": "3", "done": false}})
	if o.Outcome != halyard.Stored || len(o.Warnings) != 2 {
		t.Fatalf("complete = %+v", o)
	}
	body := f.posts()[0].body
	if !strings.Contains(body, `"generation":3`) || !strings.Contains(body, `"title":"Two"`) ||
		strings.Contains(body, "points") || !strings.Contains(body, `"done":false`) {

		t.Fatalf("complete body %s: want generation 3 and the changed fields only", body)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "complete", Subject: "run",
		Preconditions: map[string]string{"generation": "4"}, Values: map[string]any{"points": "x"}})
	if o.Outcome != halyard.Refused || o.Refused[0].Path != "/values/points" {
		t.Fatalf("bad number = %+v", o)
	}
	if a := actionByID(b.Page, "cancel"); a == nil || a.Weight != "danger" || a.Confirm == "" {
		t.Fatalf("cancel action = %+v", a)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "cancel", Subject: "run"})
	if o.Outcome != halyard.Stored {
		t.Fatalf("cancel = %+v", o)
	}
}

func TestFlowRunMovedOn(t *testing.T) {
	f := newAdmFake(map[string]any{
		"GET /api/v1/_flows":                    flowDefs,
		"GET /api/v1/_flows/runs/R1":            flowRunAnswer(),
		"POST /api/v1/_flows/runs/R1/_complete": &source.APIError{Status: http.StatusConflict},
	})
	b := admBuild(t, f, "/flows/runs/R1", "")
	o := admSubmit(t, b, &halyard.Submit{Action: "complete", Subject: "run",
		Preconditions: map[string]string{"generation": "4"}, Values: map[string]any{"title": "Two"}})
	if o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeStale {
		t.Fatalf("moved on = %+v", o)
	}
}

func TestFlowRunPlainReader(t *testing.T) {
	run := flowRunAnswer()
	run["_actions"] = map[string]any{"complete": false}
	run["waiting"].(map[string]any)["you_hold"] = false
	f := newAdmFake(map[string]any{"GET /api/v1/_flows": flowDefs, "GET /api/v1/_flows/runs/R1": run})
	b := admBuild(t, f, "/flows/runs/R1", "")
	w := admBlock(b.Page, "waiting")
	if w == nil || w.Props["text"] != "This step is waiting for someone else." {
		t.Fatalf("waiting = %+v", w)
	}
	if admBlock(b.Page, "diagram") != nil || admBlock(b.Page, "log:0") != nil || admHasAction(b.Page, "complete") {
		t.Fatal("a reader who does not manage the flow sees how it works")
	}
}

func TestFlowRunParallel(t *testing.T) {
	run := flowRunAnswer()
	run["parallel"] = []map[string]any{
		{"branch": "a", "state": "x", "status": "input_required", "generation": 7, "complete": true,
			"waiting": map[string]any{"fields": []string{"title"}}},
		{"branch": "b", "state": "y", "status": "working", "arrived": true},
	}
	f := newAdmFake(map[string]any{"GET /api/v1/_flows": flowDefs, "GET /api/v1/_flows/runs/R1": run,
		"POST /api/v1/_flows/runs/R1/_complete": map[string]any{}})
	b := admBuild(t, f, "/flows/runs/R1", "flow-run-parallel")
	if admHasAction(b.Page, "complete") || !admHasAction(b.Page, "complete:a") || admHasAction(b.Page, "complete:b") {
		t.Fatalf("actions %+v", b.Page.Actions)
	}
	o := admSubmit(t, b, &halyard.Submit{Action: "complete:a", Subject: "branch:a", Values: map[string]any{"title": "Z"}})
	if o.Outcome != halyard.Stored || !strings.Contains(f.posts()[0].body, `"generation":7`) {
		t.Fatalf("branch step = %+v %+v", o, f.posts())
	}
}
