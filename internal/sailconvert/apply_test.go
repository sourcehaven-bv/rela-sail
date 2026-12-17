package sailconvert

import (
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const small = "lists: {open: {entity_type: task, condition: \"entity.status ~= 'done'\"}}"

// Apply inserts whole lines and keeps every other byte of the file.
func TestApplyKeepsTheFile(t *testing.T) {
	sail := "  sail:\n    screens:\n      open:\n        replaces: \"list:open\"\n        show:\n          query: open\n    version: 1\n"
	queries := "  open:\n    entity_type: task\n    where: \"entity.status ~= 'done'\"\n"
	newUI, newQueries := "\n"+header+"ui:\n"+sail+"queries:\n"+queries, "\n"+header+"queries:\n"+queries
	four := func(s string) string { return "  " + strings.TrimSuffix(strings.ReplaceAll(s, "\n", "\n  "), "  ") }
	for name, c := range map[string]struct{ in, out string }{
		"neither key":     {small + "\n", small + "\n" + newUI},
		"no last newline": {small, small + "\n" + newUI},
		"odd layout":      {"# top\n\n" + small + "   # why\n\n\n\n", "# top\n\n" + small + "   # why\n\n\n\n" + newUI},
		"ui with two spaces": {"ui:\n  # the deck\n  deck: {a: 1}\n\n" + small + "\n",
			"ui:\n" + sail + "  # the deck\n  deck: {a: 1}\n\n" + small + "\n" + newQueries},
		"ui with four spaces": {small + "\nui:\n    deck:\n        a: 1 # one\napp: {name: X}\n",
			small + "\nui:\n" + four(sail) + "    deck:\n        a: 1 # one\napp: {name: X}\n" + newQueries},
		"ui with a comment": {small + "\nui: # ours\n  deck: {a: 1}\n", small + "\nui: # ours\n" + sail + "  deck: {a: 1}\n" + newQueries},
		"quoted ui":         {small + "\n\"ui\":\n  deck: {a: 1}\n", small + "\n\"ui\":\n" + sail + "  deck: {a: 1}\n" + newQueries},
		"both empty":        {"queries:\nui: # ours\n" + small + "\n", "queries:\n" + queries + "ui: # ours\n" + sail + small + "\n"},
		"empty braces": {"queries: {} # none\n" + small + "\nui: {}\n",
			"queries: # none\n" + queries + small + "\nui: \n" + sail},
		"null":             {"queries: ~\nui: null\n" + small + "\n", "queries: \n" + queries + "ui: \n" + sail + small + "\n"},
		"ui in other text": {small + "\nnote: |\n  ui:\n   x\n", small + "\nnote: |\n  ui:\n   x\n" + newUI},
		"wide characters":  {"# é\n" + small + " # é\n\"ui\": {} # é\n", "# é\n" + small + " # é\n\"ui\": # é\n" + sail + newQueries},
	} {
		t.Run(name, func(t *testing.T) {
			r := convert(t, c.in)
			out, err := r.Apply([]byte(c.in))
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != c.out {
				t.Errorf("output:\n%s\nwant:\n%s", out, c.out)
			}
			crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
			if strings.Contains(c.in, "\n") {
				if out, err = r.Apply([]byte(crlf(c.in))); err != nil || string(out) != crlf(c.out) {
					t.Errorf("with CRLF: %v\n%q\nwant\n%q", err, out, crlf(c.out))
				}
			}
			var back struct {
				Queries map[string]any
				UI      map[string]any
			}
			if err := yaml.Unmarshal(out, &back); err != nil || back.Queries["open"] == nil || back.UI["sail"] == nil {
				t.Errorf("output does not read back: %v %v", err, back)
			}
		})
	}
}

// Apply refuses a file it cannot edit without changing something else.
func TestApplyRefuses(t *testing.T) {
	r := convert(t, small)
	for name, c := range map[string]struct{ in, want string }{
		"braces":           {small + "\nui: {deck: {a: 1}}\n", "line 2: ui: is not a block with one key per line"},
		"alias":            {"x: &x {deck: 1}\nui: *x\n", "line 2: ui: is not a block"},
		"text":             {"ui: deck\n", "line 1: ui: is not a block"},
		"value on next":    {"ui:\n  {}\n", "line 2: cannot edit the empty value of ui:"},
		"split braces":     {"queries: {\n}\n", "line 1: cannot edit the empty value of queries:"},
		"all in braces":    {"{ui: {}}\n", "not a block of keys"},
		"no keys":          {"", "not a block of keys"},
		"kept blank lines": {"note: |+\n  x\n\n", "would change other settings"},
		"two documents":    {"a: 1\n---\nb: 1\n", "would change other settings"},
		"end marker":       {"a: 1\n...\n", "cannot be edited"},
		"indented keys":    {"  a: 1\n", "cannot be edited"},
		"not YAML":         {"a: [\n", "yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := r.Apply([]byte(c.in))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q; output:\n%s", err, c.want, out)
			}
		})
	}
}

func TestApplyNothing(t *testing.T) {
	in := "lists: {mine: {entity_types: [task, project]}}"
	out, err := convert(t, in, `list "mine": it has entity_types, and a query reads one entity_type; left as it is`).Apply([]byte(in))
	if err != nil || string(out) != in {
		t.Errorf("out = %q, %v; want the file unchanged", out, err)
	}
}

// YAML counts these as line breaks, so line numbers would point elsewhere.
func TestApplyRefusesOddLineBreaks(t *testing.T) {
	r := convert(t, "lists: {open: {entity_type: task}}")
	utf16 := []byte{0xff, 0xfe}
	for _, c := range "title: \"a\u2028b\"\nui: {}\n" {
		utf16 = append(utf16, byte(c), byte(c>>8))
	}
	if _, err := r.Apply(utf16); err == nil {
		t.Error("a UTF-16 file was edited")
	}
	for _, br := range []string{"\u2028", "\u2029", "\u0085", "\r"} {
		for _, file := range []string{"title: \"a" + br + "b\"\nui: {}\n", "# a" + br + "b\nui: {}\n"} {
			if _, err := r.Apply([]byte(file)); err == nil {
				t.Errorf("%q was edited", file)
			}
		}
	}
}

func TestApplyLargeFile(t *testing.T) {
	var b strings.Builder
	b.WriteString("lists:\n")
	for i := range 3000 {
		fmt.Fprintf(&b, "  l%d: {entity_type: task, title: \"List %d\"}\n", i, i)
	}
	r := convert(t, b.String())
	out, err := r.Apply([]byte(b.String()))
	if err != nil || len(r.Queries) != 3000 || !strings.HasPrefix(string(out), b.String()) || len(out) > 10*b.Len() {
		t.Fatalf("%d queries, %d bytes, %v", len(r.Queries), len(out), err)
	}
}
