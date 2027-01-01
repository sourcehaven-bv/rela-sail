package pages

import (
	"strconv"
	"time"

	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
)

// Dates show as the SPA shows them (frontend/src/utils/format.ts): a date
// in the medium form of the reader's language ("Dec 1, 2024",
// "1 dec 2024"), a date-time with the time added. The server does not know
// the reader's time zone, so a date-time shows in UTC; its field carries
// the instant as raw, so a client can show it in local time.

var monthsEN = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
var monthsNL = [...]string{"jan", "feb", "mrt", "apr", "mei", "jun", "jul", "aug", "sep", "okt", "nov", "dec"}

// fmtDate is day d in the medium form of language l.
func fmtDate(l Lang, d time.Time) string {
	if l == LangNL {
		return strconv.Itoa(d.Day()) + " " + monthsNL[d.Month()-1] + " " + strconv.Itoa(d.Year())
	}
	return monthsEN[d.Month()-1] + " " + strconv.Itoa(d.Day()) + ", " + strconv.Itoa(d.Year())
}

var weekdaysNL = [...]string{"zo", "ma", "di", "wo", "do", "vr", "za"}

// fmtDayShort is day d as a short weekday, day and month in language l
// ("Mon 2 Jan", "ma 2 jan").
func fmtDayShort(l Lang, d time.Time) string {
	if l == LangNL {
		return weekdaysNL[d.Weekday()] + " " + strconv.Itoa(d.Day()) + " " + monthsNL[d.Month()-1]
	}
	return d.Format("Mon 2 Jan")
}

// fmtInstant is t, in UTC, as a medium date and a short time in language l.
func fmtInstant(l Lang, t time.Time) string {
	return fmtWall(l, t.UTC()) + " UTC"
}

// fmtWall is wall-clock time w as a medium date and a short time.
func fmtWall(l Lang, w time.Time) string {
	if l == LangNL {
		return fmtDate(l, w) + ", " + w.Format("15:04")
	}
	return fmtDate(l, w) + ", " + w.Format("3:04 PM")
}

// dateValue reads s as an ISO date or an RFC 3339 date-time. It returns
// the field kind, the raw value in the protocol's fixed form and the
// text in language l; ok is false when s is neither.
func dateValue(l Lang, s string) (kind, raw, shown string, ok bool) {
	if len(s) == len(time.DateOnly) {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return "", "", "", false
		}
		return baseline.FieldKindDate, s, fmtDate(l, d), true
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		// A date-time without a zone is a wall-clock time: shown as it
		// is, with no instant to carry.
		for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
			if w, err := time.Parse(layout, s); err == nil {
				return "", "", fmtWall(l, w), true
			}
		}
		return "", "", "", false
	}
	return baseline.FieldKindInstant, t.UTC().Format(time.RFC3339Nano), fmtInstant(l, t), true
}

// isDateType reports whether a property of type typ holds a date or a
// date-time.
func isDateType(typ string) bool {
	return typ == "date" || typ == "datetime"
}

// YAML imports may encode a calendar date as a midnight timestamp.
// A date is a civil day in its source zone. Never shift it to the viewer's zone.
func calendarValue(typ, value string) string {
	if typ == "date" && len(value) > len(time.DateOnly) {
		if day, err := time.Parse(time.RFC3339Nano, value); err == nil {
			return day.Format(time.DateOnly)
		}
	}
	return value
}

// typedField is a field with label label and stored value s: a date or
// instant field with its raw value when s is one, else text.
func typedField(l Lang, key, label, s string) baseline.Field {
	f := baseline.Field{Field: key, Label: label, Value: s}
	if kind, raw, shown, ok := dateValue(l, s); ok {
		f.Kind, f.Raw, f.Value = kind, raw, shown
		if kind == "" {
			f.Raw = ""
		}
	}
	return f
}

// withRaw is f with the raw value of values when they are one date or
// date-time of a property of type typ, so a client can format it.
func withRaw(l Lang, f baseline.Field, typ string, values []string) baseline.Field {
	if len(values) != 1 || !isDateType(typ) {
		return f
	}
	if kind, raw, _, ok := dateValue(l, calendarValue(typ, values[0])); ok && kind != "" {
		f.Kind, f.Raw = kind, raw
	}
	return f
}

// shownDate is s formatted when it is a date or date-time, else s.
func shownDate(l Lang, s string) string {
	if _, _, shown, ok := dateValue(l, s); ok {
		return shown
	}
	return s
}
