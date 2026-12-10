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
`

func TestValidateAcceptsAScreen(t *testing.T) {
	cfg, sec := parse(t, queries+`
ui:
  sail:
    version: 1
    types: {task: {tones: {status: {blocked: danger}}}}
    screens:
      board: {show: {query: open, as: board, group: status, params: {status: [a, b]}}}
    menu: [{screen: board, weight: main}]
`)
	if errs := validate(sec, cfg); len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
}

func TestValidateRefuses(t *testing.T) {
	cfg, sec := parse(t, queries+`
ui:
  sail:
    version: 2
    extra: 1
    types: {task: {tones: {status: {blocked: red}}}}
    screens:
      a: {show: {query: nope, as: table}}
      b: {show: {query: open, as: board}}
      c: {show: {query: open, as: grid, group: owner, params: {secret: x}}}
    menu: [{screen: missing}]
`)
	got := strings.Join(validate(sec, cfg), "\n")
	for _, want := range []string{
		"version: must be 1", "extra", `tone "red"`, `unknown query "nope"`, "a board needs a group",
		"as: must be table or board", `"owner" is not a facet`, "params.secret", `unknown screen "missing"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
