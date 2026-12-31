package sailconf

import (
	"os"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

func parse(t *testing.T, doc string) (*uiconf.Config, uiconf.UISection) {
	t.Helper()
	var cfg uiconf.Config
	if err := yaml.Unmarshal([]byte(doc), &cfg); err != nil {
		t.Fatal(err)
	}
	var raw struct {
		UI map[string]uiconf.UISection `yaml:"ui"`
	}
	if err := yaml.Unmarshal([]byte(doc), &raw); err != nil {
		t.Fatal(err)
	}
	return &cfg, raw.UI[UIName]
}

const queries = `
queries:
  open:
    entity_type: task
    params: {status: {property: status}}
    facets: [status]
    anchors: [{relation: part_of}]
`

func TestValidateAcceptsAScreen(t *testing.T) {
	cfg, sec := parse(t, queries+`
ui:
  sail:
    version: 1
    types: {task: {tones: {status: {blocked: danger}}, facts: [status, due, owner, size]}}
    screens:
      board: {show: {query: open, as: board, group: status, params: {status: [a, b]}}}
      project:
        for: project
        facts: []
        badge: health
        open: overview
        details: {label: About, after: tasks, prompt: Review}
        tabs:
          - {id: tasks, label: Tasks, show: {query: open, via: part_of, as: table}}
          - {id: all, list: all, show: {query: open, via: part_of, params: {status: a}}}
          - {id: lanes, kanban: lanes, show: {query: open, via: part_of}}
          - {id: overview, dashboard: home}
          - {id: plan, gantt: roadmap}
    menu: [{screen: board, weight: main}]
lists:
  all: {entity_type: task}
kanbans:
  lanes: {entity_type: task, column_property: status}
dashboards:
  home: {title: Home}
gantts:
  roadmap: {hierarchy: [part_of]}
`)
	if errs := validate(sec, cfg); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
}

func TestValidateRefuses(t *testing.T) {
	cfg, sec := parse(t, queries+`
  both:
    entity_type: task
    anchors: [{relation: blocks}, {relation: blocks, direction: incoming}]
  other: {entity_type: project, anchors: [{relation: part_of}]}
lists:
  all: {entity_type: task}
kanbans:
  lanes: {entity_type: task, column_property: status}
ui:
  sail:
    version: 2
    extra: 1
    types:
      task: {tones: {status: {blocked: red}}, facts: [status, due, status]}
      project: {facts: [a, b, c, d, e]}
      person: {facts: [~, name]}
    screens:
      a: {show: {query: nope, as: table}}
      b: {show: {query: open, as: board}}
      c: {show: {query: open, as: grid, group: owner, params: {secret: x}}}
      d: {show: {query: open, as: table, via: part_of}}
      e: {for: project, tabs: [{id: details, show: {query: open, as: table}}, {id: x, show: {query: open, as: table, via: nope}}]}
      f: {for: project}
      h: {for: task, tabs: [{id: x, show: {query: both, as: table, via: blocks}}]}
      g: {for: person, open: nope, tabs: [{id: y, dashboard: missing}, {id: z, gantt: missing, show: {query: open}}, {id: w, gantt: missing2, show: {as: table}}]}
      k:
        for: team
        tabs:
          - {id: a, list: nope, show: {query: open, via: part_of}}
          - {id: b, list: all, kanban: lanes, show: {query: open, via: part_of, as: table, params: {x: 1}}}
          - {id: c, kanban: lanes, show: {query: other, via: part_of}}
          - {id: d, list: all}
          - {id: e, list: all, gantt: missing}
          - {id: f, list: all, show: {query: nope, via: part_of}}
          - {id: g, list: all, show: {query: open}}
      i: {show: {query: open, as: table}, facts: [status], badge: status}
      j: {replaces: "list:all", show: {query: open}, facts: [status], badge: status}
    menu: [{screen: missing}, {screen: e}]
`)
	got := strings.Join(validate(sec, cfg), "\n")
	for _, want := range []string{
		"version: must be 1", "extra", `tone "red"`, `unknown query "nope"`, "a board needs a group",
		"as: must be table or board", `"owner" is not a facet`, "params.secret", `unknown screen "missing"`,
		"only a tab of an item screen", `"project" already has item screen "e"`, `not "details"`,
		"name one of the query's anchors", `"nope" is not an anchor`, `item screen "e" needs an item`,
		`unknown dashboard "missing"`, "set exactly one query, configured view or form", "a gantt tab has no show",
		`open: "nope" is not a tab`, `several anchors over "blocks"`,
		`types.task.facts[2]: "status" is listed twice`, "types.project.facts: at most 4 facts, not 5",
		"types.person.facts[0]: must name a property", `screens.k.tabs[0].list: unknown list "nope"`, "screens.k.tabs[1]: set list or kanban, not both",
		"screens.k.tabs[1].show: as, group and fields come from the list", `screens.k.tabs[1].show.params.x: not a param`,
		`screens.k.tabs[2].show.query: query "other" reads`, "screens.k.tabs[3]: set exactly one",
		"screens.k.tabs[4]: a gantt tab has no list or kanban", `screens.k.tabs[5].show.query: unknown query "nope"`,
		"screens.k.tabs[6].show.via: a tab narrows to the item", "screens.i.facts: only an item screen", "screens.i.badge: only an item screen",
		"screens.j.facts: only an item screen", "screens.j.badge: only an item screen",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// A screen's facts replace the type's, an empty list included; an absent or
// null one keeps them.
func TestFacts(t *testing.T) {
	var c Config
	if err := yaml.Unmarshal([]byte(`
types: {task: {facts: [status]}}
screens: {own: {for: task, facts: [due]}, none: {for: task, facts: []}, absent: {for: task}, null: {for: task, facts: }}
`), &c); err != nil {
		t.Fatal(err)
	}
	for screen, want := range map[string][]string{
		"": {"status"}, "own": {"due"}, "none": {}, "absent": {"status"}, "null": {"status"},
	} {
		if got := c.Facts("task", screen); !slices.Equal(got, want) {
			t.Errorf("Facts(task, %q) = %v, want %v", screen, got, want)
		}
	}
	if (*Config)(nil).Facts("task", "") != nil || c.Facts("other", "") != nil {
		t.Error("facts without a setting")
	}
}

func TestUnknownNames(t *testing.T) {
	c := &Config{
		Types:   map[string]TypeStyle{"task": {Facts: []string{"status", "nope"}}, "gone": {Facts: []string{"status"}}, "plain": {}},
		Screens: map[string]Screen{"s": {For: "task", Facts: []string{"typo"}, Badge: "bad"}, "t": {For: "plain"}},
	}
	got := c.UnknownNames(uihost.SchemaSummary{EntityTypes: []string{"task"}, Properties: []uihost.PropertySummary{{Name: "status"}}})
	want := []string{
		`ui.sail.types.gone: unknown entity type "gone"`, `ui.sail.types.task.facts[1]: unknown property "nope"`,
		`ui.sail.screens.s.facts[0]: unknown property "typo"`, `ui.sail.screens.s.badge: unknown property "bad"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("UnknownNames = %q, want %q", got, want)
	}
	if (*Config)(nil).UnknownNames(uihost.SchemaSummary{}) != nil {
		t.Error("nil config has unknown names")
	}
}

// A preset param without a value would show more rows than the screen says.
func TestPresetParamValues(t *testing.T) {
	for val, want := range map[string]string{
		"a": "a", "[a, b]": "a,b", "3": "3", "true": "true", "2026-01-31": "2026-01-31", "2026-01-31T00:00:00Z": "2026-01-31T00:00:00Z",
		"007": "007", "True": "true", "0x7": "7", "+7": "7", "'0x7'": "0x7", "1e6": "1e6", "12345678.0": "12345678.0",
		"": "!", "null": "!", "''": "!", "[]": "!", "[a, null]": "!", "{1: 2}": "!", "[{1: 2}]": "!", "{x: y}": "!", "[[a]]": "!",
	} {
		cfg, sec := parse(t, queries+"\nui:\n  sail:\n    version: 1\n    screens:\n      s: {show: {query: open, as: table, params: {status: "+val+"}}}\n")
		errs := validate(sec, cfg)
		if want == "!" {
			if len(errs) != 1 || !strings.Contains(errs[0], "screens.s.show.params.status: must be a value") {
				t.Errorf("%q: errors = %v", val, errs)
			}
			continue
		}
		var c Config
		if err := sec.Decode(&c); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(c.Screens["s"].Show.ParamValues()["status"], ","); len(errs) != 0 || got != want {
			t.Errorf("%q = %q, errors %v", val, got, errs)
		}
	}
}

// The example in docs/ui-sail.md is a block this build accepts.
func TestDocsExample(t *testing.T) {
	md, err := os.ReadFile("../../../docs/ui-sail.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(md), "```yaml\n")
	doc, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatal("no example in docs/ui-sail.md")
	}
	cfg, sec := parse(t, doc+"\nlists: {tasks: {entity_type: task}}\n")
	if errs := validate(sec, cfg); sec.IsZero() || len(errs) != 0 {
		t.Errorf("the example is refused: %v", errs)
	}
}

// A key that YAML does not read as text hides nothing from the checks.
func TestValidateSeesThroughOddKeys(t *testing.T) {
	cfg, sec := parse(t, queries+`
ui:
  sail:
    version: 1
    types: {1: {}, task: {facts: [a, b, c, d, e], colour: x}}
    screens:
      2026: {show: {query: open, as: table, true: x}}
      p: {for: project, bagde: x, tabs: [{id: a, 1: x, show: {query: open, via: part_of, as: table, shwo: 1}}]}
`)
	errs := strings.Join(validate(sec, cfg), "\n")
	for _, want := range []string{"types.task.facts: at most 4", "colour", "screens.2026.show", "bagde", "tabs[0]", "shwo"} {
		if !strings.Contains(errs, want) {
			t.Errorf("no error about %s in:\n%s", want, errs)
		}
	}
}

func TestSwitchParams(t *testing.T) {
	doc := `
queries: {open: {entity_type: task, marks: {late: "true"}, params: {late: {mark: late}}}}
ui: {sail: {version: 1, screens: {s: {show: {query: open, as: table, params: {late: %s}}}}}}
`
	for val, ok := range map[string]bool{"true": true, "false": true, "yes please": false, "[true, true]": false, "5": false} {
		cfg, sec := parse(t, strings.Replace(doc, "%s", val, 1))
		if errs := validate(sec, cfg); (len(errs) == 0) != ok {
			t.Errorf("late: %s: errors = %v", val, errs)
		}
	}
}

func TestIgnoredSettingsAreRefused(t *testing.T) {
	for screen, want := range map[string]string{
		"{open: x, show: {query: open, as: table}}": "screens.s.open",
		"{for: project, show: {as: table}}":         "screens.s.show",
	} {
		cfg, sec := parse(t, queries+"\nui: {sail: {version: 1, screens: {s: "+screen+"}}}\n")
		if errs := validate(sec, cfg); len(errs) != 1 || !strings.Contains(errs[0], want) {
			t.Errorf("%s: errors = %v", screen, errs)
		}
	}
}

func TestValidateFindsEveryKey(t *testing.T) {
	for _, key := range []string{"2026", "007", "0x10", "2026-01-01", "True", "1.50", "!!binary cA==", "&a x"} {
		cfg, sec := parse(t, queries+"\nui: {sail: {version: 1, types: {"+key+": {facts: [a, b, c, d, e]}}, "+
			"screens: {"+strings.TrimPrefix(key, "&a ")+": {for: project, show: {as: table}, facts: [a, b, c, d, e]}}}}\n")
		errs := strings.Join(validate(sec, cfg), "\n")
		if strings.Count(errs, "at most 4") != 2 || !strings.Contains(errs, ".show: an item") {
			t.Errorf("key %s: errors = %s", key, errs)
		}
	}
	// A merged block is checked as a written one.
	cfg, sec := parse(t, queries+`
ui:
  sail:
    version: 1
    types: {task: &t {facts: [a, b, c, d, e]}, project: {<<: *t}, team: {<<: [*t], facts: [a]}}
`)
	errs := strings.Join(validate(sec, cfg), "\n")
	if !strings.Contains(errs, "types.project.facts: at most 4") || strings.Contains(errs, "types.team") {
		t.Errorf("merged: errors = %s", errs)
	}
}

func TestStandalonePlanningViews(t *testing.T) {
	cfg, sec := parse(t, `
ui:
  sail:
    version: 1
    screens:
      plan:
        title: Planning
        tabs:
        - {id: dates, calendar: shipped}
        - {id: hours, grid: time}
        - {id: flow, sankey: stages}
`)
	if errs := validate(sec, cfg); len(errs) > 0 {
		t.Fatal(errs)
	}
	errs := checkTabs("tabs", []Tab{{ID: "bad", Calendar: "x", List: "l"}, {ID: "item", Grid: "a"}, {ID: "badpath", Sankey: "../s"}}, cfg, "task")
	if len(errs) != 5 {
		t.Errorf("validation = %v", errs)
	}
}

func TestItemActivityTabs(t *testing.T) {
	cfg, sec := parse(t, `
ui:
  sail:
    version: 1
    screens:
      work:
        for: task
        tabs:
        - {id: talk, item: comments}
        - {id: versions, item: history}
        - {id: chat, item: channels}
        - {id: brief, document: summary}
      desk:
        title: Desk
        tabs:
        - {id: mail, tool: inbox}
        - {id: find, tool: search}
        - {id: report, document: report}
`)
	if errs := validate(sec, cfg); len(errs) > 0 {
		t.Fatal(errs)
	}
	tabs := []Tab{{ID: "chat", Item: "comments"}, {ID: "versions", Item: "history"}}
	if errs := checkTabs("tabs", tabs, cfg, "task"); len(errs) > 0 {
		t.Fatal(errs)
	}
	if errs := checkTabs("tabs", tabs, cfg, ""); len(errs) != 2 {
		t.Fatal(errs)
	}
	for _, bad := range []Tab{{ID: "unknown", Item: "random"}, {ID: "mix", Item: "comments", Form: "edit"}} {
		if errs := checkTabs("tabs", []Tab{bad}, cfg, "task"); len(errs) == 0 {
			t.Fatal(bad)
		}
	}
}

func TestFormTabTargets(t *testing.T) {
	cfg, sec := parse(t, `
forms:
  task: {entity_type: task}
ui:
  sail:
    version: 1
    screens:
      project:
        for: project
        tabs:
        - {id: edit, form: task, after_save: missing}
        - {id: bad, form: missing}
        - {id: both, form: task, list: tasks}
`)
	got := strings.Join(validate(sec, cfg), "\n")
	for _, want := range []string{`form "task" must edit project`, `unknown form "missing"`, "a form tab has no list or kanban", "after_save: use an existing tab id"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestDetailsPosition(t *testing.T) {
	for _, tc := range []struct{ screen, want string }{
		{`{for: project, details: {after: missing}}`, "details.after"},
		{`{details: {label: More}, show: {query: open}}`, "requires an item screen"},
	} {
		cfg, sec := parse(t, queries+"\nui:\n  sail:\n    version: 1\n    screens:\n      review: "+tc.screen+"\n")
		if errs := validate(sec, cfg); !strings.Contains(strings.Join(errs, " "), tc.want) {
			t.Errorf("%s: %v", tc.screen, errs)
		}
	}
}

func TestAreaGroups(t *testing.T) {
	const fixture = `
lists: {all_tickets: {entity_type: ticket}}
ui:
  sail:
    version: 1
    groups:
      browse:
        - id: rows
          view: list:all_tickets
          select: detail
          span: {slim: 12, expanded: 5}
        - id: detail
          label: Ticket details
          entity: ticket
          span: {slim: 12, expanded: 7}
          presentation: {slim: drill, expanded: inline}
    screens:
      work:
        title: Project work
        layout:
          - {id: first, use: browse}
          - {id: second, use: browse}
    menu:
      - {screen: work, label: Project work}
`
	cfg, sec := parse(t, fixture)
	if errs := validate(sec, cfg); len(errs) != 0 {
		t.Fatal(errs)
	}
	c, err := Of(cfg)
	if err != nil {
		t.Fatal(err)
	}
	areas := c.Areas("work")
	if len(areas) != 4 || areas[0].Target != "first.detail" || areas[2].Target != "second.detail" {
		t.Fatalf("areas: %+v", areas)
	}
	if RegionID("a-b.c") == RegionID("a.b-c") {
		t.Fatal("region collision")
	}
	for _, tc := range []struct{ from, to, want string }{
		{"second, use", "first, use", "duplicate area"},
		{"id: detail", "id: rows", "duplicate area"},
		{"select: detail", "select: missing", "missing"},
		{"select: detail", "select: first.detail", ""},
		{"expanded: 5", "expanded: 13", "span.expanded"},
		{"slim: drill", "slim: panel", "presentation.slim"},
		{"entity: ticket", "entity: other", "destination must accept"},
		{"use: browse", "use: unknown", "layout[0].use"},
		{"view: list:all_tickets", "view: screen:work", "nested view"},
		{"select: detail", "selcet: detail", "selcet"},
	} {
		t.Run(tc.to, func(t *testing.T) {
			cfg, sec := parse(t, strings.Replace(fixture, tc.from, tc.to, 1))
			got := strings.Join(validate(sec, cfg), " ")
			if (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
				t.Errorf("want %q got %q", tc.want, got)
			}
		})
	}
}

func TestRelationWidgets(t *testing.T) {
	cfg, sec := parse(t, queries+`
ui:
  sail:
    version: 1
    types:
      task: {icon: checklist, relations: {owner: inline, children: list}}
`)
	if errs := validate(sec, cfg); len(errs) != 0 {
		t.Fatal(errs)
	}
	cfg, sec = parse(t, queries+`
ui:
  sail:
    version: 1
    types:
      task: {relations: {owner: unknown}}
`)
	if !strings.Contains(strings.Join(validate(sec, cfg), " "), "types.task.relations.owner") {
		t.Fatal("bad widget accepted")
	}
}

func TestAgendasAndRelationTags(t *testing.T) {
	const head = queries + `
dashboards:
  mine: {title: Mine}
ui:
  sail:
    version: 1
`
	cfg, sec := parse(t, head+`    agendas: {mine: {date: due, context: part_of, tag: project}}
    screens:
      p: {for: project, tabs: [{id: t, page_tab: project/tasks, relation_tags: {part_of: project}}]}
`)
	if errs := validate(sec, cfg); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	for doc, want := range map[string]string{
		"    agendas: {mine: {context: part_of}}\n":        "agendas.mine.date: required",
		"    agendas: {mine: {date: due, tag: project}}\n": "agendas.mine.tag: requires context",
		"    agendas: {other: {date: due}}\n":              `agendas.other: unknown dashboard "other"`,
		"    agendas: {mine: {date: due, colour: red}}\n":  "colour",
		"    agendas: [mine]\n":                            "agendas",
		"    agendas: {mine: due}\n":                       "agendas",
		"    agendas: {mine: {date: [due]}}\n":             "agendas",
		"    screens: {p: {for: project, tabs: [{id: t, page_tab: project/tasks, relation_tags: [part_of]}]}}\n":      "relation_tags",
		"    screens: {p: {for: project, tabs: [{id: t, page_tab: project/tasks, relation_tags: {part_of: [a]}}]}}\n": "relation_tags",
		"    screens: {p: {for: project, tabs: [{id: t, page_tab: project/tasks, relation_tags: {part_of: ~}}]}}\n":   "tabs[0].relation_tags: map each relation",
		"    screens: {p: {for: project, tabs: [{id: t, page_tab: project/tasks, relation_tags: {part_of: 1}}]}}\n":   "tabs[0].relation_tags: map each relation",
		"    screens: {p: {for: project, tabs: [{id: t, page_tab: tasks}]}}\n":                                        "page_tab: use page/tab",
		"    screens: {p: {tabs: [{id: t, page_tab: project/tasks}]}}\n":                                              "page_tab: use page/tab",
	} {
		cfg, sec := parse(t, head+doc)
		errs := strings.Join(validate(sec, cfg), "\n")
		if (want == "" && errs != "") || (want != "" && !strings.Contains(errs, want)) {
			t.Errorf("%s: errors = %q, want %q", doc, errs, want)
		}
	}
}

func TestUnknownAgendaAndTagNames(t *testing.T) {
	sum := uihost.SchemaSummary{
		EntityTypes: []string{"task", "project", "person"},
		Properties:  []uihost.PropertySummary{{Name: "due"}},
		Relations:   []uihost.RelationSummary{{Name: "part_of", TargetTypes: []string{"project"}}},
	}
	c := &Config{
		Agendas: map[string]Agenda{
			"a": {Date: "due", Context: "part_of", Tag: "project"},
			"b": {Date: "dew", Context: "partof"},
			"c": {Date: "due", Context: "part_of", Tag: "projct"},
			"d": {Date: "due", Context: "part_of", Tag: "person"},
		},
		Screens: map[string]Screen{"s": {For: "task", Tabs: []Tab{{ID: "x", RelationTags: map[string]string{"part_of": "project", "owner": "person"}}}}},
	}
	got := c.UnknownNames(sum)
	want := []string{
		`ui.sail.agendas.b.date: unknown property "dew"`, `ui.sail.agendas.b.context: unknown relation "partof"`,
		`ui.sail.agendas.c.context: unknown entity type "projct"`, `ui.sail.agendas.d.context: relation "part_of" does not lead to "person"`,
		`ui.sail.screens.s.tabs[0].relation_tags.owner: unknown relation "owner"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("UnknownNames =\n%q\nwant\n%q", got, want)
	}
}

func TestDisplaySettings(t *testing.T) {
	const doc = `
kanbans:
  lanes: {entity_type: task, column_property: status}
lists:
  tasks: {entity_type: task}
ui:
  sail:
    version: 1
    boards:
      lanes: {hide_card_ids: true, card_footer: [assigned, due], card_avatar: photo}
    lists:
      tasks: {listed_groups_only: true, add_label: Add task}
    types:
      task:
        parent_line: parent
        task_sections:
          children: {status: state, done: [closed], add_own_type: true}
`
	cfg, sec := parse(t, doc)
	if errs := validate(sec, cfg); len(errs) != 0 {
		t.Fatal(errs)
	}
	for _, bad := range []string{"[assigned, assigned]", "[]", "[due, '']"} {
		cfg, sec = parse(t, strings.Replace(doc, "[assigned, due]", bad, 1))
		if len(validate(sec, cfg)) == 0 {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestListLayouts(t *testing.T) {
	const doc = "lists:\n  tasks: {entity_type: task}\nui:\n  sail:\n    version: 1\n    list_layout: split\n    creation: form\n    lists:\n      tasks: {layout: comparison, creation: inline}\n"
	cfg, sec := parse(t, doc)
	if errs := validate(sec, cfg); len(errs) > 0 {
		t.Fatal(errs)
	}
	c, err := Of(cfg)
	if err != nil || c.List("tasks").Layout != "comparison" || c.List("other").Layout != "split" || c.List("tasks").Creation != "inline" || c.List("other").Creation != "form" {
		t.Fatalf("invalid defaults %v %v", c, err)
	}
	for _, bad := range []string{"layout: bogus", "detail: unknown", "after_create: bogus", "quick: [a, b, a]", "quick: [a, b, c, d]"} {
		cfg, sec = parse(t, strings.Replace(doc, "layout: comparison", bad, 1))
		if len(validate(sec, cfg)) == 0 {
			t.Fatal(bad)
		}
	}
}
