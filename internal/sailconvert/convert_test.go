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
    filter_controls:
      - {property: owner_name}
      - {relation: assigned_to, direction: incoming}
kanbans:
  open:
    entity_type: task
    column_property: status
  by_project:
    entity_type: task
    columns_from: {relation: part_of}
pages:
  project:
    entity_type: project
    tabs:
      - {id: summary, dashboard: project, scope: root}
      - {id: board, kanban: open, scope: {relation: contains, direction: outgoing}}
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
		strings.Join(l.Facets, ",") != "owner_name,status" || len(l.Anchors) != 1 || !l.Anchors[0].Direction.IsIncoming() {
		t.Errorf("list query = %+v", l)
	}
	b := r.Queries["board_open"]
	if b.EntityType != "task" || len(b.Anchors) != 1 || b.Anchors[0].Relation != "contains" || !b.Anchors[0].Direction.IsIncoming() {
		t.Errorf("board query = %+v (the page's outgoing scope is the row's incoming anchor)", b)
	}
	if r.Screens["open"].Replaces != "list:open" || r.Screens["board_open"].Replaces != "kanban:open" {
		t.Errorf("screens = %+v", r.Screens)
	}
	if it := r.Screens["item_project"]; it.For != "project" || it.Open != "summary" || len(it.Tabs) != 3 ||
		it.Tabs[0].Dashboard != "project" || it.Tabs[1].Show.Via != "contains" || it.Tabs[2].Gantt != "roadmap" {
		t.Errorf("item screen = %+v", it)
	}
	if _, ok := r.Screens["item_team"]; ok || len(r.Notes) != 2 {
		t.Errorf("notes = %v; the team page and the relation-column board stay as they are", r.Notes)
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
