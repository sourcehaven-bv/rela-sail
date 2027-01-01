//go:build sqlite

package designer

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/manifest"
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

func TestLuaStudio(t *testing.T) {
	e, send := studioFixture(t)
	send(studio("scripts"), "", nil)
	code := scriptStarter("task")
	f := send(studio("scripts", "new", "task"), "save", object{"name": "capture", "code": code})
	test := send(f, "run", nil)
	send(test, "save", object{"title": "Test"})
	if len(e.trial.log) != 2 || e.trial.log[1] != "title = Test" || len(e.current.Changes) != 1 {
		t.Fatal(e.trial)
	}
	send("/design/review/0", "", nil)
	send("/design/review", "install", nil)
	reopened, err := New(Request{Path: e.source.Destination}, false)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.current.result.scripts["capture.lua"] != code {
		t.Fatal("missing script")
	}
}
func TestLuaRestrictions(t *testing.T) {
	for _, src := range []string{"while true do end", "return os.execute('echo bad')", "return require('io')", "local x = function() end", "return 'a' .. 'b'"} {
		if err := (&luaTrial{}).run(src, Draft{}); err == nil {
			t.Fatal(src)
		}
	}
	for _, s := range []*Setting{{Operation: "add", Path: []string{"scripts", "../x.lua"}, Value: "return 1"}, {Operation: "add", Path: []string{"scripts", "x.lua"}, Value: "return 1", Suggested: true}, {Operation: "add", Path: []string{"scripts", "x.lua"}, Value: "if ("}} {
		if err := writeScript(t.TempDir(), object{}, s); err == nil {
			t.Fatal(s)
		}
	}
}

func TestWizardReplay(t *testing.T) {
	_, send := studioFixture(t)
	code := `local a = rela.flow.emit({type="form", title="First",fields={{name="name",type="text"}}})
local b = rela.flow.emit({type="form", title=a.data.name,fields={{name="choice",type="select",options={{"yes","Yes"},{"no","No"}}}}})
print(b.data.choice)`
	f := send(studio("scripts", "new", ""), "save", object{"name": "wizard", "code": code})
	test := send(f, "run", nil)
	send(test, "save", object{"name": "Second"})
	send(test, "save", object{"choice": "yes"})
	send(f, "remove", nil)
}

func TestWizardTools(t *testing.T) {
	e, _ := studioFixture(t)
	changes := []Change{
		{Kind: "configure", Setting: &Setting{Suggested: true, Operation: "compose", Path: []string{"flows", "flows", "progress"}, Value: `{"label":"Progress","entity":"task","field":"status","stages":"todo,in_progress,done"}`}},
		{Kind: "configure", Setting: &Setting{Suggested: true, Operation: "compose", Path: []string{"flows", "triggers", "stamp"}, Value: `{"label":"Stamp","entity":"task","field":"status","becomes":"done","target":"deadline","value":"{{today}}"}`}},
		{Kind: "configure", Entity: "task", Setting: &Setting{Suggested: true, Operation: "add", Path: []string{"scripts", "capture.lua"}, Value: scriptStarter("task")}},
	}
	if err := e.Accept(changes); err != nil {
		t.Fatal(err)
	}
	bad := Change{Kind: "configure", Entity: "task", Setting: &Setting{Suggested: true, Operation: "add", Path: []string{"scripts", "changed.lua"}, Value: scriptStarter("task") + "print('more')"}}
	if err := e.Accept(append(changes, bad)); err == nil {
		t.Fatal("accepted changed source")
	}
}

func TestScreenSteps(t *testing.T) {
	e, send := studioFixture(t)
	home := send(studio("tabs", ""), "save", object{"label": "Intake", "first": "form:entry", "second": "list:tasks", "mode": "steps", "handoff": true, "menu": true})
	send(home, "", nil)
	send(studio("tabs", "intake", "0"), "save", object{"label": "Collect", "prompt": "Describe the task", "after": "second"})
	send(studio("tabs", "intake", "2"), "save", object{"label": "Plan", "source": "kanban:board"})
	send(studio("tabs", "intake", "2"), "up", nil)
	value, _ := e.current.result.resolve([]string{"sail", "screens", "intake", "tabs"})
	tabs := seq(value)
	if len(tabs) != 3 || obj(tabs[0])["form"] != "entry" || obj(tabs[0])["after_save"] != "second" || obj(tabs[2])["id"] != "second" {
		t.Fatal(tabs)
	}
}

func TestAppleDesignerSettingsAndScripts(t *testing.T) {
	e, send := studioFixture(t)
	ctx := context.Background()
	page := func(path string) *h.Page {
		t.Helper()
		p, err := e.Page(ctx, path, manifest.Caps{})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	const assistant = "/design/assistant/script"
	if _, err := e.Page(ctx, assistant, manifest.Caps{}); err == nil {
		t.Fatal("script assistant offered outside Apple")
	}
	e.apple = true
	for _, a := range page("/design").Actions {
		if a.To == "/design/appearance" {
			t.Fatal("standalone appearance in sidebar")
		}
	}
	found := false
	for _, a := range page(studio("scripts")).Actions {
		if a.To == assistant {
			found = true
		}
	}
	if !found {
		t.Fatal("missing script assistant")
	}
	page(assistant)
	settings := page(route("form", "schema", "entities", "task"))
	for _, block := range settings.Blocks {
		if block.Props["name"] != nil && (block.Props["help"] == nil || block.Props["help"] == "") {
			t.Errorf("missing help for %s", block.ID)
		}
	}
	if len(settings.Blocks) < 10 {
		t.Fatal("missing entity settings")
	}
	// An icon-only edit leaves the name and model intact.
	send("/design/settings", "save", object{"name": e.current.Name})
	send("/design/review", "install", nil)
}

func TestWorkflowStageOrderAndTriggerValues(t *testing.T) {
	e, send := studioFixture(t)
	send(studio("automation", "flow", "task"), "save", object{"label": "Start again", "field": "status", "stages": "in_progress,todo,done"})
	state, ok := e.current.result.resolve([]string{"flows", "flows", "start_again", "states", "step_1"})
	if !ok || obj(state)["label"] != title("in_progress") {
		t.Fatalf("first stage: %v", state)
	}
	for _, v := range []object{
		{"label": "Check", "field": "status", "becomes": "missing", "target": "title", "value": "Check"},
		{"label": "Check", "field": "title", "becomes": "Check", "target": "status", "value": "missing"},
	} {
		if _, _, err := e.current.automationEdit([]string{"automation", "trigger", "task"}, v); err == nil {
			t.Fatal("accepted stale choice")
		}
	}
}

func TestListPresentation(t *testing.T) {
	e, send := studioFixture(t)
	send(studio("presentation", ""), "save", object{"layout": "split", "creation": "form"})
	send(studio("presentation", "tasks"), "save", object{"layout": "comparison", "creation": "inline", "quick": []any{"status"}, "after_create": "open", "badges": []any{"status"}, "trailing": "deadline"})
	style, _ := e.current.result.resolve([]string{"sail", "lists", "tasks"})
	if obj(style)["layout"] != "comparison" || obj(style)["after_create"] != "open" || len(seq(obj(style)["quick"])) != 1 {
		t.Fatal(style)
	}
	send(studio("presentation", "tasks"), "save", object{"layout": "inherit"})
	style, _ = e.current.result.resolve([]string{"sail", "lists", "tasks"})
	if obj(style)["layout"] != nil || obj(style)["trailing"] != "deadline" {
		t.Fatal(style)
	}
}

func TestPresentationListOptions(t *testing.T) {
	e, send := studioFixture(t)
	path := studio("presentation", "tasks")
	send(path, "save", object{"layout": "split", "grouping": "value:status", "density": "compact", "leading": "completion", "control": "status", "on": "done", "off": "todo"})
	group, _ := e.current.result.resolve([]string{"app", "lists", "tasks", "group_by"})
	if obj(group)["property"] != "status" || obj(group)["buckets"] != nil {
		t.Fatal(group)
	}
	send(path, "save", object{"layout": "split", "grouping": "none"})
	if _, ok := e.current.result.resolve([]string{"app", "lists", "tasks", "group_by"}); ok {
		t.Fatal("did not remove groups")
	}
	send(path, "save", object{"layout": "split", "grouping": "relative:deadline"})
	group, _ = e.current.result.resolve([]string{"app", "lists", "tasks", "group_by"})
	if obj(group)["buckets"] != "relative" {
		t.Fatal(group)
	}
}

func TestListControlDesigner(t *testing.T) {
	e, send := studioFixture(t)
	path := studio("presentation", "tasks")
	send(path, "save", object{"layout": "split", "leading": "pill", "control": "status"})
	style, _ := e.current.result.resolve([]string{"sail", "lists", "tasks"})
	if obj(style)["leading"] != "pill" || obj(style)["on"] != nil {
		t.Fatal(style)
	}
	send(path, "save", object{"layout": "split", "leading": "icon", "symbol": "compass"})
	style, _ = e.current.result.resolve([]string{"sail", "lists", "tasks"})
	if obj(style)["symbol"] != "compass" || obj(style)["control"] != nil {
		t.Fatal(style)
	}
	send(studio("presentation", "task", "status"), "save", object{"tone_done": "warning", "tone_todo": "default", "color_done": "3", "symbol_done": "bell"})
	tones, _ := e.current.result.resolve([]string{"sail", "types", "task", "tones", "status"})
	if obj(tones)["done"] != "warning" || obj(tones)["todo"] != nil || obj(tones)["in_progress"] != "active" {
		t.Fatal(tones)
	}
}
