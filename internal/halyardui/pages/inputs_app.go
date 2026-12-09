package pages

import (
	"errors"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
)

// The app input types of halyard-components (vocabulary 18). A date-time
// is edited as a wall-clock time YYYY-MM-DDTHH:MM in the server's zone,
// the zone the views count days in (viewNow); rela stores the instant.

// formZone is the zone of date-time inputs.
func formZone() *time.Location { return viewNow().Location() }

// zoneName names formZone for the reader: the database name, or the
// abbreviation in effect now when the zone is the process's local zone.
func zoneName() string {
	loc := formZone()
	if n := loc.String(); n != "" && n != "Local" {
		return n
	}
	abbr, _ := viewNow().In(loc).Zone()
	return abbr
}

// zoneHelp is the help of a date-time input: the zone its times are in.
func zoneHelp(l Lang) string { return Tf(l, "Times in %s", zoneName()) }

// syncHelp is the help of an external reference input, as the SPA's
// ExternalRefWidget: the system that sets it.
func syncHelp(l Lang, system string) string {
	if system == "" {
		return T(l, "Set by the sync")
	}
	return Tf(l, "Set by the %s sync", system)
}

// localValue is stored date-time s as an input value in formZone. A value
// that is not an RFC 3339 time is kept, so it is not lost; the pattern
// hint and the submit check it.
func localValue(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return s
	}
	return vocab.FormatLocal(t, formZone())
}

// errDateTime is the error of a value that is no date and time.
var errDateTime = errors.New("want a date and time YYYY-MM-DDTHH:MM")

// errNoSuchTime is the error of a time the clocks skip in the zone.
var errNoSuchTime = errors.New("this time does not exist in the time zone")

// parseDateTime reads input value s, a wall-clock time in formZone, as an
// RFC 3339 instant in UTC. A value equal to stored instant prev as shown
// keeps prev; an RFC 3339 value (from a client that sends the stored
// form) is taken as it is.
func parseDateTime(s, prev string) (any, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC().Format(time.RFC3339Nano), nil
	}
	var was time.Time
	if t, err := time.Parse(time.RFC3339Nano, prev); err == nil {
		was = t
	}
	t, err := vocab.ParseLocal(s, formZone(), was)
	switch {
	case errors.Is(err, vocab.ErrGap):
		return nil, errNoSuchTime
	case err != nil:
		return nil, errDateTime
	}
	if t.Equal(was) {
		return prev, nil
	}
	return t.UTC().Format(time.RFC3339Nano), nil
}
