package pages

import (
	"context"
	"net/url"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

// The job page draws rela's job as log@1, offers cancel while it runs, and
// watches the job's own path.
func TestJobPage(t *testing.T) {
	f := newAdmFake(map[string]any{
		"GET /api/v1/_jobs/J1": map[string]any{"id": "J1", "command": "deploy", "label": "Deploy",
			"lines": []string{"one", "two"}, "dropped": 3, "done": false,
			"files": []map[string]any{{"label": "out.txt", "token": "t"}}},
		"POST /api/v1/_jobs/J1/_cancel": struct{}{},
	})
	b := admBuild(t, f, "/job/J1", "job")
	log, _, ok := vocab.DecodeLogV1(block(b.Page, "log").Props)
	if !ok || len(log.Lines) != 2 || log.Dropped != 3 || log.State != vocab.LogV1StateRunning {
		t.Fatalf("log = %+v", log)
	}
	if len(b.Live) != 1 || b.Live[0].Path != "/api/v1/_jobs/J1" {
		t.Fatalf("live = %+v", b.Live)
	}
	if o := admSubmit(t, b, &halyard.Submit{Action: "cancel", Subject: "job"}); o.Outcome != halyard.Stored ||
		f.posts()[0].path != "/api/v1/_jobs/J1/_cancel" {

		t.Fatalf("cancel = %+v %+v", o, f.posts())
	}

	f.answers["GET /api/v1/_jobs/J1"] = map[string]any{"id": "J1", "command": "deploy", "lines": []string{"x"},
		"done": true, "success": false, "error": "boom"}
	b = admBuild(t, f, "/job/J1", "")
	log, _, _ = vocab.DecodeLogV1(block(b.Page, "log").Props)
	if log.State != vocab.LogV1StateFailed || admHasAction(b.Page, "cancel") ||
		len(log.Lines) != 2 || log.Lines[1] != "Error: boom" {
		t.Fatalf("ended job = %+v, actions %+v", log, b.Page.Actions)
	}
	f.answers["GET /api/v1/_jobs/J1"] = map[string]any{"id": "J1", "command": "deploy", "lines": []string{"Error: boom"},
		"done": true, "success": false, "error": "boom"}
	b = admBuild(t, f, "/job/J1", "")
	if log, _, _ = vocab.DecodeLogV1(block(b.Page, "log").Props); len(log.Lines) != 1 {
		t.Fatalf("ended job = %+v, actions %+v", log, b.Page.Actions)
	}
}

// A command on the entity toolbar starts a job for the entity and opens
// the job page as a task.
func TestEntityPage_CommandStartsAJob(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_commands"] = func(url.Values, map[string]any) (any, error) {
		return []map[string]any{{"id": "deploy", "label": "Deploy", "context": "entity", "confirm": "Deploy now?"}}, nil
	}
	var started url.Values
	f.handlers["POST /api/v1/_jobs"] = func(q url.Values, _ map[string]any) (any, error) {
		started = q
		return map[string]any{"id": "J9"}, nil
	}
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	var cmd *halyard.Action
	for i := range b.Page.Actions {
		if b.Page.Actions[i].ID == "cmd:deploy" {
			cmd = &b.Page.Actions[i]
		}
	}
	if cmd == nil || cmd.Confirm != "Deploy now?" || len(declared(b, "cmd:deploy")) != 0 || cmd.Scope.Level != halyard.LevelPage {
		t.Fatalf("command action = %+v, want a page action with a confirm", cmd)
	}
	o := submit(t, ctx, b, halyard.Submit{Action: "cmd:deploy", Subject: entityBlock})
	if o.Outcome != halyard.Stored || o.To != "/job/J9" || o.Intent != "task" ||
		started.Get("command") != "deploy" || started.Get("entity_id") != "TKT-1" {

		t.Fatalf("command = %+v, started %v", o, started)
	}
}
