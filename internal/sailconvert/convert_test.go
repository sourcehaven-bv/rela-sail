package sailconvert

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

const schema = `
entities: {task: {aliases: [todo]}, bug: {}, project: {}, team: {}, person: {}}
relations:
  contains: {from: [project], to: [task]}
  part_of: {from: [task], to: [project]}
  leads: {from: [project], to: [task]}
  assigned_to: {from: [person], to: [task]}
  blocks: {from: [task], to: [task]}
  concerns: {from: [project, task], to: [task]}
`

// source parses app with the schema of these tests.
func source(t *testing.T, app string) Source {
	t.Helper()
	s, err := LoadSchema(fstest.MapFS{"schema.yaml": {Data: []byte(schema)}})
	if err != nil {
		t.Fatal(err)
	}
	src := Source{Schema: s}
	if err := yaml.Unmarshal([]byte(app), &src); err != nil {
		t.Fatal(err)
	}
	return src
}

// convert converts app and checks that the notes are want.
func convert(t *testing.T, app string, want ...string) Result {
	t.Helper()
	r, err := Convert(source(t, app))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Notes, want) {
		t.Errorf("notes =\n%s\nwant\n%s", strings.Join(r.Notes, "\n"), strings.Join(want, "\n"))
	}
	return r
}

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
    mode: steps
    header: Review
    badge: health
    tabs:
      - {id: summary, prompt: Start, dashboard: project, scope: root}
      - {id: board, kanban: open, scope: {relation: contains, direction: outgoing}}
      - {id: rows, list: open, scope: {relation: contains, direction: outgoing}}
      - {id: plan, gantt: roadmap, scope: root}
      - {id: about, label: About, prompt: Finish, detail: true, scope: root}
  team:
    entity_type: team
    tabs:
      - {id: overview, dashboard: team}
ui:
  deck: {quick_entry: {form: f}}
`

func TestConvert(t *testing.T) {
	r := convert(t, app,
		`list "open": it can no longer be sorted by modified, which a query allows only in its own sort`,
		`kanban "by_project": its columns come from a relation, which a query cannot group by; left as it is`,
		`page "project": its badge now shows the label of "health" instead of the stored value`,
		`page "team": tab "overview" has no scope: root; left as it is`)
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
	if it := r.Screens["item_project"]; it.Details.After != "plan" || it.Details.Label != "About" || it.Details.Prompt != "Finish" || it.Header != "Review" || it.Mode != "steps" || it.Tabs[0].Prompt != "Start" || it.For != "project" || it.Open != "summary" || it.Badge != "health" || len(it.Tabs) != 4 ||
		it.Tabs[0].Dashboard != "project" || it.Tabs[1].Show.Via != "contains" || it.Tabs[3].Gantt != "roadmap" ||
		it.Tabs[1].Kanban != "open" || it.Tabs[1].Show.Query != "board_open" || it.Tabs[2].List != "open" || it.Tabs[2].Show.Query != "open" {
		t.Errorf("item screen = %+v", it)
	}
	if _, ok := r.Screens["item_team"]; ok {
		t.Error("the team page was converted")
	}

	out, err := r.Apply([]byte(app))
	if err != nil {
		t.Fatal(err)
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
	r := convert(t, `
lists:
  my-tasks: {entity_type: task}
  my_tasks: {entity_type: task}
  mixed: {entity_types: [task, bug]}
  related: {entity_type: task, filter_controls: [{relation: blocks, direction: outgoing}], filters: [{property: status, operator: "=", value: ""}]}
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
`,
		`list "mixed": it has entity_types, and a query reads one entity_type; left as it is`,
		`list "my_tasks": its id gives no free query name; left as it is`,
		`list "twice": it has two "==" filters on "a", which a query refuses; left as it is`,
		`page "project": it gets a tab with the details of the item`,
		`page "task": tab "blockers" needs relation "blocks" in one direction, and query "related" has it in the other; left as it is`,
		`page "team_a": "team" has several pages, and a type has one item screen; left as it is`,
		`page "team_b": "team" has several pages, and a type has one item screen; left as it is`)
	if len(r.Queries) != 2 || r.Screens["my_tasks"].Replaces != "list:my-tasks" {
		t.Errorf("queries = %v, screens = %v", r.Queries, r.Screens)
	}
	q := r.Queries["my_tasks"]
	if len(q.Params) != 2 || q.Params["status"].Property != "status" || q.Params["priority"].Property != "priority" {
		t.Errorf("params = %v, want the matrix card's properties", q.Params)
	}
	if len(q.Anchors) != 2 || q.Anchors[0].Direction != outgoing || !q.Anchors[1].Direction.IsIncoming() {
		t.Errorf("anchors = %v, want part_of outgoing and leads incoming", q.Anchors)
	}
	for _, id := range []string{"item_task", "item_team_a", "item_team_b"} {
		if _, ok := r.Screens[id]; ok {
			t.Errorf("%s was converted", id)
		}
	}
	if len(r.Queries["related"].Filters) != 0 {
		t.Errorf("an empty filter was kept: %v", r.Queries["related"].Filters)
	}
}

// A view rela would refuse as a query stays as it is, and so does a page
// that shows it.
func TestConvertSkips(t *testing.T) {
	r := convert(t, `
lists:
  alias: {entity_type: todo}
  blank: {entity_type: task, filters: [{property: status, operator: "=", value: " "}]}
  ids: {entity_type: task, filters: [{property: id, operator: "=", value: T-1}]}
  mine: {entity_types: [task, project]}
  "bad\e[31m": {entity_types: [task, project]}
  whole: {entity_type: task, query_scope: all}
kanbans:
  wall: {entity_type: task, layout: wall}
pages:
  list: {tabs: [{id: a, list: mine}]}
  project: {entity_type: project, tabs: [{id: own, list: mine, scope: {relation: part_of}}]}
  task: {entity_type: todo, tabs: [{id: own, dashboard: task, scope: root}]}
  person: {entity_type: person, tabs: [{id: details, dashboard: person, scope: root}]}
`,
		`list "alias": its entity type "todo" is an alias or is not in the schema, and only the type's own name works; left as it is`,
		`list "bad\x1b[31m": it has entity_types, and a query reads one entity_type; left as it is`,
		`list "blank": its filter on "status" has a blank value, which a query refuses; left as it is`,
		`list "ids": it filters on id, which is not a property, and a query filters only on properties; left as it is`,
		`list "mine": it has entity_types, and a query reads one entity_type; left as it is`,
		`list "whole": it has query_scope: all, which a query refuses; left as it is`,
		`kanban "wall": it has no column_property to group by; left as it is`,
		`page "list": it is not about one item, and only such a page becomes an item screen; left as it is`,
		`page "person": tab "details" has the id of the details tab of an item screen; left as it is`,
		`page "project": tab "own" shows list "mine", which is not converted; left as it is`,
		`page "task": its entity type "todo" is an alias or is not in the schema, and only the type's own name works; left as it is`)
	if len(r.Queries) != 0 || len(r.Screens) != 0 {
		t.Errorf("converted %v and %v", r.Queries, r.Screens)
	}
}

// An anchor keeps an explicit direction and gets one the schema gives; a
// page scope is seen from the other side.
func TestConvertDirections(t *testing.T) {
	r := convert(t, `
lists:
  blockers: {entity_type: task}
  blocked: {entity_type: task}
  out: {entity_type: task, filter_controls: [{relation: blocks, direction: outgoing}]}
  in: {entity_type: task, filter_controls: [{relation: blocks, direction: incoming}]}
  both: {entity_type: task, filter_controls: [{relation: blocks, direction: outgoing}, {relation: blocks, direction: incoming}]}
  wrong: {entity_type: task, filter_controls: [{relation: part_of, direction: incoming}]}
  shared: {entity_type: task}
pages:
  task:
    entity_type: task
    tabs:
      - {id: blocked, list: blocked, scope: {relation: blocks, direction: outgoing}}
      - {id: blockers, list: blockers, scope: {relation: blocks, direction: incoming}}
  project: {entity_type: project, tabs: [{id: own, list: shared, scope: {relation: concerns}}]}
`, `list "wrong": its filter on relation "part_of" has no anchor, since the schema does not give "task" that side of it`,
		`page "project": it gets a tab with the details of the item`, `page "task": it gets a tab with the details of the item`)
	for query, want := range map[string][]uiconf.QueryAnchor{
		// The item blocks the rows of "blocked", so from a row it is incoming.
		"blocked":  {{Relation: "blocks", Direction: incoming}},
		"blockers": {{Relation: "blocks", Direction: outgoing}},
		"out":      {{Relation: "blocks", Direction: outgoing}},
		"in":       {{Relation: "blocks", Direction: incoming}},
		"both":     {{Relation: "blocks", Direction: outgoing}, {Relation: "blocks", Direction: incoming}},
		"wrong":    nil,
		// A project is on one side of concerns and a task on both, so only
		// the project's side is inferred.
		"shared": {{Relation: "concerns", Direction: incoming}},
	} {
		if got := r.Queries[query].Anchors; !slices.Equal(got, want) {
			t.Errorf("anchors of %s = %v, want %v", query, got, want)
		}
	}
}

// A property whose name is no param name gets a derived, unique one, and a
// property keeps its own name when that is valid.
func TestParamNames(t *testing.T) {
	r := convert(t, `
lists:
  t:
    entity_type: task
    filter_controls: [{property: dueDate}, {property: due-date}, {property: due_date}, {property: page}, {property: 2nd},
      {property: "\u00e9"}, {property: XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX}]
`)
	want := map[string]string{"due_date": "due_date", "due_date_2": "due-date", "due_date_3": "dueDate",
		"page_value": "page", "nd": "2nd", "value": "\u00e9", strings.Repeat("x", 56): strings.Repeat("X", 72)}
	got := map[string]string{}
	for name, p := range r.Queries["t"].Params {
		got[name] = p.Property
		if !nameRE.MatchString(name) || slices.Contains(reserved, name) {
			t.Errorf("%q is not a valid param name", name)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("params = %v, want %v", got, want)
	}
}

func TestItemScreenIDIsFree(t *testing.T) {
	r := convert(t, `
lists: {item_project: {entity_type: task}}
pages: {project: {entity_type: project, tabs: [{id: own, dashboard: project, scope: root}]}}
`, `page "project": it gets a tab with the details of the item`)
	if r.Screens["item_project"].Replaces != "list:item_project" || r.Screens["item_project_2"].For != "project" {
		t.Errorf("screens = %+v", r.Screens)
	}
}

// A page keeps every setting: one an item screen has no place for leaves the
// page as it is.
func TestLostSettings(t *testing.T) {
	for setting, want := range map[string]string{
		"mode: steps":           "",
		"mode: tabs":            "",
		"header: Hi":            "",
		"assign: {status: a}":   "assign",
		"suggestions: false":    "suggestions",
		"replaces_detail: true": "replaces_detail with another first tab",
	} {
		checkLost(t, "{entity_type: project, "+setting+", tabs: [{id: a, gantt: g, scope: root}]}", want)
	}
	for setting, want := range map[string]string{
		"permission: p": "permission", "walk: true": "walk", "done_when: x": "done_when",
	} {
		checkLost(t, "{entity_type: project, tabs: [{id: a, gantt: g, scope: root, "+setting+"}]}", want+` of tab "a"`)
	}
	checkLost(t, "{entity_type: project, replaces_detail: true, tabs: [{id: a, detail: true, scope: root}]}", "")
	checkLost(t, "{entity_type: project, tabs: [{id: a, label: About, detail: true, scope: root}]}", "")
	checkLost(t, "{entity_type: project, header: Hi, tabs: [{id: a, walk: true, gantt: g, scope: root}]}", `walk of tab "a"`)
}

// Icons do not show on a page or tab, so they do not keep a page from
// converting.
func TestIconsGetANote(t *testing.T) {
	for _, page := range []string{
		"{entity_type: project, icon: star, tabs: [{id: a, gantt: g, scope: root}]}",
		"{entity_type: project, tabs: [{id: a, icon: star, gantt: g, scope: root}]}",
	} {
		r := convert(t, "pages: {p: "+page+"}", `page "p": it gets a tab with the details of the item`,
			`page "p": its icons are left out; rela-sail shows none on a page or tab`)
		if len(r.Screens) != 1 {
			t.Errorf("%s was not converted", page)
		}
	}
}

func checkLost(t *testing.T, page, want string) {
	t.Helper()
	t.Run(page, func(t *testing.T) {
		app := "pages: {p: " + page + "}"
		if want == "" {
			var notes []string
			if !strings.Contains(page, "detail: true") {
				notes = append(notes, `page "p": it gets a tab with the details of the item`)
			}
			if r := convert(t, app, notes...); len(r.Screens) != 1 {
				t.Error("the page was not converted")
			}
			return
		}
		if r := convert(t, app, `page "p": an item screen cannot express `+want+`; left as it is`); len(r.Screens) != 0 {
			t.Error("the page was converted")
		}
	})
}

// A setting rela adds to a page or tab must be looked at here: convert it,
// or name it in lostSettings.
func TestPageSettingsAreKnown(t *testing.T) {
	tab := reflect.TypeFor[uiconf.Page]().Field(1).Type.Elem()
	for typ, want := range map[reflect.Type]string{
		reflect.TypeFor[uiconf.Page]():       "PageHeader Tabs Mode Suggestions Assign",
		reflect.TypeFor[uiconf.PageHeader](): "Label Icon Header EntityType Badge ReplacesDetail",
		tab:                                  "ID Label Icon Permission List Kanban Calendar Gantt Dashboard Document Detail Prompt Walk DoneWhen Scope",
	} {
		var got []string
		for i := range typ.NumField() {
			got = append(got, typ.Field(i).Name)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s has settings %s, want %s", typ.Name(), got, want)
		}
	}
}

func TestLoadSchema(t *testing.T) {
	s, err := LoadSchema(fstest.MapFS{
		"metamodel.yaml": {Data: []byte(`
namespace: https://example.org/
includes: [./shared/isms.yaml]
entities: {item: {abstract: true}, task: {extends: item}, note: {abstract: false}}
relations: {has: {from: [item], to: [note]}}
`)},
		"shared/isms.yaml": {Data: []byte(`
namespace: isms
entities: {task: {extends: item, aliases: [Todo]}, risk: {}}
relations: {treats: {from: [task], to: [risk, note]}}
`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"task": "task", "isms.task": "isms.task", "isms.todo": "isms.task",
		"TASK": "task", "note": "note", "item": "", "todo": ""} {
		if got := s.typeName(name); got != want {
			t.Errorf("typeName(%q) = %q, want %q", name, got, want)
		}
	}
	for _, c := range []struct {
		rel, typ string
		want     uiconf.Direction
	}{{"has", "isms.task", outgoing}, {"has", "note", incoming}, {"isms.treats", "isms.task", outgoing},
		{"isms.treats", "isms.risk", incoming}, {"isms.treats", "note", incoming}} {
		if got, ok := s.direction(c.rel, c.typ, ""); !ok || got != c.want {
			t.Errorf("direction(%s, %s) = %s %v, want %s", c.rel, c.typ, got, ok, c.want)
		}
	}
	if _, ok := s.direction("isms.treats", "task", ""); ok {
		t.Error("the root's task is on no side of isms.treats")
	}
	if _, err := LoadSchema(fstest.MapFS{"schema.yaml": {Data: []byte("includes: [gone.yaml]")}}); err == nil {
		t.Error("a missing include was not reported")
	}
}

func TestLoadSchemaStaysInTheProject(t *testing.T) {
	dir := t.TempDir()
	for _, inc := range []string{"../other.yaml", "a/../../other.yaml", "/../other.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, "schema.yaml"), []byte("includes: ["+inc+"]\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSchema(os.DirFS(dir)); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("include %s: err = %v, want an invalid path", inc, err)
		}
	}
}

// rela reads an include with a leading slash from the project directory.
func TestLoadSchemaSlashInclude(t *testing.T) {
	s, err := LoadSchema(fstest.MapFS{
		"schema.yaml": {Data: []byte("includes: [/shared.yaml]\n")},
		"shared.yaml": {Data: []byte("entities: {task: {}}\n")},
	})
	if err != nil || s.typeName("task") != "task" {
		t.Errorf("types = %v, %v", s.types, err)
	}
}

func TestPreserveListPresentation(t *testing.T) {
	raw := `lists:
  mine: {entity_type: task, order: manual}
  nested: {entity_type: task, group_by: {groups: [{id: late, condition: "entity.due ~= nil"}, {id: rest}]}}
`
	result := convert(t, raw)
	out, err := result.Apply([]byte(raw))
	if err != nil || len(result.Queries) != 2 || !strings.Contains(string(out), raw) {
		t.Fatalf("%v %s", err, out)
	}
}
