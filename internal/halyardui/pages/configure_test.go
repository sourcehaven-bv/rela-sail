package pages

import (
	"encoding/json"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"net/url"
	"strings"
	"testing"
)

func TestGuidedConfiguration(t *testing.T) {
	for op, key := range map[string]string{"New list": "columns", "New form": "fields"} {
		raw := guidedValue(op, "ticket", &halyard.Submit{Values: map[string]any{"title": "Double: \"quote\"", "properties": []any{"title", "status"}}})
		node, ok := configValue(raw)
		if !ok || configGet(node, "entity_type") != "ticket" || configGet(node, "title") != "Double: \"quote\"" {
			t.Fatalf("invalid %s: %s", op, raw)
		}
		items := configChildren(configGet(node, key))
		if len(items) != 2 || configGet(items[1].value(), "property") != "status" {
			t.Fatalf("lost fields in %s", raw)
		}
	}
	if op := configShortcut([]string{"forms", "task", "steps", "[]", "fields"}); op != "Add field" {
		t.Fatalf("wizard shortcut = %q", op)
	}
}

func TestConfigureSequenceRetainsIdentity(t *testing.T) {
	first := map[string]any{"$i": 0}
	second := map[string]any{"$i": 1}
	parent := []any{[]any{first, second}}
	ref := configChild{pair: parent}
	if !(configEdit{Op: "Move", Index: 0, Before: 2}).apply(ref) {
		t.Fatal("move refused")
	}
	raw := guidedValue("Add column", "ticket", &halyard.Submit{Values: map[string]any{"property": "due", "sortable": true}})
	if !(configEdit{Op: "Add", Before: 1, Raw: raw}).apply(ref) {
		t.Fatal("add refused")
	}
	seq := ref.value().([]any)
	if len(seq) != 3 || seq[0].(map[string]any)["$i"] != 1 || seq[2].(map[string]any)["$i"] != 0 || configGet(seq[1], "sortable") != true {
		t.Fatalf("sequence = %+v", seq)
	}
	if !(configEdit{Op: "Remove", Index: 1}).apply(ref) || len(ref.value().([]any)) != 2 {
		t.Fatal("remove failed")
	}
}

func TestConfigureSingleValue(t *testing.T) {
	for _, raw := range []string{"a: 1\na: 2", "---\n1\n---\n2", "x: &ref true\ny: *ref", "!!str 4", ".nan", ""} {
		if _, ok := configValue(raw); ok {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestConfigureSearchKeepsOriginalPositions(t *testing.T) {
	tree, ok := configValue("app: {name: Example}\nlists: {first: {}, second: {title: Studio, columns: [{property: status}]}}")
	if !ok {
		t.Fatal("fixture")
	}
	raw, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	files := []configFile{{name: "data_entry", label: "Screens", tree: raw}}
	for query, path := range map[string]string{"studio": "1,1", "studio status": "1,1,1,0"} {
		in := Input{Target: Target{Query: url.Values{"q": {query}}}}
		b, err := configureIndex(in, files)
		if err != nil || len(b.Page.Blocks) != 1 {
			t.Fatalf("%s: %+v %v", query, b.Page, err)
		}
		to := b.Page.Actions[len(b.Page.Actions)-1].To
		u, err := url.Parse(to)
		if err != nil || strings.Join(u.Query()["item"], ",") != path {
			t.Errorf("%s: got %q", query, to)
		}
	}
}

func TestAuthoringShortcuts(t *testing.T) {
	for path, field := range map[string]string{
		"schema.entities": "properties", "schema.entities.task.properties": "type", "schema.types": "values", "schema.relations": "from", "schema.validations": "then",
		"flows.triggers": "outputs", "data_entry.dashboards": "cards", "data_entry.dashboard.cards": "query", "data_entry.spaces.[].navigation.[].items": "list",
	} {
		parts := strings.Split(path, ".")
		op := authorShortcut(parts[0], parts[1:])
		raw := guidedValue(op, "", &halyard.Submit{Values: map[string]any{"set": "owner", "value": "ann", "property": "status", "becomes": "ready", "entity": "task", "title": "Today", "type": "string", "query": "type:task", "then": "title!=", "values": "a\nb", "from": []any{"task"}, "destination": "list:tasks"}})
		value, ok := configValue(raw)
		if !ok || configGet(value, field) == nil {
			t.Errorf("%s %q: %s", path, op, raw)
		}
	}
}

func TestLayoutPreservesBindingsAndIdentity(t *testing.T) {
	original, _ := configValue(`[{id: tasks, view: "list:tasks", select: detail, span: {slim: 12}}, {id: detail, entity: task}]`)
	original.([]any)[0].(map[string]any)["$i"] = 0
	ref := configChild{pair: []any{original}}
	sources := map[string]string{"tasks": "", "detail": "", "more": "group:related"}
	edit, ok := layoutChange(`[{"id":"detail","presentation":{"slim":"drill"}},{"id":"tasks","span":{"expanded":8}},{"id":"more"}]`, sources)
	if !ok || !edit.apply(ref) {
		t.Fatal(edit)
	}
	seq := ref.value().([]any)
	if configGet(seq[0], "entity") != "task" || configGet(seq[1], "select") != "detail" || seq[1].(map[string]any)["$i"] != 0 || configGet(seq[2], "use") != "related" {
		t.Fatal(seq)
	}
	for _, raw := range []string{`[]`, `[{"id":"tasks"},{"id":"tasks"}]`, `[{"id":"secret"}]`} {
		if _, ok := layoutChange(raw, sources); ok {
			t.Fatal(raw)
		}
	}
}

func TestCoordinatedMigration(t *testing.T) {
	tree := func(raw string) any {
		v, ok := configValue(raw)
		if !ok {
			t.Fatal(raw)
		}
		return v
	}
	wire := func(raw string) json.RawMessage { b, _ := json.Marshal(tree(raw)); return b }
	schema := tree("entities: {task: {properties: {priority: {type: rank}}, display_property: priority}}")
	snap := configSnapshot{Version: "v1", DataEntry: wire("forms: {new: {entity_type: task, fields: [{property: priority}]}, other: {entity_type: user, fields: [{property: priority}]}}"), Flows: wire("triggers: {change: {on: {entity: [task], property: priority}, outputs: [{set: {properties: {priority: '{{new.priority}}'}}}]}}")}
	m := schemaChange{Owner: "task", From: "priority", To: "rank"}
	body, _, ok := m.draft(snap, schema)
	if !ok || body["renames"] == nil || body["base_version"] != "v1" || !strings.Contains(json0(body["flows"]), "{{new.rank}}") || strings.Count(json0(body["data_entry"]), `"priority"`) != 1 {
		t.Fatal(json0(body))
	}
	choices := tree("types: {rank: {values: [low, high], default: low}}\nentities: {task: {properties: {priority: {type: rank}}}, user: {properties: {rank: {type: rank}}}}")
	m = schemaChange{Owner: "rank", From: "low", To: "high", Option: true}
	body, _, ok = m.draft(snap, choices)
	if !ok || strings.Contains(json0(body["schema"]), "low") || strings.Count(json0(body["value_mappings"]), "entity_type") != 2 {
		t.Fatal(json0(body))
	}
}

func TestRenameFollowsTraversalAndValidationOwner(t *testing.T) {
	schema, _ := configValue(`entities: {ticket: {properties: {effort: {type: string}}}}
relations: {implements: {from: [ticket], to: [feature]}}
validations:
  - {entity_type: ticket, then: ["effort!=", "effort_other!="]}
  - {entity_type: feature, then: ["effort!="]}`)
	app, _ := configValue(`views:
  feature:
    entry: {type: feature}
    traverse: [{follow_incoming: implements, collect_as: tickets}]
    sections:
      - {source: entry, fields: [{property: effort}]}
      - {source: tickets, columns: [{property: effort}]}`)
	raw, _ := json.Marshal(app)
	change := schemaChange{Owner: "ticket", From: "effort", To: "estimate"}
	body, _, ok := change.draft(configSnapshot{DataEntry: raw}, schema)
	if !ok || strings.Count(json0(body["data_entry"]), `"estimate"`) != 1 || strings.Count(json0(schema), "estimate!=") != 1 || !strings.Contains(json0(schema), "effort_other!=") {
		t.Fatal(json0(body))
	}
}
