package halyardui_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

const tabViewsApp = `app: {name: Test App}
queries:
  tasks:
    entity_type: task
    filters: [{property: status, operator: "!=", value: open}]
    params: {status: {property: status}}
    facets: [status, due]
    anchors: [{relation: part_of}]
forms:
  task: {entity_type: task, title: Task, fields: [{property: title}, {property: status}]}
lists:
  tasks:
    entity_type: task
    title: Tasks
    columns: [{property: title}, {property: due, label: Deadline, sortable: true}, {property: status, sortable: true}]
    group_by: {property: status}
    filter_controls: [{property: status}]
    create_form: task
kanbans:
  tasks:
    entity_type: task
    title: Tasks
    column_property: status
    columns: [{value: blocked, label: Stuck, collapsed: true}, {value: open, label: Busy}]
    card: {title: title, fields: [{property: due, label: Deadline}]}
    create_form: task
ui:
  sail:
    version: 1
    screens:
      project:
        for: project
        tabs:
          - {id: board, kanban: tasks, show: {query: tasks, via: part_of}}
          - {id: rows, list: tasks, show: {query: tasks, via: part_of}}
`

// A tab that names a list or board shows it as configured, with the rows of
// its query under the item and nothing the reader may not see.
func TestACL_TabTakesTheConfiguredView(t *testing.T) {
	files := factsFiles("")
	files["app.yaml"] = tabViewsApp
	files["acl.yaml"] = strings.Replace(factsACL, "assignments:", "  projects: {read: [project]}\nassignments:\n  carol: projects", 1)
	// TSK-2 hangs under no project; the query leaves TSK-3 out.
	files["entities/tasks/TSK-2.md"] = fmt.Sprintf(factsEntities, "TSK-2", "task", "Two", "")
	files["entities/tasks/TSK-3.md"] = strings.Replace(fmt.Sprintf(factsEntities, "TSK-3", "task", "Three", ""), "blocked", "open", 1)
	files["relations/TSK-3--part_of--PRJ-1.md"] = "---\nfrom: TSK-3\nrelation: part_of\nto: PRJ-1\n---\n"
	base, _ := aclServer(t, files)

	rows := func(p *halyard.Page) string {
		var out []string
		for _, b := range p.Blocks {
			if strings.HasPrefix(b.ID, "TSK-") {
				out = append(out, b.ID)
			}
		}
		return strings.Join(out, ",")
	}
	mark := func(p *halyard.Page, id string) *halyard.Markup {
		for i := range p.Markup {
			if p.Markup[i].ID == id {
				return &p.Markup[i]
			}
		}
		return nil
	}

	p, raw := pageAs(t, base, "alice", "/screen/project/PRJ-1/board")
	lane := mark(p, "lane:blocked")
	if rows(p) != "TSK-1" || lane == nil || lane.Label != "Stuck" {
		t.Fatalf("board = %s", raw)
	}
	fold := ""
	for _, a := range p.Actions {
		if a.ID == "fold:lane:blocked" {
			fold = a.Label
		}
	}
	if fold != "Expand" {
		t.Errorf("fold action = %q; the lane starts folded", fold)
	}
	for _, want := range []string{`"label":"Deadline"`, "/form/task?set_status=blocked"} {
		if !strings.Contains(raw, want) {
			t.Errorf("the board lacks %s: %s", want, raw)
		}
	}

	p, raw = pageAs(t, base, "alice", "/screen/project/PRJ-1/rows")
	if rows(p) != "TSK-1" || mark(p, "value:blocked") == nil || mark(p, "value:open") != nil {
		t.Errorf("list = %s; want the section of TSK-1 and none of the status the query leaves out", raw)
	}
	for _, want := range []string{`"label":"Deadline"`, "filter_status", "/form/task"} {
		if !strings.Contains(raw, want) {
			t.Errorf("the list lacks %s: %s", want, raw)
		}
	}
	if p, _ := pageAs(t, base, "alice", "/screen/project/PRJ-1/rows?sort=-due&filter_status=blocked"); rows(p) != "TSK-1" {
		t.Errorf("sorted and filtered rows = %s", rows(p))
	}

	for _, tab := range []string{"board", "rows"} {
		if p, raw := pageAs(t, base, "carol", "/screen/project/PRJ-1/"+tab); rows(p) != "" || strings.Contains(raw, "TSK-") {
			t.Errorf("%s shows tasks to a reader without them: %s", tab, raw)
		}
		if res := as(t, "nobody", http.MethodGet, base+"/api/halyard/page?path=/screen/project/PRJ-1/"+tab, ""); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s as a reader without the project = %d", tab, res.StatusCode)
		}
	}
}
