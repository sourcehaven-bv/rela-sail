//go:build sqlite

package designer

import (
	"testing"

	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/manifest"
)

func TestRecordLayout(t *testing.T) {
	e, send := studioFixture(t)
	home := studio("detail", "task")
	send(home, "", nil)
	field := studio("detail", "task", "deadline")
	p, err := e.Page(t.Context(), field, manifest.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	var conditional bool
	for _, a := range p.Actions {
		if a.ID == "save" {
			conditional = a.Props["halyard-components.conditions"] != nil
		}
	}
	if !conditional {
		t.Fatal("missing placement-dependent controls")
	}
	send(field, "save", object{"place": "section", "section": "Schedule", "collapsed": true, "edit": true})
	send(studio("detail", "task", "start"), "save", object{"place": "section", "section": "Schedule", "collapsed": true})
	send(studio("detail", "task", ""), "save", object{"order": "deadline, status, start"})
	check := func() {
		t.Helper()
		a, err := e.current.result.detailFields("task")
		if err != nil || len(a) != 3 || a[0].Property != "deadline" || !a[0].Edit || !a[2].Collapsed || a[2].Edit || a[1].Place != "summary" {
			t.Fatalf("layout %v %v", a, err)
		}
		if _, ok := e.current.result.resolve([]string{"sail", "types", "task", "tones", "status"}); !ok {
			t.Fatal("lost tones")
		}
	}
	check()
	for _, bad := range []string{"status,start", "status,start,start", "status,start,fake"} {
		if _, _, err := e.current.detailEdit([]string{"detail", "task", ""}, &h.Submit{Action: "save", Values: object{"order": bad}}); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	send(field, "restore", nil)
	send(home, "reset", nil)
	send("/design", "undo", nil)
	send("/design", "undo", nil)
	check()
	send(studio("detail", "project", "start"), "save", object{"place": "quick", "hide_empty": true})
	send("/design/review", "install", nil)
}

func TestSuggestedDetailLayout(t *testing.T) {
	e, _ := studioFixture(t)
	d := e.current.result.design
	for _, path := range [][]string{{"sail", "types", "task", "detail"}, {"sail", "types", "project", "detail"}} {
		edit := &Setting{Operation: "set", Path: path, Suggested: true, Value: "[{property: start, place: summary}]"}
		if err := d.configure(edit); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.configure(&Setting{Operation: "set", Path: detailPath("task"), Suggested: true, Value: "[{property: missing, place: summary}]"}); err == nil {
		t.Fatal("suggestion accepted a missing field")
	}
}
