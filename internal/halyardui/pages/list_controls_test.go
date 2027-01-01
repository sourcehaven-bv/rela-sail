package pages

import (
	"context"
	"testing"
	"time"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

func testListDefinition() *listDef {
	schema := groupSchema()
	return &listDef{id: "t", typ: "ticket", cfg: listCfg().Lists["t"], def: schema.Entities["ticket"], schema: schema}
}

func TestRowCheckTransitions(t *testing.T) {
	l := testListDefinition()
	style := sailconf.ListStyle{Leading: "toggle", Control: "status", On: "done", Off: "open"}
	e := ticketRow("one", "doing", false)
	e.Actions = map[string]bool{"update": true}
	check := func(id string, want any) {
		t.Helper()
		got, target := l.controlFor(style, &e)
		if got != id || target != want {
			t.Fatalf("got (%q, %v), want (%q, %v)", got, target, id, want)
		}
	}
	check(checkRow, "done")
	e.Properties["status"] = "done"
	check(uncheckRow, "open")
	e.Actions["update"] = false
	check("", nil)
	e.Actions["update"] = true
	keys := []string{"status"}
	e.Redacted = &keys
	check("", nil)
	e.Redacted = nil
	delete(e.Versions.Properties, "status")
	check("", nil)
	style.Control = "flag"
	check(checkRow, true)
	e.Properties["flag"] = true
	check(uncheckRow, false)
}

func TestPersonalListView(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	load := func(project, person string) *listDef {
		l := testListDefinition()
		ctx := WithListOptions(WithPrincipal(context.Background(), person), project)
		l.prepareOptions(ctx, Input{})
		if l.options == nil {
			t.Fatal("missing options")
		}
		return l
	}
	save := func(group, sort, density string) string {
		t.Helper()
		o, err := load("books", "a").options.save(&halyard.Submit{Values: map[string]any{"group": group, "sort": sort, "density": density}})
		if err != nil {
			t.Fatal(err)
		}
		return string(o.Outcome)
	}
	if save("value:status", "-title", "compact") != halyard.Stored {
		t.Fatal("save")
	}
	l := load("books", "a")
	if l.groupProp() != "status" || l.density != "compact" || l.sortParam(nil) != "status,-title" {
		t.Fatalf("saved view %q %q %q", l.groupProp(), l.density, l.sortParam(nil))
	}
	if load("books", "b").grouped() || load("other", "a").grouped() {
		t.Fatal("settings leaked")
	}
	if save("value:private", "-title", "compact") != halyard.Refused {
		t.Fatal("accepted private column")
	}
	if save("default", "default", "default") != halyard.Stored || load("books", "a").grouped() {
		t.Fatal("reset")
	}
}

func TestExactDayHidesOnlyRedundantDates(t *testing.T) {
	l := testListDefinition()
	l.cfg = groupedCfg(map[string]any{"property": "due", "buckets": "relative"}).Lists["t"]
	today := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	e := ticketRow("one", "doing", false)
	for _, offset := range []int{-1, 0, 1, 4, 10} {
		e.Properties["due"] = today.AddDate(0, 0, offset).Format(time.DateOnly)
		if l.exactDay(&e, today) != (offset == 0 || offset == 1) {
			t.Errorf("day offset %d", offset)
		}
	}
}
