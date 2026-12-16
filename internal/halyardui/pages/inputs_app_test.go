package pages

import (
	"errors"
	"testing"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// inAmsterdam runs the test with the views' clock in Europe/Amsterdam.
func inAmsterdam(t *testing.T) {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skip("no zone database:", err)
	}
	old := viewNow
	viewNow = func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, loc) }
	t.Cleanup(func() { viewNow = old })
}

func TestDateTimeInput(t *testing.T) {
	inAmsterdam(t)
	prop := v1.PropertyDef{Type: "datetime", Required: true}
	in, ok := fieldInput(LangNL, nil, "at", prop, "", "2026-01-02T09:30:15Z", nil, nil)
	if !ok || in.Type != vocab.InputDatetime || in.Value != "2026-01-02T10:30" ||
		in.Pattern != vocab.DatetimePattern || in.Help != "Tijden in Europe/Amsterdam" {

		t.Fatalf("input = %+v", in)
	}
	if kindOf(nil, prop, "") != kindDateTime || !autosaveKind(kindDateTime) {
		t.Error("a datetime is an autosave date-time input")
	}
	for _, c := range []struct {
		raw, prev string
		want      any
		err       error
	}{
		{"2026-01-02T10:30", "2026-01-02T09:30:15Z", "2026-01-02T09:30:15Z", nil},
		{"2026-01-02T11:00", "2026-01-02T09:30:15Z", "2026-01-02T10:00:00Z", nil},
		{"2026-07-01T11:00", "", "2026-07-01T09:00:00Z", nil},
		{"2026-01-02T10:00:00+02:00", "", "2026-01-02T08:00:00Z", nil},
		{"2026-03-29T02:30", "", nil, errNoSuchTime},
		{"2026-13-01T10:00", "", nil, errDateTime},
		{"tomorrow", "", nil, errDateTime},
	} {
		got, err := wireValueWas(kindDateTime, prop, c.raw, c.prev)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("wireValueWas(%q, %q) = %v, %v; want %v, %v", c.raw, c.prev, got, err, c.want, c.err)
		}
	}
	if _, err := wireValue(kindDateTime, prop, " "); !errors.Is(err, errEmpty) {
		t.Errorf("empty = %v", err)
	}
	if _, err := wireValue(kindDateTime, prop, 3.0); err == nil {
		t.Error("a number is no date-time")
	}
	if got := localValue("not a time"); got != "not a time" {
		t.Errorf("localValue keeps a value it cannot read: %q", got)
	}
}

func TestZoneName_Local(t *testing.T) {
	old := viewNow
	t.Cleanup(func() { viewNow = old })
	viewNow = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("XYZ", 3600)) }
	if got := zoneName(); got != "XYZ" {
		t.Errorf("zoneName = %q", got)
	}
	viewNow = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local) }
	if got := zoneName(); got == "" || got == "Local" {
		t.Errorf("zoneName of the local zone = %q, want its abbreviation", got)
	}
}

func TestExternalRefInput(t *testing.T) {
	prop := v1.PropertyDef{Type: typeExternalRef, System: "Jira", Required: true}
	in, ok := fieldInput(LangNL, nil, "jira", prop, "", map[string]any{"id": "ABC-1", "url": "https://j.example"}, nil, nil)
	if !ok || !in.Readonly || in.Required || in.Value != "ABC-1" || in.Help != "Gezet door de Jira-synchronisatie" {
		t.Fatalf("input = %+v", in)
	}
	in, _ = fieldInput(LangEN, nil, "jira", v1.PropertyDef{Type: typeExternalRef}, "", nil, nil, nil)
	if in.Help != "Set by the sync" {
		t.Errorf("help = %q", in.Help)
	}
	if _, err := wireValue(kindExternalRef, prop, "XYZ-9"); !errors.Is(err, errReadOnly) {
		t.Errorf("a write of an external ref = %v, want refused", err)
	}
	if autosaveKind(kindExternalRef) {
		t.Error("an external ref is no autosave input")
	}
}

func TestRecurrenceField(t *testing.T) {
	const raw = "DTSTART:20261221T000000Z\nFREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE"
	prop := v1.PropertyDef{Type: "rrule"}
	in, ok := fieldInput(LangNL, nil, "repeat", prop, "", raw, nil, nil)
	if !ok || in.Value != raw || in.Type != "longtext" || in.Format != "x-rrule" {
		t.Fatalf("rrule input: %+v", in)
	}
	if got := displayValue(LangNL, nil, prop, raw); got != "Elke 2 weken · ma, wo · vanaf 21 dec 2026" {
		t.Errorf("schedule = %q", got)
	}
	const custom = "FREQ=WEEKLY;COUNT=4"
	if got := displayValue(LangNL, nil, prop, custom); got != custom {
		t.Errorf("lost constraints: %q", got)
	}
}
