//go:build sqlite

package designer

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	h "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
)

func TestDesignerConfiguration(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "Original.rela")
	output := filepath.Join(dir, "Edited.rela")
	ctx := context.Background()
	if err := localbackend.NewDocument(ctx, "../../cmd/sail-apple/templates/tasks", original); err != nil {
		t.Fatal(err)
	}
	e, err := New(Request{Path: original, Destination: output}, true)
	if err != nil {
		t.Fatal(err)
	}
	page := func(path string) *h.Page {
		t.Helper()
		p, err := e.Page(ctx, path, manifest.Caps{})
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return p
	}
	send := func(path, action string, v object) {
		t.Helper()
		p := page(path)
		outcome, err := e.Submit(ctx, &h.Submit{Path: path, Position: p.Position, Action: action, Values: v}, manifest.Caps{})
		if err != nil || outcome.Outcome != h.Stored {
			t.Fatalf("%s %s: %v %+v", path, action, err, outcome)
		}
		if outcome.To != "" {
			page(outcome.To)
		}
	}
	for _, f := range catalog {
		p := page(route("browse", f.root, f.key))
		for _, a := range p.Actions {
			if a.Kind == h.KindOpen {
				page(a.To)
			}
		}
	}
	send("/design/view/task/lists", "save", object{"label": "Work", "columns": []any{"title", "deadline"}, "menu": true})
	send("/design/view/task/kanbans", "save", object{"label": "Flow", "column": "status", "menu": true})
	send("/design/view/task/calendars", "save", object{"label": "Due", "date": "deadline", "menu": true})
	send("/design/view/task/gantts", "save", object{"label": "Schedule", "start": "start", "end": "deadline", "hierarchy": "contains", "menu": true})
	send("/design/view/task/dashboards", "save", object{"label": "Overview", "list": "tasks", "menu": true})
	send(route("create", "app", "spaces"), "save", object{"id": "second", "label": "Second", "home": "{list: work}", "navigation": "[{label: Work, list: work}]"})
	send("/design/new", "save", object{"key": "place", "label": "Place", "space": "second", "body": true})
	send(route("form", "schema", "entities", "place"), "save", object{"label_plural": "Locations", "description": "An office"})
	send(route("value", "app", "lists", "work", "title"), "save", object{"value": "Planned work"})
	send(route("browse", "app", "lists", "work", "columns", "1"), "up", nil)
	send(route("create", "schema", "types"), "save", object{"key": "stage", "values": "[new, ready]"})
	send(route("form", "sail", "types", "task"), "save", object{"facts": "[deadline]"})
	send(route("add", "schema", "entities", "task", "properties", "deadline"), "save", object{"key": "description", "value": "Planned date"})
	send("/design/field/place", "save", object{"label": "Progress", "type": "stage"})
	send(route("create", "schema", "validations"), "save", object{"name": "needs_title", "entity_type": "place", "then": "['title!=']", "severity": "error", "enforce": "write"})
	old := page("/design/review")
	if len(old.Markup) < 4 {
		t.Fatal("expected related changes in sections")
	}
	for _, a := range old.Actions {
		if a.Kind == h.KindOpen {
			detail := page(a.To)
			for _, b := range detail.Actions {
				if b.Kind == h.KindOpen {
					page(b.To)
				}
			}
		}
	}
	send("/design/review/12", "discard", nil)
	send("/design", "undo", nil)
	if out, err := e.Submit(ctx, &h.Submit{Path: old.Path, Action: "install", Position: old.Position}, manifest.Caps{}); err != nil || out.Outcome != h.Refused {
		t.Fatal("stale confirmation allowed")
	}
	send("/design/review", "install", nil)
	result, err := Build(Request{Path: output})
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"schema.entities.place.properties.progress.type": "stage", "schema.validations.0.name": "needs_title", "app.spaces.1.navigation.1.list": "place", "app.lists.work.title": "Planned work", "app.lists.work.columns.0.property": "deadline",
		"schema.entities.task.properties.deadline.description": "Planned date", "sail.types.task.facts.0": "deadline",
		"schema.entities.place.label_plural": "Locations", "schema.types.stage.values.1": "ready", "app.spaces.0.navigation.5.list": "work",
	} {
		got, _ := result.resolve(strings.Split(key, "."))
		if got != want {
			t.Errorf("%s=%v want %v", key, got, want)
		}
	}
	oldResult, err := Build(Request{Path: original})
	if err != nil || obj(oldResult.app["lists"])["work"] != nil {
		t.Fatal("changed original")
	}
}

func TestInvalidEdit(t *testing.T) {
	e, err := New(Request{}, true)
	if err != nil {
		t.Fatal(err)
	}
	changes := []Change{{Kind: "addEntity", Entity: "task", Label: "Task"}}
	if err = e.Accept(changes); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(e.Snapshot())
	for _, c := range []*Setting{
		{Path: []string{"app", "actions", "unsafe"}, Value: "{script: example}", Operation: "add", Suggested: true},
		{Path: []string{"app", "commands", "unsafe"}, Value: "{}", Operation: "add", Suggested: true},
		{Path: []string{"schema", "entities", "task", "label"}, Operation: "set", Value: "x: 1\nx: 2"},
		{Path: []string{"app", "spaces", "-1"}, Operation: "remove"},
		{Path: []string{"app", "forms", "task"}, Operation: "add", Value: "{}"},
		{Path: []string{"schema", "entities", "task", "label"}, Operation: "set", Value: "x\n---\ny"},
		{Path: []string{"unused", "path"}, Operation: "set", Value: "true"},
	} {
		if err = e.Accept(append(changes, Change{Kind: "configure", Setting: c})); err == nil {
			t.Errorf("accepted %+v", c)
		}
		after, _ := json.Marshal(e.Snapshot())
		if string(after) != string(before) {
			t.Fatal("failed edit changed draft")
		}
	}
}
