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

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// The calendar page (S8) draws a calendar@1: one record@1 per entity of each
// source whose date falls in the period. Each source is read through the
// list endpoint with a date window, its `where:` clauses and the user's
// search, as the SPA reads it. The query holds `view` (month, week, day),
// `anchor` (a date in the period), `q` and `hide` (source numbers to leave
// out). A drag moves an event by whole days.

const (
	calendarPerPage = 100
	// calendarMaxPages caps the pages read per source: 500 events.
	calendarMaxPages = 5
	calendarMaxSpan  = 31
)

// calendarEvent is what a reschedule needs of a drawn event.
type calendarEvent struct {
	typ, address     string
	dateKey, endKey  string
	startDay, endDay time.Time
}

type compactCalendarKey struct{}

// WithCompactCalendar prefers a week on small screens when opening a calendar.
func WithCompactCalendar(ctx context.Context) context.Context {
	return context.WithValue(ctx, compactCalendarKey{}, true)
}

// viewNow is the clock of the views' default anchors; tests replace it.
var viewNow = time.Now

// viewToday is today's date at midnight UTC, as the views carry days. The
// day is the one in viewNow's zone, the server's local zone, as the
// list's relative groups (Overdue, Today, Tomorrow) see it.
func viewToday() time.Time {
	n := viewNow()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func buildCalendar(ctx context.Context, in Input) (Built, error) {
	if err := viewRequireConfig(in); err != nil {
		return Built{}, err
	}
	id := in.Args["id"]
	cfg, ok := in.Config.Calendars[id]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	title, _ := titled(in.Config.Calendars, id)
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	q := in.Target.Query
	view := q.Get("view")
	if view != vocab.CalendarV1ViewMonth && view != vocab.CalendarV1ViewWeek && view != vocab.CalendarV1ViewDay {
		view = cfg.DefaultView
		if ctx.Value(compactCalendarKey{}) == true && (view == "" || view == vocab.CalendarV1ViewMonth) {
			view = vocab.CalendarV1ViewWeek
		}
		if view == "" {
			view = vocab.CalendarV1ViewMonth
		}
	}
	anchor, _, ok := viewDay(q.Get("anchor"))
	if !ok {
		anchor = viewToday()
	}
	from, to := calendarWindow(view, anchor, cfg.WeekStart)
	search := q.Get("q")
	hidden := map[int]bool{}
	for _, h := range q["hide"] {
		if n, err := strconv.Atoi(h); err == nil {
			hidden[n] = true
		}
	}

	p := &halyard.Page{Title: title, Lens: vocab.TypeCalendarV1, Blocks: []halyard.Block{},
		Props: vocab.CalendarV1{View: view, Anchor: anchor.Format(viewDayLayout), Footer: cfg.Footer}.Encode()}
	d := calendarDraw{vals: newValuesIn(schema, in), in: in, cfg: cfg, page: p, from: from, to: to, search: search,
		events: map[string]calendarEvent{}, classes: map[string]string{}, seen: map[string]bool{}}
	for i, src := range cfg.Sources {
		def, ok := schema.Entities[src.EntityType]
		if hidden[i] || !ok || def.Plural == "" {
			continue
		}
		if err := d.source(ctx, i, src, def); err != nil {
			return Built{}, err
		}
	}
	events, classes, live, dragging := d.events, d.classes, d.live, d.dragging
	p.Actions = calendarActions(langOf(ctx), in.Target, id, cfg, view, anchor, search, q["hide"])
	for i := range p.Actions {
		if p.Actions[i].ID == "new" {
			describeCreate(&p.Actions[i], in, cfg.CreateForm, "")
		}
	}
	p.Actions = append(p.Actions, viewOpenActions(langOf(ctx), in.Target, classes)...)
	if dragging {
		p.Actions = append(p.Actions, withForm(halyard.Action{
			ID: actionReschedule, Label: T(ctx, "Reschedule"), Help: T(ctx, "Move the event to other days"),
			Scope: halyard.Scope{Level: halyard.LevelGesture, Gesture: halyard.GestureDrag,
				Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}},
			Touches: []string{"start", "end"}, Kind: halyard.KindSubmit, Optimistic: vocab.OptimisticSpan,
			Props: map[string]any{"drag": vocab.Drag{Axis: "time", Mode: vocab.DragModeMove}.Encode()},
		}, viewDateInputs(langOf(ctx), "text")...))
	}
	p.Classes = map[string]halyard.Class{}
	for cls := range classes {
		c := halyard.Class{}
		if strings.HasSuffix(cls, ":drag") {
			c.Actions = []string{actionReschedule}
		}
		p.Classes[cls] = c
	}
	leadText(p, "lead:header", T(ctx, "About"), cfg.Header)
	sub := calendarSubmit{in: in, schema: schema, events: events, page: p}
	return Built{Page: withPanel(p, in.Target), Live: live, Submit: sub.submit}, nil
}

// calendarDraw collects the bars of a calendar page, source by source.
type calendarDraw struct {
	vals     Values
	in       Input
	cfg      uiconf.Calendar
	page     *halyard.Page
	from, to time.Time
	search   string
	events   map[string]calendarEvent
	classes  map[string]string
	seen     map[string]bool
	live     []uihost.LiveSub
	dragging bool
}

// source reads source i and adds a bar per row with a valid date. A row
// another source drew already is skipped, because block ids are unique.
func (d *calendarDraw) source(ctx context.Context, i int, src uiconf.CalendarSource, def v1.EntityType) error {
	p := d.page
	params, skip := calendarParams(src, def, d.from, d.to, d.search)
	if skip != "" {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "source_skipped", Detail: sourceLabel(src) + ": " + skip})
		return nil
	}
	if calendarHasRelationFields(d.cfg) {
		params.Set("include", "*")
	}
	rows, included, subs, more, err := calendarRows(ctx, d.in, def.Plural, params, i)
	if err != nil {
		return viewErrorf("calendar source", err)
	}
	d.live = append(d.live, subs...)
	if more {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "truncated",
			Detail: sourceLabel(src) + ": more events than one page shows; some are left out."})
	}
	color := calendarSwatches(d.cfg)[i]
	for _, row := range rows {
		address := viewEntityRef(row)
		b, ev, ok := calendarBar(langOf(ctx), row, src, color, d.cfg, def, address, d.vals, included)
		if d.seen[address] || !ok {
			continue
		}
		d.seen[address] = true
		drag := d.in.Target.Read.AsOf == "" && row.Actions["update"]
		b.Class = viewClass(row.Type, drag)
		d.classes[b.Class] = row.Type
		if drag {
			d.events[address] = ev
			d.dragging = true
		}
		p.Blocks = append(p.Blocks, b)
	}
	return nil
}

func sourceLabel(src uiconf.CalendarSource) string {
	if src.Label != "" {
		return src.Label
	}
	return src.EntityType
}

// calendarWindow is the half-open period [from, to) a view shows: the whole
// weeks of the anchor's month, the anchor's week, or the anchor's day.
func calendarWindow(view string, anchor time.Time, weekStart string) (from, to time.Time) {
	startOfWeek := func(d time.Time) time.Time {
		first := time.Monday
		if weekStart == "sunday" {
			first = time.Sunday
		}
		back := (int(d.Weekday()) - int(first) + 7) % 7
		return d.AddDate(0, 0, -back)
	}
	switch view {
	case vocab.CalendarV1ViewDay:
		return anchor, anchor.AddDate(0, 0, 1)
	case vocab.CalendarV1ViewWeek:
		from = startOfWeek(anchor)
		return from, from.AddDate(0, 0, daysPerWeek)
	}
	first := time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	from = startOfWeek(first)
	to = startOfWeek(last).AddDate(0, 0, daysPerWeek)
	return from, to
}

// calendarParams are the list query of one source: the date window, padded
// by max_span for a source with an end date, the `where:` clauses and the
// user's search. A clause the parser cannot split skips the source rather
// than widen it.
func calendarParams(src uiconf.CalendarSource, def v1.EntityType, from, to time.Time,
	search string) (params url.Values, skip string) {
	pad := 0
	if src.EndDate != "" {
		pad = src.MaxSpan
		if pad <= 0 {
			pad = calendarMaxSpan
		}
	}
	params = url.Values{}
	params.Set("per_page", strconv.Itoa(calendarPerPage))
	if search != "" {
		params.Set("q", search)
	}
	gte, lt := from.AddDate(0, 0, -pad).Format(viewDayLayout), to.Format(viewDayLayout)
	if def.Properties[src.Date].Type == "datetime" {
		gte, lt = from.AddDate(0, 0, -pad).Format(time.RFC3339), to.Format(time.RFC3339)
	}
	params.Set("filter["+src.Date+"][gte]", gte)
	params.Set("filter["+src.Date+"][lt]", lt)
	for _, clause := range src.Where {
		prop, op, value, ok := parseWhere(clause)
		if !ok {
			return nil, fmt.Sprintf("the clause %q could not be read", clause)
		}
		params.Set("filter["+prop+"]["+op+"]", value)
	}
	return params, ""
}

// whereOperators are the operators of a `where:` clause, longest first, and
// the list filter operator each maps to (as the SPA's parseWhereClause).
var whereOperators = []struct{ op, api string }{
	{">=", "gte"}, {"<=", "lte"}, {"!=", "ne"}, {"==", "eq"}, {">", "gt"}, {"<", "lt"}, {"=", "eq"}, {"~", "contains"},
}

func parseWhere(clause string) (prop, op, value string, ok bool) {
	c := strings.TrimSpace(clause)
	if strings.Contains(c, "=~") {
		return "", "", "", false
	}
	for _, w := range whereOperators {
		i := strings.Index(c, w.op)
		if i <= 0 {
			continue
		}
		prop = strings.TrimSpace(c[:i])
		if prop == "" {
			return "", "", "", false
		}
		return prop, w.api, strings.TrimSpace(c[i+len(w.op):]), true
	}
	return "", "", "", false
}

// listWithIncluded is a list answer with the entities `include` embeds.
type listWithIncluded struct {
	v1.ListResponse
	Included map[string]v1.Entity `json:"included"`
}

// calendarHasRelationFields reports whether an event shows a relation field,
// whose targets' titles need `include`, as the SPA reads them.
func calendarHasRelationFields(cfg uiconf.Calendar) bool {
	return slices.ContainsFunc(cfg.Event.Fields, func(f uiconf.KanbanCardField) bool {
		return f.Relation != "" && f.Display != "count"
	})
}

// calendarRows reads up to calendarMaxPages pages of one source, the
// entities rela included with them, and the live subscription of each page
// it read.
func calendarRows(ctx context.Context, in Input, plural string, params url.Values,
	src int) (rows []v1.Entity, included map[string]v1.Entity, subs []uihost.LiveSub, more bool, err error) {
	included = map[string]v1.Entity{}
	for page := 1; page <= calendarMaxPages; page++ {
		q := maps.Clone(params)
		q.Set("page", strconv.Itoa(page))
		path := viewAPIPath(q, in.Target.Read, plural)
		var res listWithIncluded
		if err := in.API.Do(ctx, "GET", path, nil, &res); err != nil {
			return nil, nil, nil, false, err
		}
		rows = append(rows, res.Data...)
		maps.Copy(included, res.Included)
		// The live path leaves out q: rela refuses a live search, because
		// its hits are capped before the gate.
		lq := maps.Clone(q)
		lq.Del("q")
		subs = append(subs, uihost.LiveSub{Key: fmt.Sprintf("src%d:%d", src, page), Path: viewAPIPath(lq, in.Target.Read, plural)})
		if !res.Meta.HasMore {
			return rows, included, subs, false, nil
		}
	}
	return rows, included, subs, true, nil
}

// calendarBar draws one row of a source as a bar; color is the source's
// recognition color, or nil.
func calendarBar(l Lang, row v1.Entity, src uiconf.CalendarSource, color *vocab.Swatch, cfg uiconf.Calendar,
	def v1.EntityType, address string, vals Values,
	included map[string]v1.Entity) (halyard.Block, calendarEvent, bool) {
	start := calendarValue(def.Properties[src.Date].Type, viewValue(row.Properties[src.Date]))
	end := start
	if src.EndDate != "" {
		if e := calendarValue(def.Properties[src.EndDate].Type, viewValue(row.Properties[src.EndDate])); e != "" {
			end = e
		}
	}
	span := vocab.Span{Start: start, End: end, Progress: -1}
	if _, err := span.Period(); err != nil {
		return halyard.Block{}, calendarEvent{}, false
	}
	label := row.Title
	if src.Summary != "" {
		if s := viewValue(row.Properties[src.Summary]); s != "" {
			label = s
		}
	}
	label = recordTitle(l, label, row.ID)
	when := shownDate(l, start)
	if end != start {
		when = Tf(l, "%s to %s", when, shownDate(l, end))
	}
	whenLabel := T(l, "Dates")
	if def.Properties[src.Date].Type == "datetime" {
		whenLabel = T(l, "Time")
	}
	// The configured event fields come first, as on the SPA's event card
	// (the kind tag, then "Feature: ..."); the source and dates follow.
	var fields []baseline.Field
	var lk FieldLook
	for _, f := range cfg.Event.Fields {
		if f.Relation != "" {
			if text := calendarRelationText(l, row, f, vals.schema, included); text != "" {
				fields = append(fields,
					baseline.Field{Field: f.Relation, Label: orStr(f.Label, relationLabel(vals.schema, f)), Value: text})
			}
			continue
		}
		if f.Property == "" {
			continue
		}
		if viewValue(row.Properties[f.Property]) == "" {
			continue
		}
		name := f.Label
		if name == "" {
			name = propLabel(def.Properties[f.Property], f.Property)
		}
		fields = append(fields, vals.Field(row.Type, f.Property, name, row.Properties[f.Property], &lk))
	}
	fields = append(fields, baseline.Field{Field: "_source", Label: T(l, "Source"), Value: sourceLabel(src)},
		baseline.Field{Label: whenLabel, Value: when})
	if color != nil {
		lk.Looks = append(lk.Looks, vocab.ColorLook("_source", *color))
	}
	if src.Description != "" {
		if d := viewValue(row.Properties[src.Description]); d != "" {
			fields = append(fields, baseline.Field{Label: T(l, "Description"), Value: d})
		}
	}
	r := rec{Key: row.ID, Span: &span, Color: color, Fields: fields}
	r.look(lk)
	b := r.block(address, label)
	b.V = map[string]string{"start": start, "end": end}
	sd, _, _ := viewDay(start)
	ed, _, _ := viewDay(end)
	ev := calendarEvent{typ: row.Type, address: address, dateKey: src.Date, startDay: sd, endDay: ed}
	if src.EndDate != "" && viewValue(row.Properties[src.EndDate]) != "" {
		ev.endKey = src.EndDate
	}
	return b, ev, true
}

// calendarSwatches is the recognition color of each source of cfg, by
// index (sourceSwatches).
func calendarSwatches(cfg uiconf.Calendar) []*vocab.Swatch {
	colors := make([]string, len(cfg.Sources))
	for i, s := range cfg.Sources {
		colors[i] = s.Color
	}
	return sourceSwatches(colors)
}

func calendarActions(l Lang, t Target, id string, cfg uiconf.Calendar, view string, anchor time.Time,
	search string, hide []string) []halyard.Action {
	keep := func(v string, a time.Time) url.Values {
		q := url.Values{"view": {v}, "anchor": {a.Format(viewDayLayout)}}
		if search != "" {
			q.Set("q", search)
		}
		for _, h := range hide {
			q.Add("hide", h)
		}
		return q
	}
	var step func(time.Time, int) time.Time
	switch view {
	case vocab.CalendarV1ViewDay:
		step = func(d time.Time, n int) time.Time { return d.AddDate(0, 0, n) }
	case vocab.CalendarV1ViewWeek:
		step = func(d time.Time, n int) time.Time { return d.AddDate(0, 0, daysPerWeek*n) }
	default:
		step = func(d time.Time, n int) time.Time {
			return time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
		}
	}
	sources := make([]choice, 0, len(cfg.Sources))
	colors := map[string]any{}
	swatches := calendarSwatches(cfg)
	for i, s := range cfg.Sources {
		sources = append(sources, choice{Value: strconv.Itoa(i), Label: sourceLabel(s)})
		if sw := swatches[i]; sw != nil {
			colors[strconv.Itoa(i)] = sw.Encode()
		}
	}
	hideValue := hide
	if hideValue == nil {
		hideValue = []string{}
	}
	page := halyard.Scope{Level: halyard.LevelPage}
	today := viewToday()
	// Two query forms, as the SPA has two controls: the period (view,
	// date, search), which keeps the hidden sources, and the source chips,
	// which keep the period. Each form's `to` carries the other's keys.
	hideQ := url.Values{}
	for _, h := range hide {
		hideQ.Add("hide", h)
	}
	periodQ := url.Values{"view": {view}, "anchor": {anchor.Format(viewDayLayout)}}
	if search != "" {
		periodQ.Set("q", search)
	}
	out := []halyard.Action{
		withForm(halyard.Action{Kind: halyard.KindOpen, ID: "period", Label: T(l, "Period"), Scope: page, To: viewPath(t, hideQ, "calendar", id)},
			formInput{Name: "view", Label: T(l, "View"), Type: "choice", Value: view, Choices: []choice{
				{Value: vocab.CalendarV1ViewMonth, Label: T(l, "Month")}, {Value: vocab.CalendarV1ViewWeek, Label: T(l, "Week")},
				{Value: vocab.CalendarV1ViewDay, Label: T(l, "Day")}}},
			formInput{Name: "anchor", Label: T(l, "Date"), Type: "date", Value: anchor.Format(viewDayLayout)},
			formInput{Name: "q", Label: T(l, "Search"), Type: "text", Value: search},
		),
		{Kind: halyard.KindOpen, ID: "prev", Label: T(l, "Previous"), Key: "[", Scope: page, To: viewPath(t, keep(view, step(anchor, -1)), "calendar", id)},
		{Kind: halyard.KindOpen, ID: "today", Label: T(l, "Today"), Key: "t", Scope: page, To: viewPath(t, keep(view, today), "calendar", id)},
		{Kind: halyard.KindOpen, ID: "next", Label: T(l, "Next"), Key: "]", Scope: page, To: viewPath(t, keep(view, step(anchor, 1)), "calendar", id)},
	}
	if len(sources) > 1 {
		out = append(out, withForm(halyard.Action{Kind: halyard.KindOpen, ID: "sources", Label: T(l, "Sources"), Scope: page, To: viewPath(t, periodQ, "calendar", id)},
			formInput{Name: "hide", Label: T(l, "Hide sources"), Type: "multichoice", Value: hideValue, Choices: sources}))
		// The color of each source by choice value, the color its bars
		// carry, so a client can draw the choices as colored chips. The
		// choices have no color of their own in core.
		if len(colors) > 0 {
			src := &out[len(out)-1]
			src.Props["choiceColors"] = map[string]any{"hide": colors}
		}
	}
	if cfg.CreateForm != "" {
		out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "new", Label: T(l, "New"), Weight: "main", Scope: page,
			To: viewPath(t, nil, "form", cfg.CreateForm)})
	}
	return out
}

// calendarSubmit performs the reschedule action of one built calendar page.
type calendarSubmit struct {
	in     Input
	schema *v1.Schema
	events map[string]calendarEvent
	page   *halyard.Page
}

func (cs calendarSubmit) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	ev, ok := cs.events[s.Subject]
	if a.ID != actionReschedule || !ok {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject, Detail: T(ctx, "This action is not available.")}), nil
	}
	if out := viewCheckVersions(cs.page, a, s); out != nil {
		return out, nil
	}
	start, end, bad := viewSubmittedDays(langOf(ctx), s)
	if bad != nil {
		return bad, nil
	}
	def := cs.schema.Entities[ev.typ]
	r := reschedule{reads: cs.in.Reads, writes: cs.in.Writes, plural: def.Plural, address: ev.address,
		world: cs.in.Target.Read.World, startKey: ev.dateKey, endKey: ev.endKey}
	return r.run(ctx, s.Subject, ev.startDay, ev.endDay, start, end)
}

func cardRelationKey(f uiconf.KanbanCardField, schema *v1.Schema) string {
	key := f.Relation
	if f.Direction.IsIncoming() {
		key = f.Relation + "_inverse"
		if rt, ok := schema.Relations[f.Relation]; ok && rt.Inverse != nil && rt.Inverse.ID != "" {
			key = rt.Inverse.ID
		}
	}
	return key
}

// calendarRelationText is the titles of a relation field's targets, joined,
// as the SPA shows them. Outgoing edges are keyed by the relation, incoming
// edges by its inverse (else `<relation>_inverse`). A `display: count` field
// shows the number of targets. A target rela did not include shows its id;
// rela leaves hidden targets out of `relations`.
func calendarRelationText(lang Lang, row v1.Entity, f uiconf.KanbanCardField, schema *v1.Schema,
	included map[string]v1.Entity) string {
	ids := row.Relations[cardRelationKey(f, schema)]
	if f.Display == "count" {
		if len(ids) == 0 {
			return ""
		}
		return strconv.Itoa(len(ids))
	}
	titles := make([]string, 0, len(ids))
	for _, id := range ids {
		titles = append(titles, recordTitle(lang, included[id].Title, id))
	}
	return strings.Join(titles, ", ")
}
