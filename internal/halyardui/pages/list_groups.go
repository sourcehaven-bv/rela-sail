package pages

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// listSection is one group of a grouped list, as the SPA's
// useListGrouping splits it: its rows, heading, tone and the value a row
// added to it starts with.
type listSection struct {
	id, label, tone string
	// prefill is the group property's value for a row added here; empty
	// for a section no single value describes.
	prefill string
	rows    []*v1.Entity
}

// The relative date buckets in section order, as the SPA's BUCKET_ORDER.
var (
	bucketOrder     = []string{"overdue", "today", "tomorrow", "next_7_days", "later", "no_date"}
	weekBucketOrder = []string{"overdue", "today", "tomorrow", "this_week", "next_week", "later", "no_date"}
	bucketDefaults  = map[string]string{
		"overdue": "Overdue", "today": "Today", "tomorrow": "Tomorrow", "next_7_days": "Next 7 days",
		"this_week": "This week", "next_week": "Next week", "later": "Later", "no_date": "No date",
	}
)

// sections splits rows by the list's group_by, as the SPA does:
//   - relative buckets: the buckets in order, empty ones left out;
//   - an enum: one section per declared value in order, empty ones kept
//     unless the read's filters rule the value out, then "(none)";
//   - computed groups: declared order by the row's `_group`, empty ones
//     left out, then "Other";
//   - anything else: one section per distinct value in arrival order.
func (lb *listBuild) sections(now time.Time) []listSection {
	gb := lb.l.cfg.GroupBy
	rows := make([]*v1.Entity, len(lb.res.Data))
	for i := range lb.res.Data {
		rows[i] = &lb.res.Data[i]
	}
	switch {
	case gb.Computed():
		return lb.computedSections(gb, rows)
	case gb.Buckets != nil && (gb.Buckets.Scheme == uiconf.BucketsRelative ||
		gb.Buckets.Scheme == uiconf.BucketsRelativeWeeks):
		return lb.bucketSections(gb, rows, now)
	}
	return lb.valueSections(gb, rows)
}

func (lb *listBuild) computedSections(gb *v1ListGroupBy, rows []*v1.Entity) []listSection {
	var out []listSection
	at := map[string]int{}
	for _, g := range gb.Groups {
		if g.ID == "" {
			continue
		}
		at[g.ID] = len(out)
		out = append(out, listSection{id: "group:" + g.ID, label: orStr(g.Label, g.ID), tone: groupTone(g.ID, g.Color)})
	}
	other := listSection{id: "group:other", label: T(lb.in, "Other"), tone: vocab.ToneNeutral}
	for _, e := range rows {
		if i, ok := at[e.Group]; ok && e.Group != "" {
			out[i].rows = append(out[i].rows, e)
		} else {
			other.rows = append(other.rows, e)
		}
	}
	return appendNonEmpty(dropEmpty(out), other)
}

func (lb *listBuild) bucketSections(gb *v1ListGroupBy, rows []*v1.Entity, now time.Time) []listSection {
	weeks := gb.Buckets.Scheme == uiconf.BucketsRelativeWeeks
	isDate := lb.l.def.Properties[gb.Property].Type == "date"
	by := map[string][]*v1.Entity{}
	for _, e := range rows {
		b := bucketOf(e.Properties[gb.Property], now, isDate, weeks)
		by[b] = append(by[b], e)
	}
	order := bucketOrder
	if weeks {
		order = weekBucketOrder
	}
	var out []listSection
	for _, b := range order {
		if len(by[b]) == 0 {
			continue
		}
		s := listSection{id: "bucket:" + b, label: orStr(gb.Labels[b], T(lb.in, bucketDefaults[b])),
			tone: vocab.ToneNeutral, rows: by[b]}
		if b == "overdue" {
			s.tone = vocab.ToneWarning
		}
		if isDate && (b == "today" || b == "tomorrow") {
			d := now
			if b == "tomorrow" {
				d = now.AddDate(0, 0, 1)
			}
			s.prefill = d.Format(time.DateOnly)
		}
		out = append(out, s)
	}
	return out
}

func (lb *listBuild) valueSections(gb *v1ListGroupBy, rows []*v1.Entity) []listSection {
	l := lb.l
	var out []listSection
	at := map[string]int{}
	overrides := map[string]v1ListGroup{}
	for _, g := range gb.Groups {
		overrides[g.Value] = g
	}
	add := func(key string) int {
		if i, ok := at[key]; ok {
			return i
		}
		g := overrides[key]
		s := listSection{id: "value:" + key, prefill: key, tone: groupTone(key, g.Color),
			label: orStr(g.Label, orStr(lb.vals.Text(l.typ, gb.Property, key), key))}
		if gb.Relation != "" {
			s.label, s.prefill = lb.title(key), ""
		}
		at[key] = len(out)
		out = append(out, s)
		return at[key]
	}
	if gb.Relation == "" {
		choices := l.choicesOf(gb.Property)
		if lb.in.Sail.List(l.id).ListedGroupsOnly && len(choices) > 0 && len(gb.Groups) > 0 {
			var listed []string
			for _, g := range gb.Groups {
				if !slices.Contains(choices, g.Value) {
					listed = nil
					break
				}
				listed = append(listed, g.Value)
			}
			if len(listed) > 0 {
				choices = listed
			}
		}
		for _, v := range choices {
			add(v)
		}
	}
	declared := len(out)
	none := listSection{id: "none", label: T(lb.in, "(none)"), tone: vocab.ToneNeutral}
	for _, e := range rows {
		key := lb.groupValue(e, gb)
		if key == "" {
			none.rows = append(none.rows, e)
			continue
		}
		i := add(key)
		out[i].rows = append(out[i].rows, e)
	}
	kept := out[:0]
	for i, s := range out {
		if len(s.rows) > 0 || (i < declared && lb.l.named.admits(lb.sub.restQuery, gb.Property, strings.TrimPrefix(s.id, "value:"))) {
			kept = append(kept, s)
		}
	}
	return appendNonEmpty(kept, none)
}

// groupValue is the value row e is grouped by: its property's value, or
// the first target of the group relation.
func (lb *listBuild) groupValue(e *v1.Entity, gb *v1ListGroupBy) string {
	if gb.Relation != "" {
		if ids := e.Relations[gb.Relation]; len(ids) > 0 {
			return ids[0]
		}
		return ""
	}
	if e.Group != "" {
		return e.Group
	}
	return strProp(e.Properties[gb.Property])
}

// title is the presentation label of a related item.
func (lb *listBuild) title(id string) string {
	return recordTitle(lb.in, lb.res.Included[id].Title, id)
}

type (
	v1ListGroupBy = uiconf.ListGroupBy
	v1ListGroup   = uiconf.ListGroup
)

func dropEmpty(ss []listSection) []listSection {
	out := ss[:0]
	for _, s := range ss {
		if len(s.rows) > 0 {
			out = append(out, s)
		}
	}
	return out
}

func appendNonEmpty(ss []listSection, s listSection) []listSection {
	if len(s.rows) > 0 {
		ss = append(ss, s)
	}
	return ss
}

// groupTone is the group@1 tone of a section with value and configured
// color color, when the color means a state (valueTone); neutral for
// none.
func groupTone(value, color string) string {
	if colorHue(color) == "" {
		return vocab.ToneNeutral
	}
	return orStr(valueTone(value, colorHue(color)), vocab.ToneNeutral)
}

// filtersAdmit reports whether the read's filters admit value for prop,
// as the SPA's filtersAdmit: only the eq, in and ne forms are read, so an
// unread filter keeps a section.
func filtersAdmit(rq url.Values, prop, value string) bool {
	base := "filter[" + prop + "]"
	split := func(k string) []string {
		var out []string
		for _, v := range rq[k] {
			out = append(out, strings.Split(v, ",")...)
		}
		return out
	}
	eq := append(split(base), split(base+"[eq]")...)
	if len(eq) > 0 && !containsStr(eq, value) {
		return false
	}
	if in := split(base + "[in]"); len(in) > 0 && !containsStr(in, value) {
		return false
	}
	return !containsStr(split(base+"[ne]"), value)
}

func containsStr(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// bucketOf is the relative bucket of a stored date or datetime seen from
// now, by calendar day in now's zone, as the SPA's bucketOf. A date
// property is taken as written; an empty or bad value is no_date.
func bucketOf(v any, now time.Time, isDate, weeks bool) string {
	day, ok := calendarDay(v, now.Location(), isDate)
	if !ok {
		return "no_date"
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	diff := int(day.Sub(today).Hours() / 24)
	switch {
	case diff < 0:
		return "overdue"
	case diff == 0:
		return "today"
	case diff == 1:
		return "tomorrow"
	}
	if weeks {
		untilSunday := 6 - (int(today.Weekday())+6)%7
		switch {
		case diff <= untilSunday:
			return "this_week"
		case diff <= untilSunday+7:
			return "next_week"
		}
		return "later"
	}
	if diff <= 7 {
		return "next_7_days"
	}
	return "later"
}

// calendarDay is the day of v at midnight UTC: a date or naive datetime as
// written, an instant in loc.
func calendarDay(v any, loc *time.Location, isDate bool) (time.Time, bool) {
	s, _ := v.(string)
	if s == "" {
		return time.Time{}, false
	}
	if isDate || len(s) == 10 || (len(s) >= 19 && !strings.ContainsAny(s[19:], "Z+-")) {
		if len(s) < 10 {
			return time.Time{}, false
		}
		d, err := time.Parse(time.DateOnly, s[:10])
		return d, err == nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, false
	}
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
}
