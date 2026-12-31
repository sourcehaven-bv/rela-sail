//go:build sqlite

package designer

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	h "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
)

func studioFixture(t *testing.T) (*Editor, func(string, string, object) string) {
	t.Helper()
	dir := t.TempDir()
	original := filepath.Join(dir, "Original.rela")
	ctx := context.Background()
	if err := localbackend.NewDocument(ctx, "../../cmd/sail-apple/templates/tasks", original); err != nil {
		t.Fatal(err)
	}
	e, err := New(Request{Path: original, Destination: filepath.Join(dir, "Output.rela")}, false)
	if err != nil {
		t.Fatal(err)
	}
	return e, func(path, action string, v object) string {
		t.Helper()
		p, err := e.Page(ctx, path, manifest.Caps{})
		if err != nil {
			t.Fatal(path, err)
		}
		if action == "" {
			for _, a := range p.Actions {
				if a.Kind == h.KindOpen {
					if _, err = e.Page(ctx, a.To, manifest.Caps{}); err != nil {
						t.Fatal(a.Label, err)
					}
				}
			}
			return path
		}
		o, err := e.Submit(ctx, &h.Submit{Path: path, Position: p.Position, Action: action, Values: v}, manifest.Caps{})
		if err != nil || o.Outcome != h.Stored {
			t.Fatalf("%s %s: %v %+v", path, action, err, o)
		}
		if _, err = e.Page(ctx, o.To, manifest.Caps{}); err != nil {
			t.Fatal(o.To, err)
		}
		return o.To
	}
}
func TestStudioLayout(t *testing.T) {
	e, send := studioFixture(t)
	send(studio("references", "task"), "", nil)
	send(studio("groups", ""), "save", object{"label": "Browse", "source": "list:tasks"})
	home := send(studio("screens", ""), "save", object{"label": "Planning", "source": "group:browse", "menu": true})
	send(home, "", nil)
	send(studio("screens"), "", nil)
	send(studio("screens", "planning", "area", "1"), "save", object{"id": "work", "label": "Todo", "source": "list:tasks", "slim": "12", "compact": "12", "medium": "6", "expanded": "5", "wide": "4"})
	send(studio("screens", "planning", "area", "1"), "up", nil)
	send(studio("screens", "planning", "canvas"), "save", object{"layout": `[{"id":"first"},{"id":"work","span":{"expanded":8}}]`})
	v, _ := e.current.result.resolve([]string{"sail", "screens", "planning", "layout", "1"})
	if obj(v)["label"] != "Todo" || obj(v)["view"] != "list:tasks" || obj(obj(v)["span"])["expanded"] != 8 {
		t.Fatal(v)
	}
	send("/design", "undo", nil)
	send("/design", "redo", nil)
}

func TestAutomationStudio(t *testing.T) {
	e, send := studioFixture(t)
	send(studio("automation"), "", nil)
	m := send(studio("automation", "flow", "task"), "save", object{"label": "Progress", "field": "status", "stages": "todo,in_progress,done"})
	send(m, "", nil)
	for _, id := range []string{"step_1", "step_2", "step_3"} {
		send(studio("automation", "walk", "progress", id), "", nil)
	}
	send(studio("automation", "transition", "progress", "step_1"), "save", object{"to": "step_2", "when": "entity.status == 'in_progress'"})
	r := send(studio("automation", "trigger", "task"), "save", object{"label": "Stamp", "field": "status", "becomes": "done", "target": "deadline", "value": "{{today}}"})
	send(r, "", nil)
	if len(e.current.Changes) != 3 {
		t.Fatal("walkthrough wrote data")
	}
}
