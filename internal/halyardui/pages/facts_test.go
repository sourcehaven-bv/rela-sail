package pages

import (
	"reflect"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
)

func factSchema() *v1.Schema {
	return &v1.Schema{Entities: map[string]v1.EntityType{"task": {Plural: "tasks", Properties: map[string]v1.PropertyDef{
		"status": {Type: "string", Values: []string{"late", "ok"}, Labels: map[string]string{"late": "Te laat"}},
		"due":    {Type: "date", Label: "Deadline"},
		"owner":  {Type: "string"},
		"note":   {Type: "text"},
		"tags":   {Type: "string", List: true, Values: []string{"late", "ok"}},
		"done":   {Type: "boolean"},
		"doc":    {Type: "file"},
		"lines":  {Type: "rows", Rows: &v1.RowsDef{}},
		"site":   {Type: "string", Display: &v1.PropertyDisplay{LinkDisplay: v1.LinkDisplay{Link: true, LinkText: "Open"}}},
	}}}}
}

func factInput() Input {
	tone := map[string]string{"late": "danger"}
	return Input{Lang: "en", Config: &v1.Config{}, Sail: &sailconf.Config{Types: map[string]sailconf.TypeStyle{
		"task": {Tones: map[string]map[string]string{"status": tone, "tags": tone}}}}}
}

func TestItemFacts(t *testing.T) {
	tests := []struct {
		name  string
		e     v1.Entity
		names []string
		want  halyard.FactList
	}{
		{"no setting", v1.Entity{Properties: map[string]any{"owner": "ann"}}, nil, nil},
		{"label, operator tone, typed date, order", v1.Entity{Properties: map[string]any{"status": "late", "due": "2026-12-03", "done": false}},
			[]string{"due", "status", "done"}, halyard.FactList{
				{Label: "Deadline", Value: "Dec 3, 2026", Kind: "date", Raw: "2026-12-03"},
				{Label: "Status", Value: "Te laat", Tone: "danger"}, {Label: "Done", Value: "No"}}},
		{"hidden, locked, unset and blank look the same", v1.Entity{
			Properties: map[string]any{"status": "late", "owner": "ann", "note": " \n‮"},
			Redacted:   &[]string{"status"}, Inaccessible: []v1.InaccessibleField{{Name: "owner"}}},
			[]string{"status", "owner", "note", "due"}, nil},
		{"files, tables and unknown names", v1.Entity{Properties: map[string]any{"doc": "attachments/T-1/doc/x.pdf",
			"lines": []any{map[string]any{"a": "b"}}, "nope": "x"}}, []string{"doc", "lines", "nope"}, nil},
		{"control and bidi characters", v1.Entity{Properties: map[string]any{"owner": "a\x1b[2J‮b\nc"}},
			[]string{"owner"}, halyard.FactList{{Label: "Owner", Value: "a [2J b c"}}},
		{"a list has the tone of its only value", v1.Entity{Properties: map[string]any{"tags": []any{"late"}}},
			[]string{"tags"}, halyard.FactList{{Label: "Tags", Value: "Late", Tone: "danger"}}},
		{"a longer list has no tone", v1.Entity{Properties: map[string]any{"tags": []any{"late", "ok"}}},
			[]string{"tags"}, halyard.FactList{{Label: "Tags", Value: "Late, Ok"}}},
		{"a link shows its address", v1.Entity{Properties: map[string]any{"site": "https://example.org"}},
			[]string{"site"}, halyard.FactList{{Label: "Site", Value: "https://example.org"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := itemFacts(factInput(), factSchema(), "task", &tc.e, tc.names); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("facts = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestItemBadge(t *testing.T) {
	e := &v1.Entity{Properties: map[string]any{"status": "late", "owner": strings.Repeat("é", 50), "doc": "a/b"},
		Redacted: &[]string{"note"}}
	for name, want := range map[string]string{
		"": "", "status": "Te laat", "owner": strings.Repeat("é", maxBadge-1) + "…", "doc": "", "note": "", "nope": "",
	} {
		if got := itemBadge(factInput(), factSchema(), "task", e, name); got != want {
			t.Errorf("badge %q = %q, want %q", name, got, want)
		}
	}
}

// Whatever the lengths, the facts fit Halyard's budget, so a long value or
// label never makes the server refuse the page, and no value goes blank.
func TestFitFacts(t *testing.T) {
	sizes := []int{1, 10, 29, 30, 40, 119, 120, 256}
	for n := 1; n <= halyard.FactsBudget; n++ {
		for _, l := range sizes {
			for _, v := range sizes {
				facts := []halyard.Fact{{Label: "Status", Value: "Open"}}
				for len(facts) < n {
					facts = append(facts, halyard.Fact{Label: strings.Repeat("é", l), Value: strings.Repeat("ü", v)})
				}
				facts = facts[len(facts)-n:]
				if n == 1 {
					facts = []halyard.Fact{{Label: strings.Repeat("é", l), Value: strings.Repeat("ü", v)}}
				}
				fitFacts(facts)
				if err := halyard.CheckFactsBudget(facts); err != nil {
					t.Fatalf("%d facts of %d+%d: %v", n, l, v, err)
				}
				for _, f := range facts {
					if len([]rune(f.Value)) < min(v, 4) || f.Label == "" {
						t.Fatalf("%d facts of %d+%d: %+v", n, l, v, f)
					}
				}
			}
		}
	}
	facts := []halyard.Fact{{Label: "Status", Value: "Open"}, {Label: "Note", Value: strings.Repeat("x", 300)}}
	fitFacts(facts)
	if facts[0].Value != "Open" || halyard.FactsText(facts) != halyard.FactsBudgetText {
		t.Errorf("facts = %+v, want the short fact whole and the long one filling the rest", facts)
	}
}
