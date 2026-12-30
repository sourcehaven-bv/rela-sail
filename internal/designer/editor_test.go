//go:build sqlite

package designer

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/manifest"
)

func TestDesigner(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "Library.rela")
	e, err := New(Request{Destination: path}, false)
	if err != nil {
		t.Fatal(err)
	}
	submit := func(path, action string, v object) {
		t.Helper()
		page, err := e.Page(ctx, path, manifest.Caps{})
		if err != nil {
			t.Fatal(err)
		}
		out, err := e.Submit(ctx, &h.Submit{Path: path, Position: page.Position, Action: action, Values: v}, manifest.Caps{})
		if err != nil || out.Outcome != h.Stored {
			t.Fatalf("%s %v: %+v %v", path, v, out, err)
		}
	}
	submit("/design/new", "save", object{"label": "Book", "body": true})
	verify := func() {
		p, err := e.Page(ctx, "/design/preview/book", manifest.Caps{})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Blocks) == 0 || len(p.Actions) > 0 {
			t.Fatal("missing or writable preview")
		}
	}
	verify()
	for i, typ := range kinds {
		opts := object{"label": typ.Label, "key": fmt.Sprintf("field_%d", i), "type": typ.Value, "columns": "item:string, quantity:integer", "system": "crm", "choices": "one,two", "currency": "EUR"}
		if typ.Value == "decimal" {
			opts["required"] = true
			opts["min"] = "0"
			opts["max"] = "100"
			opts["scale"] = "2"
		}
		submit("/design/field/book", "save", opts)
	}
	submit("/design/entity/book", "body", nil)
	verify()
	submit("/design", "undo", nil)
	submit("/design", "redo", nil)
	submit("/design/review", "install", nil)
	result, err := Build(Request{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if _, on := result.form("book"); on {
		t.Fatal("body was re-enabled")
	}
}

func TestFieldRules(t *testing.T) {
	lo, hi, negative := 2, 1, -1
	for _, r := range []Rules{{Min: &lo, Max: &hi}, {Scale: &negative}} {
		if rules(object{"type": "decimal"}, Change{Rules: &r}) == nil {
			t.Fatalf("accepted invalid rules %+v", r)
		}
	}
	p := object{"type": "string", "required": true}
	if err := rules(p, Change{Field: "isbn", Rules: &Rules{Unique: true}}); err != nil || p["required"] != nil || p["unique"] != true {
		t.Fatalf("updating rules got %v, %v", p, err)
	}
}

func TestFieldGuidance(t *testing.T) {
	e, send := studioFixture(t)
	help := func(path string) map[string]string {
		t.Helper()
		page, err := e.Page(context.Background(), path, manifest.Caps{})
		if err != nil {
			t.Fatal(err)
		}
		result := map[string]string{}
		for _, b := range page.Blocks {
			if name, ok := b.Props["name"].(string); ok {
				result[name] = text(b.Props["help"])
			}
		}
		return result
	}
	for _, path := range []string{"/design/field/task", route("form", "schema", "entities", "task", "properties", "status")} {
		fields := help(path)
		for _, key := range []string{"required", "unique", "min", "max", "scale"} {
			if fields[key] == "" {
				t.Errorf("%s missing help for %s", path, key)
			}
		}
	}
	if help("/design/new")["body"] == "" {
		t.Fatal("missing notes guidance")
	}
	send("/design/field/task", "save", object{"label": "Score", "type": "integer", "unique": true})
	send("/design/field/task", "save", object{"label": "Summary", "type": "markdown"})
	send("/design/review", "install", nil)
	reopened, err := New(Request{Path: e.source.Destination}, false)
	if err != nil {
		t.Fatal(err)
	}
	e = reopened
	if _, shown := help("/design/field/task/score")["unique"]; shown {
		t.Fatal("unsupported uniqueness option")
	}
	if got := e.current.result.fieldKind("task", "summary", obj(e.current.properties("task")["summary"])); got != "Formatted text" {
		t.Fatal(got)
	}
}

func TestDesignerNavigationAndReview(t *testing.T) {
	e, err := New(Request{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Accept([]Change{{Kind: "addEntity", Entity: "task", Label: "Task"}, {Kind: "addField", Entity: "task", Field: "location", Label: "Location", Type: "string"}}); err != nil {
		t.Fatal(err)
	}
	page := func(path string) *h.Page {
		t.Helper()
		p, err := e.Page(context.Background(), "/design/"+path, manifest.Caps{})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	config := page("config")
	if len(config.Markup) == 0 || config.Markup[0].Label != "Structure and navigation" {
		t.Fatal("missing primary configuration group")
	}
	seen := map[string]bool{}
	for _, a := range config.Actions {
		if a.To != "" && seen[a.To] {
			t.Fatalf("duplicate configuration link %q", a.To)
		}
		seen[a.To] = true
	}
	entity := page("entity/task")
	for i, want := range []string{"Fields", "Relationships", "Layout and settings"} {
		if len(entity.Markup) <= i || entity.Markup[i].Label != want {
			t.Fatalf("missing section %d %q", i, want)
		}
	}
	review := page("review")
	if len(review.Blocks) != 3 || review.Blocks[0].Label != "Save as a new app" || review.Blocks[2].Label != "Location · Added" {
		t.Fatalf("unexpected review rows: %+v", review.Blocks)
	}
	for _, a := range review.Actions {
		if a.To == "/design/review/1" {
			return
		}
	}
	t.Fatal("cannot inspect added field")
}
