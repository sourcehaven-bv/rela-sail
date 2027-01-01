package pages

import (
	"testing"

	"github.com/sourcehaven-bv/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

func TestDateValue(t *testing.T) {
	for _, tc := range []struct {
		l                Lang
		in               string
		kind, raw, shown string
		ok               bool
	}{
		{LangEN, "2024-12-01", baseline.FieldKindDate, "2024-12-01", "Dec 1, 2024", true},
		{LangNL, "2024-12-01", baseline.FieldKindDate, "2024-12-01", "1 dec 2024", true},
		{LangNL, "2024-03-05T14:30:00+01:00", baseline.FieldKindInstant, "2024-03-05T13:30:00Z", "5 mrt 2024, 13:30 UTC", true},
		{LangEN, "2024-03-05T13:30:00Z", baseline.FieldKindInstant, "2024-03-05T13:30:00Z", "Mar 5, 2024, 1:30 PM UTC", true},
		{LangNL, "2024-03-05T14:30", "", "", "5 mrt 2024, 14:30", true},
		{LangEN, "in_gesprek", "", "", "", false},
		{LangEN, "2024-13-01", "", "", "", false},
	} {
		kind, raw, shown, ok := dateValue(tc.l, tc.in)
		if kind != tc.kind || raw != tc.raw || shown != tc.shown || ok != tc.ok {
			t.Errorf("dateValue(%s, %q) = %q %q %q %v", tc.l, tc.in, kind, raw, shown, ok)
		}
	}
}

func TestWithRaw(t *testing.T) {
	f := withRaw(LangEN, baseline.Field{Value: "shown"}, "datetime", []string{"2024-03-05T14:30:00+01:00"})
	if f.Value != "shown" || f.Kind != baseline.FieldKindInstant || f.Raw != "2024-03-05T13:30:00Z" {
		t.Errorf("instant = %+v", f)
	}
	for _, tc := range []struct {
		typ    string
		values []string
	}{
		{"string", []string{"2024-03-05"}},
		{"datetime", []string{"2024-03-05T14:30"}},
		{"date", []string{"2024-03-05", "2024-03-06"}},
	} {
		if f := withRaw(LangEN, baseline.Field{}, tc.typ, tc.values); f.Kind != "" || f.Raw != "" {
			t.Errorf("withRaw(%s, %v) = %+v", tc.typ, tc.values, f)
		}
	}
}

func TestValuesFieldFormats(t *testing.T) {
	schema := &v1.Schema{Entities: map[string]v1.EntityType{"lead": {Properties: map[string]v1.PropertyDef{
		"vervaldatum": {Type: "date"},
		"status":      {Type: "string", Values: []string{"in_gesprek"}, Labels: map[string]string{"in_gesprek": "In gesprek"}},
		"code":        {Type: "string"},
	}}}}
	vals := NewValues(schema, nil, LangNL)
	f := vals.Field("lead", "vervaldatum", "Vervaldatum", "2024-12-01", nil)
	if f.Value != "1 dec 2024" || f.Kind != baseline.FieldKindDate || f.Raw != "2024-12-01" {
		t.Errorf("date field = %+v", f)
	}
	if f := vals.Field("lead", "status", "Status", "in_gesprek", nil); f.Value != "In gesprek" || f.Kind != "" {
		t.Errorf("enum field = %+v", f)
	}
	if f := vals.Field("lead", "code", "Code", "2024-12-01", nil); f.Value != "2024-12-01" || f.Kind != "" {
		t.Errorf("text field = %+v", f)
	}
	if got := displayValue(LangEN, schema, schema.Entities["lead"].Properties["vervaldatum"], "2024-12-01"); got != "Dec 1, 2024" {
		t.Errorf("displayValue = %q", got)
	}
}

func TestCalendarValuePreservesLocalDay(t *testing.T) {
	for _, stamp := range []string{"2027-01-02T00:00:00Z", "2027-01-02T00:00:00+09:00", "2027-01-02T23:00:00-07:00"} {
		if calendarValue("date", stamp) != "2027-01-02" || calendarValue("datetime", stamp) != stamp {
			t.Errorf("wrong calendar conversion for %q", stamp)
		}
		f := withRaw(LangEN, baseline.Field{}, "date", []string{stamp})
		if f.Kind != baseline.FieldKindDate || f.Raw != "2027-01-02" {
			t.Errorf("wrong raw field: %+v", f)
		}
	}
}
