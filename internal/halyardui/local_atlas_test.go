package halyardui_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

// These tests cover the Atlas additions through rela's server and ACL:
// page_tab screens, relation tags, the agenda context column and the
// inline comment form. bob may read tasks and projects but not secrets,
// and may read comments but not add them.

const atlasSchema = `version: "1.0"
entities:
  task:
    label: Task
    id_prefix: TSK-
    properties:
      title: {type: string, required: true}
      due: {type: date}
  project:
    label: Project
    id_prefix: PRJ-
    properties:
      title: {type: string, required: true}
  secret:
    label: Secret
    id_prefix: SEC-
    properties:
      title: {type: string, required: true}
relations:
  part_of: {label: part of, from: [task], to: [project]}
  about: {label: about, from: [task], to: [secret]}
comments:
  enabled: true
  on: [task]
`

const atlasACL = `roles:
  editor:
    read: ["*"]
    create: ["*"]
    update: ["*"]
    delete: ["*"]
    permissions: [comment:read, comment:add, comment:update-own, comment:delete-own]
  reader:
    read: [task, project]
    permissions: [comment:read]
assignments:
  alice: editor
  bob: reader
`

const atlasApp = `app: {name: Test App}
lists:
  tasks: {entity_type: task, title: Tasks, columns: [{property: title}, {property: due}, {relation: about}]}
  projects: {entity_type: project, title: Projects, columns: [{property: title}]}
dashboards:
  mine:
    title: Mine
    validation: false
    cards:
      - {title: Tasks, list: tasks, display: table, columns: [{property: due}]}
pages:
  project:
    label: Project
    entity_type: project
    tabs:
      - {id: tasks, label: Tasks, list: tasks, scope: {relation: part_of, direction: incoming}}
      - {id: about, label: About, detail: true, scope: root}
  task:
    label: Task
    entity_type: task
    tabs:
      - {id: in, label: In, list: projects, scope: {relation: part_of, direction: outgoing}}
ui:
  sail:
    version: 1
    agendas:
      mine: {date: due, context: about, tag: secret}
    screens:
      project:
        for: project
        tabs:
          - {id: tasks, page_tab: project/tasks, relation_tags: {about: secret}}
          - {id: unscoped, page_tab: project/about}
          - {id: unknown, page_tab: project/nosuch}
          - {id: nopage, page_tab: nosuch/tasks}
          - {id: wrongtype, page_tab: task/in}
`

func atlasFiles() map[string]string {
	return map[string]string{
		"schema.yaml":                        atlasSchema,
		"acl.yaml":                           atlasACL,
		"app.yaml":                           atlasApp,
		"entities/tasks/TSK-1.md":            "---\nid: TSK-1\ntype: task\ntitle: Write plan\ndue: \"2026-12-03\"\n---\n",
		"entities/projects/PRJ-1.md":         "---\nid: PRJ-1\ntype: project\ntitle: Apollo\n---\n",
		"entities/secrets/SEC-1.md":          "---\nid: SEC-1\ntype: secret\ntitle: Classified\n---\n",
		"relations/TSK-1--part_of--PRJ-1.md": "---\nfrom: TSK-1\nrelation: part_of\nto: PRJ-1\n---\n",
		"relations/TSK-1--about--SEC-1.md":   "---\nfrom: TSK-1\nrelation: about\nto: SEC-1\n---\n",
	}
}

// A page_tab tab shows the rows of the rela page tab under the item. A
// wrong entity type, an unknown page or tab, a tab that is not a scoped
// list or board, and a missing anchor all answer 404.
func TestACL_PageTab(t *testing.T) {
	base, _ := aclServer(t, atlasFiles())
	p, raw := pageAs(t, base, "alice", "/screen/project/PRJ-1/tasks")
	if !strings.Contains(raw, "TSK-1") || !strings.Contains(raw, "Write plan") {
		t.Fatalf("page_tab = %s, want TSK-1", raw)
	}
	if p.Title != "Apollo" {
		t.Errorf("page_tab title = %q, want Apollo", p.Title)
	}
	for _, path := range []string{
		"/screen/project/PRJ-1/wrongtype",
		"/screen/project/PRJ-1/unknown",
		"/screen/project/PRJ-1/nopage",
		"/screen/project/PRJ-1/unscoped",
		"/screen/project",
		"/screen/project/",
		"/screen/project/PRJ-404/tasks",
	} {
		if code, body := pageRaw(t, base, "alice", path); code != http.StatusNotFound {
			t.Errorf("%s = %d %s, want 404", path, code, body)
		}
	}
}

// A relation tag and the agenda context column show the title of a related
// entity only to a reader who may read it.
func TestACL_RelatedTitlesFollowReadAccess(t *testing.T) {
	base, _ := aclServer(t, atlasFiles())
	for _, path := range []string{"/screen/project/PRJ-1/tasks", "/dashboard/mine"} {
		if _, raw := pageAs(t, base, "alice", path); !strings.Contains(raw, "Classified") || !strings.Contains(raw, "Write plan") ||
			(path == "/dashboard/mine" && !strings.Contains(raw, `"field":"_context"`)) {
			t.Errorf("%s as alice = %s, want the secret's title", path, raw)
		}
		_, raw := pageAs(t, base, "bob", path)
		if !strings.Contains(raw, "Write plan") {
			t.Errorf("%s as bob = %s, want the task", path, raw)
		}
		if strings.Contains(raw, "Classified") || strings.Contains(raw, "SEC-1") {
			t.Errorf("%s as bob shows a secret bob may not read: %s", path, raw)
		}
	}
}

// The inline comment form posts through rela. An anchor outside the
// allow-list is refused before rela is called, and rela refuses a reader
// without comment:add. Neither refusal stores a comment.
func TestACL_QuickComment(t *testing.T) {
	dir := t.TempDir()
	base, _ := aclServerIn(t, dir, atlasFiles())
	const path = "/entity/task/TSK-1"
	p, raw := pageAs(t, base, "alice", path)
	quick := func(p *halyard.Page) *halyard.Action {
		for i := range p.Actions {
			if p.Actions[i].ID == "c:quick" {
				return &p.Actions[i]
			}
		}
		return nil
	}
	if quick(p) == nil {
		t.Fatalf("no c:quick action for alice: %s", raw)
	}
	post := func(user, anchor, body string) *halyard.Outcome {
		return submitAs(t, base, user, halyard.Submit{Path: path, Action: "c:quick", Subject: "form:comment",
			Values: map[string]any{"anchor": anchor, "body": body}})
	}
	comments := func() string {
		res := as(t, "alice", http.MethodGet, base+"/api/v1/_comments/task/TSK-1", "")
		b, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, anchor := range []string{"property:nosuch", "section:nosuch", "text:1-2", "", "property"} {
		if out := post("alice", anchor, "Bad anchor"); out.Outcome != halyard.Refused || len(out.Refused) == 0 || out.Refused[0].Path != "/values/anchor" {
			t.Errorf("anchor %q = %+v, want refused", anchor, out)
		}
	}
	if out := post("bob", "property:title", "Not allowed"); out.Outcome != halyard.Refused || len(out.Refused) == 0 || out.Refused[0].Code != halyard.CodeForbidden {
		t.Errorf("post by a reader without comment:add = %+v, want refused", out)
	}
	if got := comments(); strings.Contains(got, "Bad anchor") || strings.Contains(got, "Not allowed") {
		t.Fatalf("a refused comment was stored: %s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".rela", "comments", "TSK-1.yaml")); err == nil {
		t.Fatal("a refused comment wrote the comment store")
	}
	if out := post("alice", "property:title", "Looks good"); out.Outcome != halyard.Stored {
		t.Fatalf("post by an editor = %+v, want stored", out)
	}
	if got := comments(); !strings.Contains(got, "Looks good") {
		t.Errorf("comments = %s, want the stored comment", got)
	}
}
