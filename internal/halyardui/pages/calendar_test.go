package pages

import (
	"context"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

func calendarFixture() (*viewRela, *v1.Config) {
	f := &viewRela{
		schema: &v1.Schema{Entities: map[string]v1.EntityType{
			"task": {Plural: "tasks", Properties: map[string]v1.PropertyDef{"due": {Type: "date"}, "until": {Type: "date"}}},
		}},
		answers: map[string]any{"/api/v1/tasks": v1.ListResponse{Data: []v1.Entity{
			{ID: "T-1", Type: "task", Title: "One", Actions: map[string]bool{"update": true},
				EntityLinks: v1.EntityLinks{Self: "/api/v1/tasks/T-1"},
				Properties:  map[string]any{"due": "2026-03-10", "until": "2026-03-12", "kind": "x"}},
			{ID: "T-2", Type: "task", Title: "Two", Properties: map[string]any{"due": "2026-03-11"}},
			{ID: "T-3", Type: "task", Title: "Bad", Properties: map[string]any{"due": "soon"}},
		}}},
		entities: map[string]*v1.Entity{"T-1": {ID: "T-1", Actions: map[string]bool{"update": true},
			Properties: map[string]any{"due": "2026-03-10", "until": "2026-03-12"}}},
	}
	cfg := &v1.Config{Calendars: map[string]uiconf.Calendar{"cal": {Title: "Cal", DefaultView: "month",
		Sources: []uiconf.CalendarSource{{EntityType: "task", Date: "due", EndDate: "until", MaxSpan: 5,
			Where: []string{"status!=done"}, Label: "Tasks", Color: "violet"}},
		Event:      uiconf.CalendarEvent{Fields: []uiconf.KanbanCardField{{Property: "kind"}}},
		CreateForm: "new_task"}}}
	return f, withCreateForm(cfg, "new_task", "task")
}

func TestCalendar_Page(t *testing.T) {
	f, cfg := calendarFixture()
	b := buildAt(t, f, cfg, "/calendar/cal?view=week&anchor=2026-03-11")
	p := b.Page
	viewCheckLens(t, p, vocab.TypeCalendarV1)
	if p.Props["view"] != "week" || p.Props["anchor"] != "2026-03-11" {
		t.Errorf("props = %v", p.Props)
	}
	if len(contentBlocks(p)) != 2 || viewBlock(p, "T-1").Class != "t:task:drag" || viewBlock(p, "T-2").Class != "t:task" {
		t.Fatalf("blocks = %+v", contentBlocks(p))
	}
	call := f.calls[0]
	for _, want := range []string{"filter%5Bdue%5D%5Bgte%5D=2026-03-04", "filter%5Bdue%5D%5Blt%5D=2026-03-16",
		"filter%5Bstatus%5D%5Bne%5D=done"} {
		if !strings.Contains(call, want) {
			t.Errorf("read %s lacks %s", call, want)
		}
	}
	if a := viewAction(p, "next"); a == nil || a.To != "/calendar/cal?anchor=2026-03-18&view=week" {
		t.Errorf("next = %+v", a)
	}
	if a := viewAction(p, "period"); a == nil || !isQueryForm(p, a) {
		t.Errorf("period = %+v", a)
	}
	if viewAction(p, "new") == nil || b.Live[0].Path == "" || strings.Contains(b.Live[0].Path, "q=") {
		t.Errorf("new or live missing: %+v", b.Live)
	}
	// The event card: its configured fields first, the source's slot on
	// the bar and on the source field.
	bar, _, _ := decodeRec(viewBlock(p, "T-1"))
	if !reflect.DeepEqual(bar.Color, swatch(1, 1)) || bar.Fields[0].Field != "kind" || bar.Fields[1].Value != "Tasks" ||
		len(bar.Looks) != 1 || !reflect.DeepEqual(bar.Looks[0].Color, swatch(1, 1)) {

		t.Errorf("event = %+v", bar)
	}
	hidden := buildAt(t, f, cfg, "/calendar/cal?hide=0").Page
	if len(contentBlocks(hidden)) != 0 {
		t.Errorf("hidden source still drawn: %+v", contentBlocks(hidden))
	}
}

func TestCalendar_Reschedule(t *testing.T) {
	f, cfg := calendarFixture()
	b := buildAt(t, f, cfg, "/calendar/cal?view=month&anchor=2026-03-01")
	o, err := submitBuilt(context.Background(), b, &halyard.Submit{Path: "/calendar/cal", Action: "reschedule", Subject: "T-1",
		Values:        map[string]any{"start": "2026-03-17", "end": "2026-03-19"},
		Preconditions: map[string]string{"start": "2026-03-10", "end": "2026-03-12"}})
	if err != nil || o.Outcome != halyard.Stored {
		t.Fatalf("move = %+v %v", o, err)
	}
	if got := f.patches[0].Properties; got["due"] != "2026-03-17" || got["until"] != "2026-03-19" {
		t.Errorf("patch = %v", got)
	}
	o, _ = submitBuilt(context.Background(), b, &halyard.Submit{Path: "/calendar/cal", Action: "reschedule", Subject: "T-2",
		Values: map[string]any{"start": "2026-03-17", "end": "2026-03-17"}})
	if o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeUnknownAction {
		t.Errorf("move without update right = %+v", o)
	}
}

func TestCalendar_Window(t *testing.T) {
	d := func(s string) time.Time { v, _, _ := viewDay(s); return v }
	tests := []struct{ view, anchor, start, from, to string }{
		{"month", "2026-03-11", "monday", "2026-02-23", "2026-04-06"},
		{"week", "2026-03-11", "sunday", "2026-03-08", "2026-03-15"},
		{"day", "2026-03-11", "monday", "2026-03-11", "2026-03-12"},
	}
	for _, tc := range tests {
		from, to := calendarWindow(tc.view, d(tc.anchor), tc.start)
		if from.Format(viewDayLayout) != tc.from || to.Format(viewDayLayout) != tc.to {
			t.Errorf("%s %s = %s %s, want %s %s", tc.view, tc.anchor, from, to, tc.from, tc.to)
		}
	}
}

func TestParseWhere(t *testing.T) {
	for clause, want := range map[string]string{"a>=1": "a gte 1", "status != done": "status ne done",
		"a=b": "a eq b", "t~x": "t contains x", "a==b": "a eq b"} {
		p, op, v, ok := parseWhere(clause)
		if !ok || p+" "+op+" "+v != want {
			t.Errorf("parseWhere(%q) = %s %s %s %t", clause, p, op, v, ok)
		}
	}
	for _, bad := range []string{"", "=x", "a=~b", "nothing"} {
		if _, _, _, ok := parseWhere(bad); ok {
			t.Errorf("parseWhere(%q) ok", bad)
		}
	}
	src := uiconf.CalendarSource{Date: "due", Where: []string{"a=~b"}}
	if _, skip := calendarParams(src, v1.EntityType{}, time.Time{}, time.Time{}, ""); skip == "" {
		t.Error("an unreadable clause did not skip the source")
	}
	_ = url.Values{}
}

// TestCalendar_RelationFields pins that an event's relation field shows the
// titles of the targets rela includes, as the SPA's chips do.
func TestCalendar_RelationFields(t *testing.T) {
	f, cfg := calendarFixture()
	f.answers["/api/v1/tasks"] = listWithIncluded{
		ListResponse: v1.ListResponse{Data: []v1.Entity{{ID: "T-1", Type: "task", Title: "One",
			Properties: map[string]any{"due": "2026-03-10"}, Relations: map[string][]string{"owner": {"P-1", "P-9"}}}}},
		Included: map[string]v1.Entity{"P-1": {ID: "P-1", Title: "Ann"}},
	}
	cal := cfg.Calendars["cal"]
	cal.Event.Fields = []uiconf.KanbanCardField{{Relation: "owner", Label: "Owner"}}
	cfg.Calendars["cal"] = cal
	p := buildAt(t, f, cfg, "/calendar/cal?view=week&anchor=2026-03-11").Page
	bar, _, _ := decodeRec(viewBlock(p, "T-1"))
	var got string
	for _, fl := range bar.Fields {
		if fl.Label == "Owner" {
			got = fl.Value
		}
	}
	if got != "Ann, Untitled" || !strings.Contains(f.calls[0], "include=%2A") {
		t.Errorf("owner = %q, read %s", got, f.calls[0])
	}
}

func TestCompactCalendarDefault(t *testing.T) {
	for _, tc := range []struct{ query, want string }{{"", "week"}, {"?view=month", "month"}, {"?view=day", "day"}} {
		f, cfg := calendarFixture()
		router, err := New(f)
		if err != nil {
			t.Fatal(err)
		}
		target, err := ParseTarget("/calendar/cal" + tc.query)
		if err != nil {
			t.Fatal(err)
		}
		b, err := router.Build(WithCompactCalendar(t.Context()), cfg, target)
		if err != nil {
			t.Fatal(err)
		}
		if got := b.Page.Props["view"]; got != tc.want {
			t.Errorf("%q gave %v, want %s", tc.query, got, tc.want)
		}
	}
}
