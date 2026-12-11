package pages

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// This file holds helpers the view lenses (gantt, calendar, dashboard,
// document, page tabs, grid, sankey) share.

// apiPath is the /api/v1 path of the escaped segments, with query q and the
// read's world and as-of.
func viewAPIPath(q url.Values, rd source.Read, segs ...string) string {
	var b strings.Builder
	b.WriteString("/api/v1")
	for _, s := range segs {
		b.WriteString("/")
		b.WriteString(url.PathEscape(s))
	}
	if q == nil {
		q = url.Values{}
	}
	if rd.World != "" {
		q.Set("world", rd.World)
	}
	if rd.AsOf != "" {
		q.Set("as_of", rd.AsOf)
	}
	return source.PathWith(b.String(), q)
}

// halyardPath is the Halyard path of the escaped segments under the
// target's space, with query q. The query keeps the target's world and
// as-of, so a navigation stays in the world the user reads.
func viewPath(t Target, q url.Values, segs ...string) string {
	var b strings.Builder
	if t.Space != "" {
		b.WriteString("/s/")
		b.WriteString(url.PathEscape(t.Space))
	}
	for _, s := range segs {
		b.WriteString("/")
		b.WriteString(url.PathEscape(s))
	}
	if b.Len() == 0 {
		b.WriteString("/")
	}
	if q == nil {
		q = url.Values{}
	}
	if t.Read.World != "" {
		q.Set("world", t.Read.World)
	}
	if t.Read.AsOf != "" {
		q.Set("as_of", t.Read.AsOf)
	}
	return source.PathWith(b.String(), q)
}

// typeClass is the class of a block that shows an entity of type typ; drag
// marks one that offers the reschedule action. The open action of the type
// selects its blocks by these classes.
func viewClass(typ string, drag bool) string {
	if drag {
		return "t:" + typ + ":drag"
	}
	return "t:" + typ
}

// openActions are the navigation actions that open the entity of a block,
// one per class in classes (class to entity type). The block id must be the
// entity's address.
func viewOpenActions(l Lang, t Target, classes map[string]string) []halyard.Action {
	out := make([]halyard.Action, 0, len(classes))
	for i, cls := range slices.Sorted(maps.Keys(classes)) {
		out = append(out, inPanel(halyard.Action{Kind: halyard.KindOpen,
			ID: "open:" + strconv.Itoa(i), Label: T(l, "Open"),
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"class": cls}}},
			To:    viewEntityPattern(t, classes[cls]),
		}))
	}
	return out
}

// entityPathPattern is the path of an entity page of type typ whose id is
// the subject block's id.
func viewEntityPattern(t Target, typ string) string {
	p := viewPath(t, nil, "entity", typ)
	path, query, _ := strings.Cut(p, "?")
	path += "/{id}"
	if query != "" {
		path += "?" + query
	}
	return path
}

// entityAddress is the address rela reads and writes an entity at: id@face
// for a faced entity.
func viewAddress(id, face string) string {
	if face == "" {
		return id
	}
	return id + "@" + face
}

const (
	viewDayLayout = "2006-01-02"
	hoursPerDay   = 24
)

// dayOf reads the day a stored date or date-time falls on: the first ten
// characters as an ISO date. The rest is the time suffix of a date-time.
func viewDay(s string) (day time.Time, suffix string, ok bool) {
	if len(s) < len(viewDayLayout) {
		return time.Time{}, "", false
	}
	d, err := time.Parse(viewDayLayout, s[:len(viewDayLayout)])
	if err != nil {
		return time.Time{}, "", false
	}
	return d, s[len(viewDayLayout):], true
}

// daysBetween is the whole days from a to b.
func viewDaysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / hoursPerDay)
}

// valueString is the text of a stored property value, empty for none.
func viewValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	}
	return valueText(v)
}

// requireConfig returns ErrNotFound for a nil config.
func viewRequireConfig(in Input) error {
	if in.Config == nil {
		return server.ErrNotFound
	}
	return nil
}

// textEntry is an entry@1 block with a text.
func viewText(id, label, text string, fields ...baseline.Field) halyard.Block {
	return halyard.Block{ID: id, Type: baseline.TypeEntryV1, Label: label,
		Props: baseline.EntryV1{Text: text, Fields: fields}.Encode()}
}

// invalid is a refused outcome with one invalid problem.
func viewInvalid(subject, path, detail string) *halyard.Outcome {
	return Refused(halyard.Problem{Code: halyard.CodeInvalid, Subject: subject, Path: path, Detail: detail})
}

// stringValue reads a submitted string value.
func viewString(s *halyard.Submit, name string) string {
	v, _ := s.Values[name].(string)
	return strings.TrimSpace(v)
}

// reschedule moves an entity's date window: it reads the entity again,
// checks that the user may write both dates and that their stored days are
// still the days the page showed (from), and writes the shifted values in
// one patch with rela's version tokens. endProp may be empty for a
// one-date event. The day delta of each end applies to the stored value,
// so a date-time keeps its time of day.
type reschedule struct {
	reads    Reader
	writes   Writer
	plural   string
	address  string
	world    string
	startKey string
	endKey   string
}

func (r reschedule) run(ctx context.Context, subject string,
	fromStart, fromEnd, toStart, toEnd time.Time) (*halyard.Outcome, error) {
	e, err := r.reads.Entity(ctx, r.plural, r.address, source.Read{World: r.world})
	if err != nil {
		return WriteOutcome(langOf(ctx), subject, err)
	}
	if !e.Actions["update"] {
		return Refused(halyard.Problem{Code: halyard.CodeForbidden, Subject: subject, Detail: T(ctx, "You may not change this item.")}), nil
	}
	props := map[string]string{}
	pre := map[string]string{}
	type edge struct {
		key      string
		from, to time.Time
	}
	edges := []edge{{r.startKey, fromStart, toStart}}
	if r.endKey != "" {
		edges = append(edges, edge{r.endKey, fromEnd, toEnd})
	}
	for _, x := range edges {
		if !writable(e, x.key) || viewRedacted(e, x.key) {
			return Refused(halyard.Problem{Code: halyard.CodeForbidden, Subject: subject, Path: "/fields/" + x.key,
				Detail: T(ctx, "You may not change this date.")}), nil
		}
		stored := viewValue(e.Properties[x.key])
		day, suffix, ok := viewDay(stored)
		if !ok {
			return viewInvalid(subject, "/fields/"+x.key, T(ctx, "The stored date could not be read.")), nil
		}
		if !day.Equal(x.from) {
			return Refused(halyard.Problem{Code: halyard.CodeStale, Subject: subject, Path: "/fields/" + x.key,
				Detail: T(ctx, "Changed by someone else.")}), nil
		}
		if x.to.Equal(x.from) {
			continue
		}
		props[x.key] = x.to.Format(viewDayLayout) + suffix
		if e.Versions != nil && e.Versions.Properties[x.key] != "" {
			pre[x.key] = e.Versions.Properties[x.key]
		}
	}
	if len(props) == 0 {
		return &halyard.Outcome{Outcome: halyard.Stored}, nil
	}
	out, err := r.writes.PatchEntity(ctx, r.plural, r.address, source.Patch{
		Properties: props, Preconditions: pre, Read: source.Read{World: r.world},
	})
	if err != nil {
		return WriteOutcome(langOf(ctx), subject, err)
	}
	return Stored(subject, out.Warnings), nil
}

func viewRedacted(e *v1.Entity, name string) bool {
	return e.Redacted != nil && slices.Contains(*e.Redacted, name)
}

// dateInputs are the start and end inputs of a reschedule action.
func viewDateInputs(l Lang, typ string) []formInput {
	return []formInput{
		{Name: "start", Label: T(l, "Start"), Type: typ, Required: true},
		{Name: "end", Label: T(l, "End"), Type: typ, Required: true},
	}
}

// submittedDays reads the start and end days of a reschedule submit.
func viewSubmittedDays(l Lang, s *halyard.Submit) (start, end time.Time, problem *halyard.Outcome) {
	start, _, ok1 := viewDay(viewString(s, "start"))
	end, _, ok2 := viewDay(viewString(s, "end"))
	switch {
	case !ok1:
		return start, end, viewInvalid(s.Subject, "/values/start", T(l, "The start is not a date."))
	case !ok2:
		return start, end, viewInvalid(s.Subject, "/values/end", T(l, "The end is not a date."))
	case end.Before(start):
		return start, end, viewInvalid(s.Subject, "/values/end", T(l, "The end is before the start."))
	}
	return start, end, nil
}

// checkVersions refuses a submit whose preconditions are missing or no
// longer match the rebuilt page.
func viewCheckVersions(p *halyard.Page, a *halyard.Action, s *halyard.Submit) *halyard.Outcome {
	if probs := server.RequirePreconditions(p, a, s); len(probs) > 0 {
		return Refused(probs...)
	}
	if probs := server.CheckPreconditions(p, s); len(probs) > 0 {
		return Refused(probs...)
	}
	return nil
}

// errorf wraps a read error for a page.
func viewErrorf(what string, err error) error {
	return fmt.Errorf("%s: %w", what, ReadError(err))
}

// entityRef is the address of a row rela served: the last segment of its
// _self link (id@face for a faced row), else its id.
func viewEntityRef(e v1.Entity) string {
	self := e.Self
	i := strings.LastIndex(self, "/")
	if i < 0 || i == len(self)-1 {
		return e.ID
	}
	s, err := url.PathUnescape(self[i+1:])
	if err != nil || s == "" {
		return e.ID
	}
	return s
}
