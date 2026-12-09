package pages

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// tickAPI is the fake API with a body of two task items.
func tickAPI(body string, update bool) *entityFakeAPI {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		e := testEntity()
		e.Content = body
		e.Actions["update"] = update
		return testView(e), nil
	}
	return f
}

const tickBody = "## Plan\n\n- [ ] one\n- [x] two\n\n```\n- [ ] not a task\n```\n"

func TestEntityPage_TickTask(t *testing.T) {
	f := tickAPI(tickBody, true)
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	a := actionByID(b.Page, actTick)
	if !vocab.TickAction(a) || !slices.Equal(a.Touches, []string{"content"}) {
		t.Fatalf("tick = %+v", a)
	}
	if body := block(b.Page, bodyBlock); !slices.Contains(b.Page.Classes[body.Class].Actions, actTick) {
		t.Fatalf("the body's class does not list the tick: %+v", b.Page.Classes[body.Class])
	}
	pre := map[string]string{"content": "vc"}
	out := submit(t, ctx, b, halyard.Submit{Action: actTick, Subject: bodyBlock, Preconditions: pre,
		Values: map[string]any{"task": "0", "done": "true", "text": "one"}})
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if out.Outcome != halyard.Stored || c.body["content"] != "## Plan\n\n- [x] one\n- [x] two\n\n```\n- [ ] not a task\n```\n" ||
		c.body["preconditions"].(map[string]any)["content"] != "vc" {

		t.Fatalf("tick = %+v, patch %+v", out, c.body)
	}

	for name, c := range map[string]struct {
		values map[string]any
		pre    map[string]string
		code   string
	}{
		"no values":   {nil, pre, halyard.CodeNeedsInput},
		"bad index":   {map[string]any{"task": "01", "done": "true", "text": "one"}, pre, halyard.CodeInvalid},
		"bad state":   {map[string]any{"task": "0", "done": "yes", "text": "one"}, pre, halyard.CodeInvalid},
		"moved text":  {map[string]any{"task": "0", "done": "true", "text": "two"}, pre, halyard.CodeStale},
		"no such":     {map[string]any{"task": "2", "done": "true", "text": "not a task"}, pre, halyard.CodeStale},
		"no token":    {map[string]any{"task": "1", "done": "false", "text": "two"}, nil, halyard.CodeStale},
		"wrong token": {map[string]any{"task": "1", "done": "false", "text": "two"}, map[string]string{"content": "old"}, halyard.CodeStale},
	} {
		if name == "wrong token" {
			f.handlers["PATCH /api/v1/tickets/TKT-1"] = func(url.Values, map[string]any) (any, error) {
				return nil, &source.APIError{Status: http.StatusPreconditionFailed, Conflicts: &v1.FieldConflicts{Content: &v1.Conflict{}}}
			}
		}
		out := submit(t, ctx, b, halyard.Submit{Action: actTick, Subject: bodyBlock, Preconditions: c.pre, Values: c.values})
		if out.Outcome != halyard.Refused || out.Refused[0].Code != c.code {
			t.Errorf("%s = %+v, want %s", name, out, c.code)
		}
	}
}

func TestEntityPage_TickNeedsUpdateAndTasks(t *testing.T) {
	ctx := context.Background()
	for _, f := range []*entityFakeAPI{tickAPI(tickBody, false), tickAPI("no tasks", true)} {
		b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
		if actionByID(b.Page, actTick) != nil {
			t.Errorf("tick offered: %+v", actionByID(b.Page, actTick))
		}
	}
	if sameTasks("- [ ] a", "- [x] a") || sameTasks("- [ ] a", "") || !sameTasks("# H\n- [ ] a", "- [ ] a") {
		t.Error("sameTasks")
	}
}

// A client that draws no boxes sends the tick without values: the action
// form page asks which item, and its submit, the item alone, toggles it.
func TestEntityPage_TickFromTheFormPage(t *testing.T) {
	f := tickAPI(tickBody, true)
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	out := submit(t, ctx, b, halyard.Submit{Action: actTick, Subject: bodyBlock})
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeNeedsInput || out.To == "" {
		t.Fatalf("no values = %+v, want needs_input with the form page", out)
	}
	pre := map[string]string{"content": "vc"}
	out = submit(t, ctx, b, halyard.Submit{Action: actTick, Subject: bodyBlock, Preconditions: pre,
		Values: map[string]any{"task": "1"}})
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if out.Outcome != halyard.Stored || c.body["content"] != "## Plan\n\n- [ ] one\n- [ ] two\n\n```\n- [ ] not a task\n```\n" {
		t.Fatalf("form tick = %+v, patch %+v", out, c.body)
	}
	for _, task := range []string{"2", "01", "-1", "x"} {
		out := submit(t, ctx, b, halyard.Submit{Action: actTick, Subject: bodyBlock, Preconditions: pre,
			Values: map[string]any{"task": task}})
		if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeInvalid {
			t.Errorf("task %q = %+v, want invalid", task, out)
		}
	}
}
