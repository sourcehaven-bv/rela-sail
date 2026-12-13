package sailconf

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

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
    types: {task: {tones: {status: {blocked: danger}}}}
    screens:
      board: {show: {query: open, as: board, group: status, params: {status: [a, b]}}}
      project:
        for: project
        open: overview
        tabs:
          - {id: tasks, label: Tasks, show: {query: open, via: part_of, as: table}}
          - {id: overview, dashboard: home}
          - {id: plan, gantt: roadmap}
    menu: [{screen: board, weight: main}]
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
ui:
  sail:
    version: 2
    extra: 1
    types: {task: {tones: {status: {blocked: red}}}}
    screens:
      a: {show: {query: nope, as: table}}
      b: {show: {query: open, as: board}}
      c: {show: {query: open, as: grid, group: owner, params: {secret: x}}}
      d: {show: {query: open, as: table, via: part_of}}
      e: {for: project, tabs: [{id: details, show: {query: open, as: table}}, {id: x, show: {query: open, as: table, via: nope}}]}
      f: {for: project}
      h: {for: task, tabs: [{id: x, show: {query: both, as: table, via: blocks}}]}
      g: {for: person, open: nope, tabs: [{id: y, dashboard: missing}, {id: z, gantt: missing, show: {query: open}}, {id: w, gantt: missing2, show: {as: table}}]}
    menu: [{screen: missing}, {screen: e}]
`)
	got := strings.Join(validate(sec, cfg), "\n")
	for _, want := range []string{
		"version: must be 1", "extra", `tone "red"`, `unknown query "nope"`, "a board needs a group",
		"as: must be table or board", `"owner" is not a facet`, "params.secret", `unknown screen "missing"`,
		"only a tab of an item screen", `"project" already has item screen "e"`, `not "details"`,
		"name one of the query's anchors", `"nope" is not an anchor`, `item screen "e" needs an item`,
		`unknown dashboard "missing"`, "set exactly one of show, dashboard and gantt", "a gantt tab has no show",
		`open: "nope" is not a tab`, `several anchors over "blocks"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
