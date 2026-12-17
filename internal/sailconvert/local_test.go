package sailconvert_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"gopkg.in/yaml.v3"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
	"github.com/Sourcehaven-BV/rela-sail/internal/sailconvert"
)

// These tests open a converted project with rela itself, which validates
// app.yaml, and compare the rows of its pages before and after.

const localSchema = `version: "1.0"
includes: [more.yaml]
types:
  status: {values: [open, busy, done]}
entities:
  task:
    label: Task
    id_prefix: TSK-
    aliases: [todo]
    properties:
      title: {type: string, required: true}
      status: {type: status}
      dueDate: {type: date}
      page: {type: integer}
    query_scopes: {default: "entity.status ~= 'done'", late: "entity.page ~= nil"}
relations:
  contains: {label: contains, from: [project], to: [task]}
  blocks: {label: blocks, from: [task], to: [task]}
  parent: {label: parent, from: [task], to: [project], max_outgoing: 1}
`

const localInclude = `entities:
  project:
    label: Project
    id_prefix: PRJ-
    properties:
      title: {type: string, required: true}
      health: {type: string}
`

// localApp has a view or page for each case a query or an item screen
// cannot express, next to ones that convert.
const localApp = `app: {name: Convert}
lists:
  alias: {entity_type: todo, title: Alias, columns: [{property: title}]}
  blocked: {entity_type: task, title: Blocked, sort: [{property: dueDate, direction: desc}], columns: [{property: title}]}
  ids: {entity_type: task, title: One, filters: [{property: id, operator: "=", value: TSK-1}], columns: [{property: title}]}
  item_project: {entity_type: project, title: Projects, columns: [{property: title}]}
  late: {entity_type: task, title: Late, query_scope: late, condition: "entity.page ~= 4", columns: [{property: title}]}
  mine: {entity_type: task, title: Mine, order: manual, columns: [{property: title}]}
  nested:
    entity_type: task
    title: Nested
    group_by: {groups: [{id: busy, condition: "entity.status == 'busy'"}, {id: rest}]}
    columns: [{property: title}]
  open:
    entity_type: task
    title: Open
    filters: [{property: status, operator: "!=", value: busy}, {property: title, operator: "=", value: ""}]
    sort: [{property: page, direction: desc}]
    columns: [{property: title}, {property: dueDate, sortable: true}, {property: page, sortable: true}]
    filter_controls:
      - {property: dueDate}
      - {property: page}
      - {relation: blocks, direction: outgoing}
  whole: {entity_type: task, title: All, query_scope: all, columns: [{property: title}]}
kanbans:
  open:
    entity_type: task
    title: Board
    column_property: status
    card: {title: title, fields: [{property: dueDate}]}
    filter_controls: [{property: page}]
  wall: {entity_type: task, title: Wall, layout: wall, card: {title: title}}
  project: {entity_type: task, title: By task, columns_from: {relation: parent}, card: {title: title}}
pages:
  project:
    label: Project
    entity_type: project
    badge: health
    tabs:
      - {id: rows, label: Rows, list: open, scope: {relation: contains}}
      - {id: board, label: Board, kanban: open, scope: {relation: contains, direction: outgoing}}
      - {id: info, label: Details, detail: true, scope: root}
  task:
    label: Task
    entity_type: task
    tabs:
      - {id: blocked, label: Blocks, list: blocked, scope: {relation: blocks, direction: outgoing}}
ui: # the interface
    deck: {}
`

// localPages are the pages whose rows must stay the same: the address
// before and after, and the rows in order.
var localPages = [][3]string{
	{"/list/mine", "/list/mine", "TSK-1,TSK-2,TSK-3,TSK-5"},
	{"/list/nested", "/list/nested", "TSK-3,TSK-5,TSK-1,TSK-2"},
	{"/list/open", "/list/open", "TSK-2,TSK-1"},
	{"/list/open?sort=dueDate", "/list/open?sort=dueDate", "TSK-1,TSK-2"},
	{"/list/open?filter_dueDate=2026-01-02", "/list/open?filter_dueDate=2026-01-02", "TSK-2"},
	{"/list/open?filter_page=1", "/list/open?filter_page=1", "TSK-1"},
	{"/list/open?filter_blocks=TSK-2", "/list/open?filter_blocks=TSK-2", "TSK-1"},
	{"/list/late", "/list/late", "TSK-1,TSK-2,TSK-3"},
	{"/list/whole", "/list/whole", "TSK-1,TSK-2,TSK-3,TSK-4,TSK-5"},
	{"/kanban/open", "/kanban/open", "TSK-1,TSK-2,TSK-3,TSK-5"},
	{"/kanban/open?filter_page=3", "/kanban/open?filter_page=3", "TSK-3"},
	{"/p/project/PRJ-1/rows", "/screen/item_project_2/PRJ-1/rows", "TSK-1"},
	{"/p/project/PRJ-1/board", "/screen/item_project_2/PRJ-1/board", "TSK-1,TSK-3"},
	{"/p/task/TSK-1/blocked", "/screen/item_task/TSK-1/blocked", "TSK-3,TSK-2"},
}

func localFiles(app string) map[string]string {
	files := map[string]string{"schema.yaml": localSchema, "more.yaml": localInclude, "app.yaml": app,
		"entities/projects/PRJ-1.md": "---\nid: PRJ-1\ntype: project\ntitle: Big\nhealth: good\n---\n"}
	for id, props := range map[string]string{
		"TSK-1": "status: open\ndueDate: '2026-01-01'\npage: 1",
		"TSK-2": "status: open\ndueDate: '2026-01-02'\npage: 2",
		"TSK-3": "status: busy\ndueDate: '2026-01-03'\npage: 3",
		"TSK-4": "status: done\ndueDate: '2026-01-04'\npage: 4",
		"TSK-5": "status: busy",
	} {
		files["entities/tasks/"+id+".md"] = "---\nid: " + id + "\ntype: task\ntitle: Task " + id + "\n" + props + "\n---\n"
	}
	for _, r := range [][3]string{{"PRJ-1", "contains", "TSK-1"}, {"PRJ-1", "contains", "TSK-3"}, {"PRJ-1", "contains", "TSK-4"},
		{"TSK-1", "blocks", "TSK-2"}, {"TSK-1", "blocks", "TSK-3"}, {"TSK-5", "blocks", "TSK-1"}} {
		files["relations/"+strings.Join(r[:], "--")+".md"] = "---\nfrom: " + r[0] + "\nrelation: " + r[1] + "\nto: " + r[2] + "\n---\n"
	}
	return files
}

// open writes files to a project, opens it with rela and returns a reader
// of the row ids of a page.
func open(t *testing.T, files map[string]string) (rows func(path string) string, err error) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("RELA_DEV_USER", "alice")
	if err := relaapp.PrepareProcess(); err != nil {
		t.Fatal(err)
	}
	l, err := relaapp.OpenLocal(t.Context(), localbackend.Opener{}, dir)
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = l.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	if err := l.Start(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); l.Stop() })
	h, err := l.Handler(halyardui.Builder())
	if err != nil {
		t.Fatal(err)
	}
	caps := strings.Join(append(slices.Clone(vocab.Names), "nav@1"), ",")
	return func(path string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		q := url.Values{"path": {path}, "caps": {caps}}
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, halyardui.Prefix+"/page?"+q.Encode(), http.NoBody))
		var p halyard.Page
		if err := json.Unmarshal(rec.Body.Bytes(), &p); rec.Code != http.StatusOK || err != nil {
			t.Errorf("%s = %d %v %s", path, rec.Code, err, rec.Body)
		}
		var ids []string
		for _, b := range p.Blocks {
			if strings.HasPrefix(b.ID, "TSK-") {
				ids = append(ids, b.ID)
			}
		}
		return strings.Join(ids, ",")
	}, nil
}

// convertFiles converts app.yaml of files in place.
func convertFiles(t *testing.T, files map[string]string) sailconvert.Result {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"schema.yaml", "more.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var src sailconvert.Source
	if err := yaml.Unmarshal([]byte(files["app.yaml"]), &src); err != nil {
		t.Fatal(err)
	}
	var err error
	if src.Schema, err = sailconvert.LoadSchema(os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	r, err := sailconvert.Convert(src)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Apply([]byte(files["app.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	files["app.yaml"] = string(out)
	return r
}

func TestLocal_ConvertedProjectShowsTheSameRows(t *testing.T) {
	files := localFiles(localApp)
	before, err := open(t, files)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range localPages {
		if got := before(p[0]); got != p[2] {
			t.Errorf("before, %s = %s, want %s", p[0], got, p[2])
		}
	}
	r := convertFiles(t, files)
	if len(r.Queries) != 7 || len(r.Screens) != 9 {
		t.Errorf("%d queries and %d screens; notes:\n%s", len(r.Queries), len(r.Screens), strings.Join(r.Notes, "\n"))
	}
	after, err := open(t, files)
	if err != nil {
		t.Fatalf("rela refuses the converted file: %v\n%s", err, files["app.yaml"])
	}
	for _, p := range localPages {
		if got := after(p[1]); got != p[2] {
			t.Errorf("after, %s = %s, want %s", p[1], got, p[2])
		}
	}
}

// rela checks queries and ui.sail when it opens a project, so the test above
// fails when the converter writes something rela refuses.
func TestLocal_OpenRefusesABadConversion(t *testing.T) {
	for name, c := range map[string]struct{ old, new, want string }{
		"alias":        {"queries:\n", "queries:\n  x: {entity_type: todo}\n", "is an alias"},
		"scope":        {"query_scope: late\n", "query_scope: all\n", `unknown query_scope "all"`},
		"direction":    {"relation: blocks\n        direction: incoming\n", "relation: blocks\n", "explicit `direction:`"},
		"param":        {"page_value:\n", "page:\n", "not be reserved"},
		"tab":          {"id: board\n", "id: details\n", `unique and not "details"`},
		"unknown type": {"replaces: \"list:open\"", "replaces: \"list:none\"", "unknown list"},
	} {
		files := localFiles(localApp)
		convertFiles(t, files)
		// The queries come after the lists, so change the last match.
		i := strings.LastIndex(files["app.yaml"], c.old)
		if i < 0 {
			t.Errorf("%s: the converted file has no %q:\n%s", name, c.old, files["app.yaml"])
			continue
		}
		files["app.yaml"] = files["app.yaml"][:i] + c.new + files["app.yaml"][i+len(c.old):]
		if _, err := open(t, files); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}
