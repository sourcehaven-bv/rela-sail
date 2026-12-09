package pages

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// The gantt page (S7) draws GET /api/v1/_gantts/{id} as a timeline@1: one
// record@1 per node, and a group@1 per node with children, whose span is the
// node's rolled-up span from rela. The query form sets the depth shown and
// a search; a block action drills into a node (?root=). A drag on a bar
// moves its planned window.

const (
	ganttDefaultDepth = 2
	ganttMaxDepth     = 10
	actionReschedule  = "reschedule"
)

// ganttNodeInfo is what a reschedule needs of a drawn node.
type ganttNodeInfo struct {
	typ, address string
	start, end   time.Time
}

func buildGantt(ctx context.Context, in Input) (Built, error) {
	if err := viewRequireConfig(in); err != nil {
		return Built{}, err
	}
	id := in.Args["id"]
	cfg, ok := in.Config.Gantts[id]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	title, _ := titled(in.Config.Gantts, id)
	q := in.Target.Query
	root, search := q.Get("root"), q.Get("q")
	depth := ganttDepth(q.Get("depth"), cfg)
	per := ganttPeriodOf(q)

	rq := url.Values{}
	if root != "" {
		rq.Set("root", root)
	}
	if search != "" {
		rq.Set("q", search)
	}
	livePath := viewAPIPath(rq, in.Target.Read, "_gantts", id)
	var res v1.GanttResponse
	if err := in.API.Do(ctx, "GET", livePath, nil, &res); err != nil {
		return Built{}, viewErrorf("gantt", err)
	}
	var schema *v1.Schema
	if in.Target.Read.AsOf == "" {
		s, err := in.Reads.Schema(ctx)
		if err != nil {
			return Built{}, ReadError(err)
		}
		schema = s
	}

	g := ganttBuilder{lang: in.Lang, vals: NewValues(schema, in.Config, in.Lang), cfg: cfg, schema: schema, depth: depth, nodes: map[string]ganttNodeInfo{},
		swatches: ganttSwatches(cfg), classes: map[string]string{}, period: per,
		page: &halyard.Page{Title: title, Lens: vocab.TypeTimelineV1, Blocks: []halyard.Block{},
			Props: vocab.TimelineV1{Footer: joinMarkdown(cfg.Footer, ganttLegend(in.Lang))}.Encode()}}
	for _, n := range res.Roots {
		g.node(n, "", 1)
	}
	p := g.page
	if res.Truncated {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "truncated",
			Detail: T(ctx, "The chart holds more items than one answer carries. Drill into a node to see the rest.")})
	}
	if len(p.Blocks) == 0 {
		p.Blocks = append(p.Blocks, viewText("empty", T(ctx, "No items"), T(ctx, "Nothing to show on this timeline.")))
	}
	leadText(p, "lead:header", T(ctx, "About"), cfg.Header)
	p.Actions = append(p.Actions, g.pageActions(in.Target, id, root, search, depth)...)
	p.Actions = append(p.Actions, ganttPeriodActions(langOf(ctx), in.Target, id, root, search, depth, per)...)
	p.Actions = append(p.Actions, viewOpenActions(langOf(ctx), in.Target, g.classes)...)
	p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen,
		ID: "drill", Label: T(ctx, "Drill in"), Help: T(ctx, "Show this item and what it contains"),
		Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}},
		To:    ganttDrillPattern(in.Target, id, depth),
	})
	if g.dragging {
		p.Actions = append(p.Actions, dragActions(langOf(ctx))...)
	}
	if len(g.classes) > 0 {
		p.Classes = map[string]halyard.Class{}
		for cls := range g.classes {
			c := halyard.Class{}
			if len(cls) > 5 && cls[len(cls)-5:] == ":drag" {
				c.Actions = rescheduleIDs()
			}
			p.Classes[cls] = c
		}
	}
	sub := ganttSubmit{in: in, schema: schema, cfg: cfg, nodes: g.nodes, page: p}
	return Built{
		Page:   withPanel(p, in.Target),
		Live:   []uihost.LiveSub{{Key: "gantt", Path: livePath}},
		Submit: sub.submit,
	}, nil
}

// ganttLegend explains the bars in the terms this page draws: a group's
// bar as the window of what it holds, and the warning tone for work
// outside its planned window or past its committed date. It names no
// colors: the client picks the color of each type (vocabulary 2.1), and
// each bar names its type in a field.
func ganttLegend(l Lang) string {
	parts := []string{T(l, "group bar: window of the work it holds"),
		T(l, "warning: outside the planned window or past the committed date")}
	return Tf(l, "**Legend:** %s", strings.Join(parts, " · "))
}

// ganttSwatches is the recognition color of each source type of cfg, in
// name order (sourceSwatches).
func ganttSwatches(cfg uiconf.Gantt) map[string]*vocab.Swatch {
	types := slices.Sorted(maps.Keys(cfg.Sources))
	colors := make([]string, len(types))
	for i, typ := range types {
		colors[i] = cfg.Sources[typ].Color
	}
	sw := sourceSwatches(colors)
	out := make(map[string]*vocab.Swatch, len(types))
	for i, typ := range types {
		out[typ] = sw[i]
	}
	return out
}

// ganttTypeLabel is the display name of entity type typ.
func ganttTypeLabel(schema *v1.Schema, typ string) string {
	if schema != nil {
		if def, ok := schema.Entities[typ]; ok && def.Label != "" {
			return def.Label
		}
	}
	return typ
}

// The scales of the gantt's period control. ganttScaleAll shows every
// node; the others show the nodes whose window overlaps the anchor's
// quarter, month or week.
const (
	ganttScaleAll     = "all"
	ganttScaleQuarter = "quarter"
	ganttScaleMonth   = "month"
	ganttScaleWeek    = "week"
)

// ganttPeriod is the period the reader picked: a scale and an anchor day.
type ganttPeriod struct {
	scale    string
	anchor   time.Time
	from, to time.Time // the half-open window; zero for ganttScaleAll
}

// ganttPeriodOf reads the `view` and `anchor` query keys. A missing or
// unknown scale is ganttScaleAll; a missing anchor is today.
func ganttPeriodOf(q url.Values) ganttPeriod {
	per := ganttPeriod{scale: q.Get("view")}
	a, _, ok := viewDay(q.Get("anchor"))
	if !ok {
		a = viewToday()
	}
	per.anchor = a
	switch per.scale {
	case ganttScaleQuarter:
		per.from = time.Date(a.Year(), a.Month()-(a.Month()-1)%3, 1, 0, 0, 0, 0, time.UTC)
		per.to = per.from.AddDate(0, 3, 0)
	case ganttScaleMonth:
		per.from = time.Date(a.Year(), a.Month(), 1, 0, 0, 0, 0, time.UTC)
		per.to = per.from.AddDate(0, 1, 0)
	case ganttScaleWeek:
		per.from = a.AddDate(0, 0, -((int(a.Weekday()) + 6) % 7))
		per.to = per.from.AddDate(0, 0, daysPerWeek)
	default:
		per.scale = ganttScaleAll
	}
	return per
}

// step is the anchor n periods away: the first day of that period.
func (per ganttPeriod) step(n int) time.Time {
	switch per.scale {
	case ganttScaleQuarter:
		return per.from.AddDate(0, 3*n, 0)
	case ganttScaleMonth:
		return per.from.AddDate(0, n, 0)
	}
	return per.from.AddDate(0, 0, daysPerWeek*n)
}

// shows reports whether node n is in the period: every node when the
// scale is ganttScaleAll or n has no dates, else when its planned or
// rolled window overlaps the period. A node outside it holds nothing
// inside it, because its rolled window covers what it holds.
func (per ganttPeriod) shows(n v1.GanttNode) bool {
	if per.scale == ganttScaleAll || (n.Planned == nil && n.Rolled == nil) {
		return true
	}
	for _, s := range []*v1.GanttSpan{n.Planned, n.Rolled} {
		if s == nil {
			continue
		}
		start, _, ok1 := viewDay(s.Start)
		end, _, ok2 := viewDay(s.End)
		if !ok1 {
			start = end
		}
		if !ok2 {
			end = start
		}
		if (ok1 || ok2) && start.Before(per.to) && !end.Before(per.from) {
			return true
		}
	}
	return false
}

// ganttPeriodActions are the timeline's period controls: a period query
// form (view and anchor) and, for a scale other than all, the previous
// and next period as links to this page. Each keeps the root, depth and
// search.
func ganttPeriodActions(l Lang, t Target, id, root, search string, depth int, per ganttPeriod) []halyard.Action {
	base := url.Values{}
	if root != "" {
		base.Set("root", root)
	}
	if t.Query.Get("depth") != "" {
		base.Set("depth", strconv.Itoa(depth))
	}
	if search != "" {
		base.Set("q", search)
	}
	page := halyard.Scope{Level: halyard.LevelPage}
	var out []halyard.Action
	if per.scale != ganttScaleAll {
		at := func(a time.Time) string {
			q := cloneQuery(base)
			q.Set("view", per.scale)
			q.Set("anchor", a.Format(viewDayLayout))
			return viewPath(t, q, "gantt", id)
		}
		out = append(out,
			halyard.Action{Kind: halyard.KindOpen, ID: "prev", Label: T(l, "Previous"), Key: "[", Scope: page, To: at(per.step(-1))},
			halyard.Action{Kind: halyard.KindOpen, ID: "next", Label: T(l, "Next"), Key: "]", Scope: page, To: at(per.step(1))})
	}
	out = append(out, withForm(halyard.Action{Kind: halyard.KindOpen, ID: "period", Label: T(l, "Period"), Scope: page,
		To: viewPath(t, base, "gantt", id)},
		formInput{Name: "view", Label: T(l, "Scale"), Type: "choice", Value: per.scale, Choices: []choice{
			{Value: ganttScaleAll, Label: T(l, "All")}, {Value: ganttScaleQuarter, Label: T(l, "Quarter")},
			{Value: ganttScaleMonth, Label: T(l, "Month")}, {Value: ganttScaleWeek, Label: T(l, "Week")}}},
		formInput{Name: "anchor", Label: T(l, "Date"), Type: "date", Value: per.anchor.Format(viewDayLayout)},
	))
	return out
}

// ganttDepth reads the depth query: 1 to the config's max depth, else the
// config's default depth.
func ganttDepth(raw string, cfg uiconf.Gantt) int {
	maxDepth := cfg.MaxDepth
	if maxDepth <= 0 {
		maxDepth = ganttMaxDepth
	}
	if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= maxDepth {
		return n
	}
	if cfg.DefaultDepth >= 1 && cfg.DefaultDepth <= maxDepth {
		return cfg.DefaultDepth
	}
	return min(ganttDefaultDepth, maxDepth)
}

func ganttDrillPattern(t Target, id string, depth int) string {
	return viewPath(t, url.Values{"depth": {strconv.Itoa(depth)}}, "gantt", id) + "&root={id}"
}

type ganttBuilder struct {
	lang     Lang
	vals     Values
	cfg      uiconf.Gantt
	swatches map[string]*vocab.Swatch
	schema   *v1.Schema
	depth    int
	page     *halyard.Page
	nodes    map[string]ganttNodeInfo
	classes  map[string]string
	period   ganttPeriod
	dragging bool
}

// node draws n and, within the depth, its children; parent is the group
// markup that holds it.
func (g *ganttBuilder) node(n v1.GanttNode, parent string, level int) {
	if !g.period.shows(n) {
		return
	}
	p := g.page
	address := viewAddress(n.ID, n.Face)
	label := n.Title
	if label == "" {
		label = n.ID
	}
	first := len(p.Blocks)
	plan, planned := ganttPlan(n)
	drag := g.draggable(n) && !planned
	cls := viewClass(n.Type, drag)
	g.classes[cls] = n.Type
	block := halyard.Block{ID: address, Label: label, Class: cls}
	fields := append([]baseline.Field{{Label: T(g.lang, "Type"), Value: ganttTypeLabel(g.schema, n.Type)}},
		ganttFields(g.lang, g.schema, n, g.cfg.Tooltip.Fields)...)
	var lk FieldLook
	for i, f := range fields {
		if f.Field == "" {
			continue
		}
		fields[i] = g.vals.Field(n.Type, f.Field, f.Label, n.Props[f.Field], &lk)
	}
	tone := ganttTone(n)
	bar := rec{Key: n.ID, Tone: tone, Color: g.swatches[n.Type], Fields: fields, Markers: []vocab.Marker{}}
	bar.look(lk)
	if _, _, ok := viewDay(n.Committed); ok {
		bar.Markers = append(bar.Markers, vocab.Marker{At: n.Committed, Label: T(g.lang, "Committed"), Tone: vocab.MarkerToneWarning})
	}
	if planned {
		rolled := ganttMust(n.Rolled)
		block.Type = vocab.TypeRecordV1
		bar.Span, bar.Plan = &rolled, &plan
		block.Props, block.Decor = bar.props(), bar.decor()
	} else if span, ok := ganttSpan(n.Planned); ok {
		block.Type = vocab.TypeRecordV1
		bar.Span = &span
		block.Props, block.Decor = bar.props(), bar.decor()
	} else if span, ok := ganttSpan(n.Rolled); ok {
		block.Type = vocab.TypeRecordV1
		bar.Span = &span
		block.Props, block.Decor = bar.props(), bar.decor()
	} else {
		block.Type = baseline.TypeEntryV1
		block.Props = baseline.EntryV1{Fields: fields}.Encode()
	}
	if drag {
		start, _, _ := viewDay(n.Planned.Start)
		end, _, _ := viewDay(n.Planned.End)
		block.V = map[string]string{"start": n.Planned.Start, "end": n.Planned.End}
		g.nodes[address] = ganttNodeInfo{typ: n.Type, address: address, start: start, end: end}
		g.dragging = true
	}
	p.Blocks = append(p.Blocks, block)
	if len(n.Children) == 0 && !n.HasMoreChildren {
		return
	}
	gid := "g:" + address
	mi := len(p.Markup)
	p.Markup = append(p.Markup, halyard.Markup{ID: gid, Kind: vocab.TypeGroupV1, Label: label, Parent: parent})
	shown := level < g.depth
	if shown {
		for _, c := range n.Children {
			g.node(c, gid, level+1)
		}
	}
	gp := vocab.GroupV1{Count: -1}
	if shown && !n.HasMoreChildren {
		gp.Count = int64(len(p.Blocks) - first)
	}
	if span, ok := ganttSpan(n.Rolled); ok {
		gp.Span = &span
	}
	m := &p.Markup[mi]
	m.Start, m.End = p.Blocks[first].ID, p.Blocks[len(p.Blocks)-1].ID
	m.Props, m.Decor = gp.Encode(), toneDecor(tone)
}

// draggable reports whether n's bar offers the reschedule action: its type
// maps both a start and an end, and n has a planned window. Whether the
// user may write the dates is rela's decision on the submit; the class is
// a hint.
func (g *ganttBuilder) draggable(n v1.GanttNode) bool {
	if g.schema == nil || n.Planned == nil {
		return false
	}
	src, ok := g.cfg.Sources[n.Type]
	if !ok || src.Start == "" || src.End == "" {
		return false
	}
	_, _, ok1 := viewDay(n.Planned.Start)
	_, _, ok2 := viewDay(n.Planned.End)
	return ok1 && ok2
}

func ganttSpan(s *v1.GanttSpan) (vocab.Span, bool) {
	if s == nil {
		return vocab.Span{}, false
	}
	span := vocab.Span{Start: s.Start, End: s.End, Progress: -1}
	if _, err := span.Period(); err != nil {
		return vocab.Span{}, false
	}
	return span, true
}

// ganttPlan is the planned window of n as a bar's plan (vocabulary 2), as
// the SPA draws it: only when n's rolled span escapes the window. The bar
// then spans the rolled dates, and the window shows behind it with the
// overrun outside it. ok is false when n has no breach or a bad span.
func ganttPlan(n v1.GanttNode) (vocab.Span, bool) {
	if !n.Breach.Before && !n.Breach.After {
		return vocab.Span{}, false
	}
	plan, ok1 := ganttSpan(n.Planned)
	_, ok2 := ganttSpan(n.Rolled)
	return plan, ok1 && ok2
}

// ganttMust is ganttSpan of a span already checked.
func ganttMust(s *v1.GanttSpan) vocab.Span {
	span, _ := ganttSpan(s)
	return span
}

// ganttTone is a warning for a node whose rolled span escapes its planned
// window or ends after its committed date.
func ganttTone(n v1.GanttNode) string {
	if n.Breach.Before || n.Breach.After || pastCommit(n) > 0 {
		return vocab.ToneWarning
	}
	return vocab.ToneNeutral
}

// pastCommit is how many days n's shown span ends after its committed
// date, 0 when it does not.
func pastCommit(n v1.GanttNode) int {
	c, _, ok := viewDay(n.Committed)
	if !ok {
		return 0
	}
	span := n.Rolled
	if span == nil {
		span = n.Planned
	}
	if span == nil {
		return 0
	}
	end, _, ok := viewDay(span.End)
	if !ok || !end.After(c) {
		return 0
	}
	return viewDaysBetween(c, end)
}

func ganttFields(l Lang, schema *v1.Schema, n v1.GanttNode, tooltip []uiconf.KanbanCardField) []baseline.Field {
	var out []baseline.Field
	out = append(out, spanFields(l, n.Planned, T(l, "Start"), T(l, "End"))...)
	out = append(out, spanFields(l, n.Rolled, T(l, "Rolled-up start"), T(l, "Rolled-up end"))...)
	out = append(out, dateField(l, T(l, "Committed"), n.Committed)...)
	if n.Planned != nil && n.Rolled != nil {
		ps, _, ok1 := viewDay(n.Planned.Start)
		rs, _, ok2 := viewDay(n.Rolled.Start)
		if n.Breach.Before && ok1 && ok2 {
			out = append(out, baseline.Field{Label: T(l, "Breach"), Value: Tf(l, "Starts %d days before the plan", viewDaysBetween(rs, ps))})
		}
		pe, _, ok1 := viewDay(n.Planned.End)
		re, _, ok2 := viewDay(n.Rolled.End)
		if n.Breach.After && ok1 && ok2 {
			out = append(out, baseline.Field{Label: T(l, "Breach"), Value: Tf(l, "Ends %d days after the plan", viewDaysBetween(pe, re))})
		}
	}
	if d := pastCommit(n); d > 0 {
		out = append(out, baseline.Field{Label: T(l, "Breach"), Value: Tf(l, "%d days past the committed date %s", d, shownDate(l, n.Committed))})
	}
	if n.InCycle {
		out = append(out, baseline.Field{Label: T(l, "Cycle"), Value: T(l, "Contains itself through a loop")})
	}
	if n.HasMoreChildren {
		out = append(out, baseline.Field{Label: T(l, "More"), Value: T(l, "Drill in to see what it contains")})
	}
	out = append(out, ganttTooltip(l, schema, n, tooltip)...)
	return out
}

// ganttTooltip lists n's tooltip values in the config's order, with the
// config's labels. A value rela withheld is absent.
func ganttTooltip(l Lang, schema *v1.Schema, n v1.GanttNode, fields []uiconf.KanbanCardField) []baseline.Field {
	vals := NewValues(schema, nil, l)
	out := make([]baseline.Field, 0, len(fields))
	for _, f := range fields {
		v, ok := n.Props[f.Property]
		if f.Property == "" || !ok {
			continue
		}
		label := f.Label
		prop := ganttProp(schema, n.Type, f.Property)
		if label == "" {
			label = propLabel(prop, f.Property)
		}
		out = append(out, vals.Field(n.Type, f.Property, label, v, nil))
	}
	return out
}

// spanFields are the start and end of s as date fields, the structured
// form a client formats; a missing end is left out.
func spanFields(l Lang, s *v1.GanttSpan, start, end string) []baseline.Field {
	if s == nil {
		return nil
	}
	return append(dateField(l, start, s.Start), dateField(l, end, s.End)...)
}

// dateField is value as a field labelled label: a date or instant field
// when value is an ISO date or date-time, else text. An empty value is no field.
func dateField(l Lang, label, value string) []baseline.Field {
	if value == "" {
		return nil
	}
	return []baseline.Field{typedField(l, "", label, value)}
}

func (g *ganttBuilder) pageActions(t Target, id, root, search string, depth int) []halyard.Action {
	base := url.Values{}
	if root != "" {
		base.Set("root", root)
	}
	if t.Query.Get("depth") != "" {
		base.Set("depth", strconv.Itoa(depth))
	}
	// The SPA's toolbar has a search and no depth control (a row expands
	// in place there), so the form holds the search only. The depth stays
	// a query key, which the drill action and a deep link set.
	form := []formInput{{Name: "q", Label: T(g.lang, "Search"), Type: "text", Value: search}}
	if per := ganttPeriodOf(t.Query); per.scale != ganttScaleAll {
		base.Set("view", per.scale)
		base.Set("anchor", per.anchor.Format(viewDayLayout))
	}
	out := []halyard.Action{withForm(halyard.Action{Kind: halyard.KindOpen,
		ID: "view", Label: T(g.lang, "Filter"), Key: "f", Scope: halyard.Scope{Level: halyard.LevelPage},
		To: viewPath(t, base, "gantt", id),
	}, form...)}
	if root != "" {
		// The SPA's "All work" crumb: back to every root.
		out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "top", Label: T(g.lang, "All work"), Scope: halyard.Scope{Level: halyard.LevelPage},
			To: viewPath(t, url.Values{"depth": {strconv.Itoa(depth)}}, "gantt", id)})
	}
	return out
}

// ganttSubmit performs the reschedule action of one built gantt page.
type ganttSubmit struct {
	in     Input
	schema *v1.Schema
	cfg    uiconf.Gantt
	nodes  map[string]ganttNodeInfo
	page   *halyard.Page
}

func (gs ganttSubmit) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	if !slices.Contains(rescheduleIDs(), a.ID) {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject, Detail: T(ctx, "This action is not available.")}), nil
	}
	if out := viewCheckVersions(gs.page, a, s); out != nil {
		return out, nil
	}
	n, ok := gs.nodes[s.Subject]
	if !ok || gs.schema == nil {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject, Detail: T(ctx, "This action is not available.")}), nil
	}
	start, end, bad := viewSubmittedDays(langOf(ctx), s)
	if bad != nil {
		return bad, nil
	}
	def, ok := gs.schema.Entities[n.typ]
	src := gs.cfg.Sources[n.typ]
	if !ok || def.Plural == "" {
		return Refused(halyard.Problem{Code: halyard.CodeNotFound, Subject: s.Subject, Detail: T(ctx, "No such item.")}), nil
	}
	r := reschedule{reads: gs.in.Reads, writes: gs.in.Writes, plural: def.Plural, address: n.address,
		world: gs.in.Target.Read.World, startKey: src.Start, endKey: src.End}
	return r.run(ctx, s.Subject, n.start, n.end, start, end)
}

// dragActions are the drag gestures of a draggable bar: move the window,
// or move one of its ends. Clients offer each as a block action too.
func dragActions(l Lang) []halyard.Action {
	modes := []struct{ id, label, help, mode string }{
		{actionReschedule, T(l, "Move dates"), T(l, "Move the planned window"), vocab.DragModeMove},
		{actionReschedule + "-start", T(l, "Change start"), T(l, "Move the planned start"), vocab.DragModeStart},
		{actionReschedule + "-end", T(l, "Change end"), T(l, "Move the planned end"), vocab.DragModeEnd},
	}
	out := make([]halyard.Action, 0, len(modes))
	for _, m := range modes {
		out = append(out, withForm(halyard.Action{
			ID: m.id, Label: m.label, Help: m.help,
			Scope: halyard.Scope{Level: halyard.LevelGesture, Gesture: halyard.GestureDrag,
				Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}},
			Touches: []string{"start", "end"}, Kind: halyard.KindSubmit, Optimistic: vocab.OptimisticSpan,
			Props: map[string]any{"drag": vocab.Drag{Axis: "time", Mode: m.mode}.Encode()},
		}, viewDateInputs(l, "date")...))
	}
	return out
}

func rescheduleIDs() []string {
	return []string{actionReschedule, actionReschedule + "-start", actionReschedule + "-end"}
}

// ganttProp is property name of entity type typ, or none.
func ganttProp(schema *v1.Schema, typ, name string) v1.PropertyDef {
	if schema == nil {
		return v1.PropertyDef{}
	}
	return schema.Entities[typ].Properties[name]
}
