package pages

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

func testListDefinition() *listDef {
	schema := groupSchema()
	return &listDef{id: "t", typ: "ticket", cfg: listCfg().Lists["t"], def: schema.Entities["ticket"], schema: schema}
}

func TestRowCheckTransitions(t *testing.T) {
	l := testListDefinition()
	style := sailconf.ListStyle{Leading: "completion", Control: "status", On: "done", Off: "open"}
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

func TestListControlsRequireAnAllowedTransition(t *testing.T) {
	l := testListDefinition()
	e := ticketRow("one", "doing", false)
	e.Actions = map[string]bool{"update": true}
	e.FieldAffordances = &map[string]v1.FieldAffordance{"status": {Options: map[string]bool{"done": false}}}
	style := sailconf.ListStyle{Leading: "pill", Control: "status"}
	if got := l.pillValues(style, &e); !slices.Equal(got, []string{"open"}) {
		t.Fatal(got)
	}
	style.On, style.Off = "done", "open"
	for _, kind := range []string{"checkbox", "completion", "flag", "favourite", "pin", "switch"} {
		style.Leading = kind
		if id, _ := l.controlFor(style, &e); id != "" {
			t.Errorf("%s offered forbidden transition", kind)
		}
		style.Control = "flag"
		if id, next := l.controlFor(style, &e); id != checkRow || next != true {
			t.Errorf("%s: %q, %v", kind, id, next)
		}
		style.Control = "status"
	}
	style.Leading = "pill"
	e.Redacted = &[]string{"status"}
	if len(l.pillValues(style, &e)) > 0 {
		t.Error("redacted enum offered choices")
	}
}

func TestExplicitMeaningsOnly(t *testing.T) {
	v := NewValues(groupSchema(), &v1.Config{Styles: map[string]map[string]string{"status": {"done": "badge-green", "blocked": "badge-red"}}}, LangEN)
	for _, key := range []string{"done", "blocked", "doing", "approved", "overdue", "mistral"} {
		if tone := v.Tone("ticket", "status", key); tone != "" {
			t.Errorf("inferred %q from %q", tone, key)
		}
	}
	v.sail = &sailconf.Config{Types: map[string]sailconf.TypeStyle{"ticket": {Tones: map[string]map[string]string{"status": {"done": "danger", "mistral": "success"}}}}}
	if v.Tone("ticket", "status", "done") != "danger" || v.Tone("ticket", "status", "mistral") != "success" {
		t.Error("explicit choices did not win")
	}
}
