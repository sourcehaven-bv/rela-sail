package halyardui_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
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

	empty, _ := pageAs(t, base, "alice", "/screen/project/PRJ-1/board?q=nomatch")
	if rows(empty) != "" || mark(empty, "lane:blocked") == nil {
		t.Fatal("expected empty board with lanes")
	}
	for _, block := range empty.Blocks {
		if block.ID == "empty" {
			t.Fatal("placeholder outside lanes breaks the board lens")
		}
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
		// A hidden project answers as one that does not exist.
		hidden := as(t, "nobody", http.MethodGet, base+"/api/halyard/page?path=/screen/project/PRJ-1/"+tab, "")
		missing := as(t, "nobody", http.MethodGet, base+"/api/halyard/page?path=/screen/project/PRJ-9/"+tab, "")
		h, _ := io.ReadAll(hidden.Body)
		m, _ := io.ReadAll(missing.Body)
		if hidden.StatusCode != http.StatusNotFound || missing.StatusCode != http.StatusNotFound ||
			strings.ReplaceAll(string(h), "PRJ-1", "PRJ-9") != string(m) {
			t.Errorf("%s: a hidden project gives %d %s, a missing one %d %s", tab, hidden.StatusCode, h, missing.StatusCode, m)
		}
	}
}

// A tab refuses a save by a user without the right, as the board itself does:
// the page has no such action for that user.
func TestACL_TabRefusesAWrite(t *testing.T) {
	files := factsFiles("")
	files["app.yaml"] = tabViewsApp
	files["acl.yaml"] = strings.Replace(factsACL, "assignments:", "  reader: {read: [\"*\"]}\nassignments:\n  dave: reader", 1)
	dir := t.TempDir()
	base, _ := aclServerIn(t, dir, files)
	move := func(user, path string) halyard.Outcome {
		t.Helper()
		p, raw := pageAs(t, base, user, path)
		tok := ""
		for _, b := range p.Blocks {
			if b.ID == "TSK-1" {
				tok = b.V["status"]
			}
		}
		if tok == "" {
			t.Fatalf("%s as %s lacks the card or its version: %s", path, user, raw)
		}
		body, err := json.Marshal(halyard.Submit{Path: p.Path, Position: p.Position, Action: "move", Subject: "TSK-1",
			Target: "lane:open", Preconditions: map[string]string{"status": tok}})
		if err != nil {
			t.Fatal(err)
		}
		res := as(t, user, http.MethodPost, base+"/api/halyard/submit", string(body))
		var out halyard.Outcome
		b, _ := io.ReadAll(res.Body)
		if err := json.Unmarshal(b, &out); err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("move on %s as %s = %d %s", path, user, res.StatusCode, b)
		}
		return out
	}
	status := func() string {
		b, err := os.ReadFile(filepath.Join(dir, "entities/tasks/TSK-1.md"))
		if err != nil {
			t.Fatal(err)
		}
		_, after, _ := strings.Cut(string(b), "status: ")
		line, _, _ := strings.Cut(after, "\n")
		return line
	}
	const tab, board = "/screen/project/PRJ-1/board", "/kanban/tasks"
	onBoard, onTab := move("dave", board), move("dave", tab)
	if onTab.Outcome != halyard.Refused || !reflect.DeepEqual(onTab, onBoard) || status() != "blocked" {
		t.Errorf("a reader's move on the tab = %+v, on the board %+v, status %s; want the same refusal", onTab, onBoard, status())
	}
	if out := move("alice", tab); out.Outcome != halyard.Stored || status() != "open" {
		t.Errorf("move on the tab as an editor = %+v, status %s", out, status())
	}
}

func TestScreenForms(t *testing.T) {
	files := factsFiles("")
	files["app.yaml"] = tabViewsApp + `
      work:
        title: Work
        tabs:
          - {id: create, form: task, after_save: list}
          - {id: list, list: tasks}
      ticket:
        for: task
        tabs:
          - {id: change, form: task}
`
	base, _ := aclServer(t, files)
	for path, want := range map[string]string{"/screen/work/create?set_title=New": "New", "/screen/ticket/TSK-1/change": "One"} {
		p, raw := pageAs(t, base, "alice", path)
		found := false
		for _, b := range p.Blocks {
			if b.Props["name"] == "p:title" && b.Props["value"] == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%s missing title %q: %.1200s", path, want, raw)
		}
	}
}

func TestACL_ProjectPriority(t *testing.T) {
	files := factsFiles("")
	files["app.yaml"] = strings.Replace(tabViewsApp, "    group_by: {property: status}\n", "", 1)
	files["schema.yaml"] = strings.Replace(factsSchema, "part_of: {", "part_of: {orderable: incoming, ", 1)
	files["acl.yaml"] = `roles:
  editor: {read: ["*"], create: ["*"], update: ["*"]}
  reader: {read: ["*"]}
assignments: {alice: editor, bob: reader}
`
	files["entities/tasks/TSK-2.md"] = fmt.Sprintf(factsEntities, "TSK-2", "task", "Two", "")
	files["entities/projects/PRJ-2.md"] = fmt.Sprintf(factsEntities, "PRJ-2", "project", "Small", "")
	for _, task := range []string{"TSK-1", "TSK-2"} {
		for _, project := range []string{"PRJ-1", "PRJ-2"} {
			files["relations/"+task+"--part_of--"+project+".md"] = fmt.Sprintf("---\nfrom: %s\nrelation: part_of\nto: %s\n---\n", task, project)
		}
	}
	base, _ := aclServer(t, files)
	const path = "/screen/project/PRJ-1/"
	read := func(user, project, tab string) []string {
		t.Helper()
		p, raw := pageAs(t, base, user, "/screen/project/"+project+"/"+tab)
		var ids []string
		for _, b := range p.Blocks {
			if strings.HasPrefix(b.ID, "TSK-") {
				ids = append(ids, b.ID)
			}
		}
		if len(ids) != 2 {
			t.Fatal(raw)
		}
		return ids
	}
	other := read("bob", "PRJ-2", "board")
	ids := read("alice", "PRJ-1", "rows")
	move := halyard.Submit{Path: path + "rows", Action: "move", Subject: ids[1], Target: "rows", Values: map[string]any{"before": ids[0]}}
	if out := submitAs(t, base, "alice", move); out.Outcome != halyard.Stored {
		t.Fatalf("%+v", out)
	}
	for _, tab := range []string{"rows", "board"} {
		if got := read("bob", "PRJ-1", tab); got[0] != ids[1] {
			t.Fatalf("%s: %v after reversing %v", tab, got, ids)
		}
	}
	move.Subject = ids[0]
	move.Values["before"] = ids[1]
	if out := submitAs(t, base, "bob", move); out.Outcome == halyard.Stored {
		t.Fatal("reader changed priority")
	}
	if got := read("bob", "PRJ-2", "board"); !reflect.DeepEqual(got, other) {
		t.Fatalf("other project changed from %v to %v", other, got)
	}
	if got := read("alice", "PRJ-1", "rows"); got[0] != ids[1] {
		t.Fatal("reader changed the persisted order")
	}
}
