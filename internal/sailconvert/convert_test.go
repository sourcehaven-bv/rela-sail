package sailconvert

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const app = `# keep me
lists:
  open:
    entity_type: task
    title: Open
    condition: "entity.due ~= nil"
    filters: [{property: status, operator: "!=", value: done}]
    group_by: {property: status}
    sort: [{property: due}]
    columns: [{property: title, sortable: true}, {property: due, sortable: true}, {property: size, sortable: true}, {property: status, sortable: true},
      {property: modified, sortable: true}, {property: note}, {relation: part_of, sortable: true}]
    filter_controls:
      - {property: owner_name}
      - {relation: assigned_to, direction: incoming}
kanbans:
  open:
    entity_type: task
    column_property: status
    card: {title: name, fields: [{property: due}, {property: status}, {relation: part_of, property: code}]}
  by_project:
    entity_type: task
    columns_from: {relation: part_of}
pages:
  project:
    entity_type: project
    badge: health
    tabs:
      - {id: summary, dashboard: project, scope: root}
      - {id: board, kanban: open, scope: {relation: contains, direction: outgoing}}
      - {id: rows, list: open, scope: {relation: contains, direction: outgoing}}
      - {id: plan, gantt: roadmap, scope: root}
      - {id: about, detail: true, scope: root}
  team:
    entity_type: team
    tabs:
      - {id: overview, dashboard: team}
ui:
  deck: {quick_entry: {form: f}}
`

func TestConvert(t *testing.T) {
	var src Source
	if err := yaml.Unmarshal([]byte(app), &src); err != nil {
		t.Fatal(err)
	}
	r, err := Convert(src)
	if err != nil {
		t.Fatal(err)
	}
	l := r.Queries["open"]
	if l.Where != "entity.due ~= nil" || len(l.Filters) != 1 || l.Params["owner_name"].Property != "owner_name" ||
		strings.Join(l.Facets, ",") != "owner_name,size,status" || len(l.Anchors) != 2 || !l.Anchors[0].Direction.IsIncoming() {
		t.Errorf("list query = %+v", l)
	}
	b := r.Queries["board_open"]
	if b.EntityType != "task" || strings.Join(b.Facets, ",") != "due,name,status" || len(b.Anchors) != 1 || b.Anchors[0].Relation != "contains" || !b.Anchors[0].Direction.IsIncoming() {
		t.Errorf("board query = %+v (the page's outgoing scope is the row's incoming anchor)", b)
	}
	if r.Screens["open"].Replaces != "list:open" || r.Screens["board_open"].Replaces != "kanban:open" {
		t.Errorf("screens = %+v", r.Screens)
	}
	if it := r.Screens["item_project"]; it.For != "project" || it.Open != "summary" || it.Badge != "health" || len(it.Tabs) != 4 ||
		it.Tabs[0].Dashboard != "project" || it.Tabs[1].Show.Via != "contains" || it.Tabs[3].Gantt != "roadmap" ||
		it.Tabs[1].Kanban != "open" || it.Tabs[1].Show.Query != "board_open" || it.Tabs[2].List != "open" || it.Tabs[2].Show.Query != "open" {
		t.Errorf("item screen = %+v", it)
	}
	if _, ok := r.Screens["item_team"]; ok || len(r.Notes) != 4 {
		t.Errorf("notes = %v; the team page and the relation-column board stay as they are, the badge changes, and modified is no facet", r.Notes)
	}

	out, err := r.Apply([]byte(app))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), app[:len(app)-1]) && !strings.Contains(string(out), "# keep me") {
		t.Error("the original text changed")
	}
	if !strings.Contains(string(out), "ui:\n  sail:\n    screens:") || !strings.Contains(string(out), `operator: "!="`) {
		t.Errorf("output:\n%s", out)
	}
	var back map[string]any
	if err := yaml.Unmarshal(out, &back); err != nil {
		t.Fatalf("output is not YAML: %v", err)
	}
	if ui := back["ui"].(map[string]any); ui["deck"] == nil || ui["sail"] == nil {
		t.Errorf("ui = %v", ui)
	}
	if _, err := Convert(Source{Queries: map[string]any{"x": 1}}); err == nil {
		t.Error("a second conversion was not refused")
	}
}

// Views a query or an item screen cannot express stay as they are, and what
// is converted names only params and anchors the queries declare.
func TestConvertLimits(t *testing.T) {
	var src Source
	if err := yaml.Unmarshal([]byte(`
lists:
  my-tasks: {entity_type: task}
  my_tasks: {entity_type: task}
  mixed: {entity_types: [task, bug]}
  related: {entity_type: task, filter_controls: [{relation: blocks}], filters: [{property: status, operator: "=", value: ""}]}
  twice: {entity_type: task, filters: [{property: a, operator: "=", value: x}, {property: a, operator: "==", value: y}]}
dashboards:
  home: {cards: [{display: matrix, list: my-tasks, rows: status, columns: priority}, {display: table, list: my-tasks, columns: [owner]}]}
pages:
  project:
    entity_type: project
    tabs:
      - {id: own, list: my-tasks, scope: {relation: part_of}}
      - {id: led, list: my-tasks, scope: {relation: leads, direction: outgoing}}
  task:
    entity_type: task
    tabs:
      - {id: blockers, list: related, scope: {relation: blocks, direction: outgoing}}
  team_a: {entity_type: team, tabs: [{id: own, list: my-tasks, scope: {relation: team}}]}
  team_b: {entity_type: team, tabs: [{id: own, list: my-tasks, scope: {relation: team}}]}
`), &src); err != nil {
		t.Fatal(err)
	}
	r, err := Convert(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Queries) != 2 || r.Screens["my_tasks"].Replaces != "list:my-tasks" {
		t.Errorf("queries = %v, screens = %v", r.Queries, r.Screens)
	}
	q := r.Queries["my_tasks"]
	if len(q.Params) != 2 || q.Params["status"].Property != "status" || q.Params["priority"].Property != "priority" {
		t.Errorf("params = %v, want the matrix card's properties", q.Params)
	}
	if len(q.Anchors) != 2 || q.Anchors[0].Direction != "" || !q.Anchors[1].Direction.IsIncoming() {
		t.Errorf("anchors = %v, want part_of inferred and leads incoming", q.Anchors)
	}
	for _, id := range []string{"item_task", "item_team_a", "item_team_b"} {
		if _, ok := r.Screens[id]; ok {
			t.Errorf("%s was converted", id)
		}
	}
	if len(r.Queries["related"].Filters) != 0 {
		t.Errorf("an empty filter was kept: %v", r.Queries["related"].Filters)
	}
	if len(r.Notes) != 6 {
		t.Errorf("notes = %q, want 6", r.Notes)
	}
}
