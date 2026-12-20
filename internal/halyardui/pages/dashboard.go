package pages

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// The dashboard pages (S9) draw GET /api/v1/_dashboard as a dashboard@1:
// one group@1 per card. Every number comes from rela: a list card's value
// from /_dashboard/card, a query card's count from /_search meta.total and
// its breakdown from /_search group_by, a line card's points from
// /_records/{type}/_aggregate, the validation card from /_analyze. The
// mapper only formats them.

const (
	chartMaxPoints   = 1000
	chartMaxSeries   = 32
	dashboardColumns = 3
	// dashboardSearchRows caps the rows a query table card reads.
	dashboardSearchRows = 100
)

type dashboardBuilder struct {
	in      Input
	schema  *v1.Schema
	name    string
	anchor  string
	page    *halyard.Page
	live    []uihost.LiveSub
	classes map[string]string
	primary map[string]v1.SidebarSpace
	side    *v1.SidebarResponse
}

func buildDashboard(ctx context.Context, in Input) (Built, error) {
	if err := viewRequireConfig(in); err != nil {
		return Built{}, err
	}
	name := in.Args["id"]
	q := url.Values{}
	if name != "" {
		if _, ok := in.Config.Dashboards[name]; !ok {
			return Built{}, server.ErrNotFound
		}
		q.Set("name", name)
	}
	var res v1.DashboardResponse
	dashPath := viewAPIPath(q, in.Target.Read, "_dashboard")
	if err := in.API.Do(ctx, "GET", dashPath, nil, &res); err != nil {
		return Built{}, viewErrorf("dashboard", err)
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	title := res.Title
	if title == "" {
		title = T(ctx, "Dashboard")
	}
	d := dashboardBuilder{in: in, schema: schema, name: name, anchor: in.Target.Query.Get("anchor"),
		classes: map[string]string{}, live: []uihost.LiveSub{{Key: "dashboard", Path: dashPath}},
		page: &halyard.Page{Title: title, Lens: vocab.TypeDashboardV1, Blocks: []halyard.Block{},
			Props: vocab.DashboardV1{Columns: dashboardColumns}.Encode()}}
	entityDashboard := false
	for _, c := range res.Cards {
		if c.Scope != nil {
			entityDashboard = true
		}
	}
	if entityDashboard && d.anchor == "" {
		d.tile("t:anchor", T(ctx, "Dashboard"), 1, "", []halyard.Block{viewText("anchor", T(ctx, "No entity"),
			T(ctx, "This dashboard counts for one entity. Open it from that entity's page."))})
		return Built{Page: d.page}, nil
	}
	// The SPA shows the description under the title: the page's view text.
	d.page.Props = vocab.DashboardV1{Columns: dashboardColumns}.Encode()
	if len(in.Config.Spaces) > 0 {
		d.side, _ = getJSON[v1.SidebarResponse](ctx, in.API, sidebarPath(in.Target.Space))
	}
	if !d.agenda(ctx, res) {
		d.parts(ctx, res.Cards, res.Validation)
		leadText(d.page, "lead:description", T(ctx, "About"), res.Description)
	}
	d.page.Actions = append(d.page.Actions, d.openRowActions()...)
	// The SPA's header "Create" menu: the space's create actions.
	d.page.Actions = append(d.page.Actions, createFromSidebar(ctx, in, d.side)...)
	return Built{Page: withPanel(d.page, in.Target), Live: capHeavyLive(d.live)}, nil
}

// parts builds the cards and the validation tile at once, each into its
// own builder, and merges them in page order. The reads are independent
// GETs as the same user, so the page takes as long as its slowest card,
// not their sum. The validation tile's GET /_analyze is the slowest read;
// rela keeps its result per reader until the project changes.
func (d *dashboardBuilder) parts(ctx context.Context, cards []v1.DashboardCardEntry, validation bool) {
	n := len(cards)
	if validation {
		n++
	}
	subs := make([]*dashboardBuilder, n)
	var wg sync.WaitGroup
	for i := range subs {
		sub := &dashboardBuilder{in: d.in, schema: d.schema, name: d.name, anchor: d.anchor,
			classes: map[string]string{}, page: &halyard.Page{Blocks: []halyard.Block{}}}
		subs[i] = sub
		wg.Go(func() {
			if i < len(cards) {
				sub.card(ctx, cards[i])
			} else {
				sub.validation(ctx)
			}
		})
	}
	wg.Wait()
	for _, sub := range subs {
		d.page.Blocks = append(d.page.Blocks, sub.page.Blocks...)
		d.page.Markup = append(d.page.Markup, sub.page.Markup...)
		d.page.Actions = append(d.page.Actions, sub.page.Actions...)
		maps.Copy(d.classes, sub.classes)
		if len(sub.page.Classes) > 0 {
			if d.page.Classes == nil {
				d.page.Classes = map[string]halyard.Class{}
			}
			maps.Copy(d.page.Classes, sub.page.Classes)
		}
		for _, l := range sub.live {
			if !slices.ContainsFunc(d.live, func(s uihost.LiveSub) bool { return s.Path == l.Path }) {
				d.live = append(d.live, l)
			}
		}
	}
}

// tile appends blocks under one dashboard card: a root group@1, width
// columns wide (colspan@1) with its tone (tone@1). A card without blocks
// gets an entry, because a group needs a range to hold its label.
func (d *dashboardBuilder) tile(id, label string, width int, tone string, blocks []halyard.Block) {
	if len(blocks) == 0 {
		blocks = []halyard.Block{viewText(id+":none", T(d.in, "Nothing to show"), "")}
	}
	decor := toneDecor(tone)
	if width > 1 {
		decor = append(decor, halyard.Decoration{Name: vocab.TypeColspanV1,
			Props: vocab.ColspanV1{Cols: &vocab.Cols{Wide: int64(width)}}.Encode()})
	}
	p := d.page
	p.Blocks = append(p.Blocks, blocks...)
	p.Markup = append(p.Markup, halyard.Markup{ID: id, Kind: vocab.TypeGroupV1, Label: label,
		Start: blocks[0].ID, End: blocks[len(blocks)-1].ID,
		Props: vocab.GroupV1{Count: -1}.Encode(), Decor: decor})
}

func cardWidth(w string) int {
	switch w {
	case "wide":
		return 2
	case "full":
		return dashboardColumns
	}
	return 1
}

func (d *dashboardBuilder) card(ctx context.Context, c v1.DashboardCardEntry) {
	id := "t:" + strconv.Itoa(c.Index)
	width := cardWidth(c.Width)
	var blocks []halyard.Block
	var err error
	var empty bool
	switch {
	case c.Records != nil:
		blocks, err = d.recordsCard(ctx, c)
	case c.List != "":
		blocks, empty, err = d.listCard(ctx, c)
	default:
		blocks, empty, err = d.queryCard(ctx, c)
	}
	if err != nil {
		blocks = []halyard.Block{viewText(id+":error", T(ctx, "Could not load"), T(ctx, "This card could not be loaded."))}
	} else if empty && c.HideEmpty {
		return
	}
	d.tile(id, c.Title, width, "", blocks)
	if to := d.cardLink(c); to != "" {
		d.page.Actions = append(d.page.Actions, inPanelOf(d.in.Target, halyard.Action{Kind: halyard.KindOpen, ID: "link:" + id, Label: T(ctx, "Open"),
			Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: id}}, To: to}))
	}
}

// cardLink is where a card's header goes: its list or its search. None on
// an entity dashboard or a line card.
func (d *dashboardBuilder) cardLink(c v1.DashboardCardEntry) string {
	switch {
	case c.Scope != nil || c.Records != nil:
		return ""
	case c.List != "":
		return viewPath(d.in.Target, nil, "list", c.List)
	}
	return viewPath(d.in.Target, url.Values{"q": {c.Query}}, "search")
}

func (d *dashboardBuilder) listCard(ctx context.Context, c v1.DashboardCardEntry) ([]halyard.Block, bool, error) {
	q := url.Values{"card": {strconv.Itoa(c.Index)}}
	if d.name != "" {
		q.Set("name", d.name)
	}
	if c.Scope != nil {
		q.Set("anchor", d.anchor)
	}
	var v v1.DashboardCardValue
	path := viewAPIPath(q, d.in.Target.Read, "_dashboard", "card")
	if err := d.in.API.Do(ctx, "GET", path, nil, &v); err != nil {
		return nil, false, err
	}
	d.watch("card:"+strconv.Itoa(c.Index), path)
	id := "c:" + strconv.Itoa(c.Index)
	var blocks []halyard.Block
	partial := baseline.Field{Label: T(ctx, "Partial"), Value: T(ctx, "Some values are hidden from you; those rows are counted without them.")}
	d.labelGroups(c, v.Groups)
	switch c.Display {
	case "breakdown":
		blocks = append(blocks, groupsChartOrNone(langOf(ctx), id, c.Title, v.Groups))
	case "ratio":
		m := vocab.MetricV1{Value: strconv.Itoa(v.Matched), Unit: Tf(ctx, "of %d", v.Total)}
		blocks = append(blocks, metricBlock(id, c.Title, m, ""))
		if len(v.Groups) > 0 {
			blocks = append(blocks, groupsChart(langOf(ctx), id+":groups", Tf(ctx, "%s by group", c.Title), v.Groups, true))
		}
	case "sum", "avg", "min", "max":
		m := vocab.MetricV1{Value: viewValue(v.Value), Unit: d.propertyLabel(c.List, v.Property)}
		if v.Value == nil {
			m.Value = "-"
		}
		blocks = append(blocks, metricBlock(id, c.Title, m, ""))
	case "table":
		for _, r := range v.Rows {
			blocks = append(blocks, d.tableRow(id, r.ID, r.Type, r.Title, r.Properties, c.Columns))
		}
	case "matrix":
		blocks = append(blocks, matrixRows(langOf(ctx), id, v.Matrix)...)
		if c.Scope == nil {
			d.matrixActions(ctx, c, v.Matrix, blocks)
		}
	default:
		blocks = append(blocks, metricBlock(id, c.Title, vocab.MetricV1{Value: strconv.Itoa(v.Total)}, ""))
	}
	if v.Partial && len(blocks) > 0 {
		blocks = append(blocks, viewText(id+":partial", T(ctx, "Partial"), "", partial))
	}
	return blocks, v.Total == 0, nil
}

// labelGroups gives each group of a list card without a label the
// display label of its value: an enum label or a formatted date.
func (d *dashboardBuilder) labelGroups(c v1.DashboardCardEntry, groups []v1.DashboardGroup) {
	l, ok := d.in.Config.Lists[c.List]
	if !ok || c.GroupBy == "" {
		return
	}
	vals := newValuesIn(d.schema, d.in)
	for i, g := range groups {
		if g.Label == "" && g.Value != "" {
			groups[i].Label = vals.Text(l.EntityType, c.GroupBy, g.Value)
		}
	}
}

// metricBlock is a metric@1 block; tone colours its value (tone@1).
func metricBlock(id, label string, m vocab.MetricV1, tone string) halyard.Block {
	return halyard.Block{ID: id, Type: vocab.TypeMetricV1, Label: label, Props: m.Encode(), Decor: toneDecor(tone)}
}

// groupsChart draws rela's per-group counts as a bar chart; matched draws
// a ratio's matched counts.
func groupsChart(l Lang, id, label string, groups []v1.DashboardGroup, matched bool) halyard.Block {
	s := vocab.Series{Label: label}
	fields := make([]baseline.Field, 0, len(groups))
	for _, g := range groups {
		name := g.Label
		if name == "" {
			name = g.Value
		}
		if name == "" {
			name = T(l, "(none)")
		}
		n := g.Count
		text := strconv.Itoa(g.Count)
		if matched {
			n = g.Matched
			text = Tf(l, "%d of %d", g.Matched, g.Count)
		}
		s.Points = append(s.Points, vocab.Point{X: name, Y: float64(n)})
		fields = append(fields, baseline.Field{Label: name, Value: text})
	}
	return halyard.Block{ID: id, Type: vocab.TypeChartV1, Label: label,
		Props: vocab.ChartV1{Shows: vocab.ChartV1ShowsCompare, Series: []vocab.Series{s}, Fields: fields}.Encode()}
}

// groupsChartOrNone is groupsChart, or a "No data" text when rela counted
// no groups, so an empty chart card says so instead of drawing nothing.
func groupsChartOrNone(l Lang, id, label string, groups []v1.DashboardGroup) halyard.Block {
	if len(groups) == 0 {
		return viewText(id, T(l, "No data"), "")
	}
	return groupsChart(l, id, label, groups, false)
}

// matrixRows draws a matrix card as a tile table (vocabulary 11.3): one
// row per row value, labelled by the value's label, with a number field
// per column value holding rela's cell count. A row has no key: clients
// show the key, and the raw value would repeat the label. A cell colored
// by its most severe value takes the tone that color stands for
// (stateTone); a color that only names a color, and an uncolored cell,
// draw plain.
func matrixRows(l Lang, id string, m *v1.DashboardMatrix) []halyard.Block {
	if m == nil {
		return nil
	}
	counts := map[[2]string]v1.DashboardCell{}
	for _, c := range m.Cells {
		counts[[2]string{c.Row, c.Column}] = c
	}
	var out []halyard.Block
	for i, r := range m.Rows {
		var fields []baseline.Field
		var looks []vocab.Look
		for _, col := range m.Columns {
			cell, ok := counts[[2]string{r.Value, col.Value}]
			f := baseline.Field{Field: col.Value, Label: cmpOr(col.Label, col.Value)}
			if ok {
				f.Value, f.Kind, f.Raw = strconv.Itoa(cell.Count), baseline.FieldKindNumber, strconv.Itoa(cell.Count)
				if t := stateTone(cell.Color); t != "" {
					looks = append(looks, vocab.ToneLook(col.Value, t))
				}
			}
			fields = append(fields, f)
		}
		label := r.Label
		if label == "" {
			label = r.Value
		}
		out = append(out, rec{Fields: fields, Looks: looks}.block(id+":r"+strconv.Itoa(i), label))
	}
	if m.Unplaced > 0 {
		out = append(out, viewText(id+":unplaced", T(l, "Not placed"), "",
			baseline.Field{Label: T(l, "Rows without a place"), Value: strconv.Itoa(m.Unplaced)}))
	}
	return out
}

// tableRow is one row of a table card. Its key is the entity id, which the
// open action of its type fills in.
func (d *dashboardBuilder) tableRow(card, id, typ, title string, props map[string]any,
	cols []uiconf.ListColumn) halyard.Block {
	var fields []baseline.Field
	for _, col := range cols {
		if col.Property == "" || col.Property == "title" {
			continue
		}
		label := col.Label
		if label == "" {
			label = d.typeProperty(typ, col.Property)
		}
		fields = append(fields, newValuesIn(d.schema, d.in).Field(typ, col.Property, label, props[col.Property], nil))
	}
	title = recordTitle(d.in, title, id)
	cls := "row:" + typ
	d.classes[cls] = typ
	b := rec{Key: id, Fields: fields}.block(card+":"+id, title)
	b.Class = cls
	return b
}

// openRowActions open the entity of a table card row, one per type.
func (d *dashboardBuilder) openRowActions() []halyard.Action {
	out := make([]halyard.Action, 0, len(d.classes))
	for _, cls := range slices.Sorted(maps.Keys(d.classes)) {
		t := d.in.Target
		if space := d.primary[d.classes[cls]]; space.ID != "" {
			t.Space = space.ID
		}
		p := viewEntityPattern(t, d.classes[cls])
		out = append(out, inPanelOf(d.in.Target, halyard.Action{Kind: halyard.KindOpen, ID: "open:" + cls, Label: T(d.in, "Open"),
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"class": cls}}},
			To:    strings.Replace(p, "{id}", "{props.key}", 1)}))
	}
	return out
}

func (d *dashboardBuilder) typeProperty(typ, prop string) string {
	if def, ok := d.schema.Entities[typ]; ok {
		if l := def.Properties[prop].Label; l != "" {
			return l
		}
	}
	return humanize(prop)
}

func (d *dashboardBuilder) propertyLabel(list, prop string) string {
	if l, ok := d.in.Config.Lists[list]; ok {
		return d.typeProperty(l.EntityType, prop)
	}
	return humanize(prop)
}

// maxHeavyLive is how many diagram subscriptions rela takes on one stream
// (liveMaxGanttPerConn in httpapi); a watch over it is refused.
const maxHeavyLive = 2

// capHeavyLive keeps the first maxHeavyLive diagram subscriptions and drops
// the rest, so a dashboard with many counted cards still gets a watch. The
// dashboard subscription comes first. A dropped card refreshes when the
// page is next loaded.
func capHeavyLive(subs []uihost.LiveSub) []uihost.LiveSub {
	out := make([]uihost.LiveSub, 0, len(subs))
	heavy := 0
	for _, s := range subs {
		if heavyLivePath(s.Path) {
			if heavy == maxHeavyLive {
				continue
			}
			heavy++
		}
		out = append(out, s)
	}
	return out
}

// heavyLivePath reports whether rela counts path under its diagram caps: a
// dashboard or card answer, a grouped search, or an ownerless records
// aggregate.
func heavyLivePath(path string) bool {
	u, err := url.Parse(path)
	if err != nil {
		return true
	}
	q := u.Query()
	switch {
	case strings.Contains(u.Path, "/_dashboard"):
		return true
	case strings.HasSuffix(u.Path, "/_search"):
		return q.Get("group_by") != ""
	case strings.HasSuffix(u.Path, "/_aggregate"):
		return len(q["owner"]) == 0
	}
	return false
}

// watch subscribes path under key, once per path: rela replays it as the
// reader and wakes the page when the card's answer moved.
func (d *dashboardBuilder) watch(key, path string) {
	if !slices.ContainsFunc(d.live, func(s uihost.LiveSub) bool { return s.Path == path }) {
		d.live = append(d.live, uihost.LiveSub{Key: key, Path: path})
	}
}

func (d *dashboardBuilder) queryCard(ctx context.Context, c v1.DashboardCardEntry) ([]halyard.Block, bool, error) {
	q := url.Values{"q": {queryWithSort(c.Query, c.Sort)}}
	breakdown := c.Display == "breakdown" && c.GroupBy != ""
	switch {
	case c.Display == "table":
		q.Set("limit", strconv.Itoa(dashboardSearchRows))
	case breakdown:
		q.Set("limit", "1")
		q.Set("group_by", c.GroupBy)
	}
	var res v1.ListResponse
	path := viewAPIPath(q, source.Read{}, "_search")
	if err := d.in.API.Do(ctx, "GET", path, nil, &res); err != nil {
		return nil, false, err
	}
	d.watch("search:"+strconv.Itoa(c.Index), path)
	id := "c:" + strconv.Itoa(c.Index)
	var blocks []halyard.Block
	switch {
	case c.Display == "table":
		rows := emptyFirst(res.Data, c.Sort)
		if c.Limit > 0 && len(rows) > c.Limit {
			rows = rows[:c.Limit]
		}
		for _, r := range rows {
			blocks = append(blocks, d.tableRow(id, viewEntityRef(r), r.Type, r.Title, r.Properties, c.Columns))
		}
	case breakdown:
		blocks = append(blocks, groupsChartOrNone(langOf(ctx), id, c.Title, d.searchGroups(c, res.Meta.Groups)))
		if res.Meta.GroupsPartial {
			blocks = append(blocks, viewText(id+":partial", T(ctx, "Partial"), "", baseline.Field{Label: T(ctx, "Partial"),
				Value: T(ctx, "Some values are hidden from you; those rows are counted without them.")}))
		}
	default:
		blocks = append(blocks, metricBlock(id, c.Title, vocab.MetricV1{Value: strconv.Itoa(res.Meta.Total)}, ""))
	}
	return blocks, res.Meta.Total == 0, nil
}

// emptyFirst moves the rows without a value for an ascending sort property
// to the front, keeping rela's order otherwise. rela sorts empty values
// last; the SPA sorts them first on an ascending card (an empty string
// sorts before any other), so a card's limit keeps the same rows.
func emptyFirst(rows []v1.Entity, sort []uiconf.SortSpec) []v1.Entity {
	if len(sort) == 0 || sort[0].Property == "" || sort[0].IsDescending() {
		return rows
	}
	prop := sort[0].Property
	out := make([]v1.Entity, 0, len(rows))
	var rest []v1.Entity
	for _, r := range rows {
		if v, ok := r.Properties[prop]; !ok || v == nil || v == "" {
			out = append(out, r)
		} else {
			rest = append(rest, r)
		}
	}
	return append(out, rest...)
}

// queryWithSort adds a card's first `sort:` entry to its search query as a
// `sort:` clause, so rela orders the hits; the SPA sorts by the first entry
// only.
func queryWithSort(query string, sort []uiconf.SortSpec) string {
	if len(sort) == 0 || sort[0].Property == "" {
		return query
	}
	clause := "sort:" + sort[0].Property
	if sort[0].IsDescending() {
		clause += ":desc"
	}
	return query + " " + clause
}

// searchGroups turns rela's grouped search counts into breakdown groups,
// each value labeled as the first type the query names with `type:` that
// declares the property shows it.
func (d *dashboardBuilder) searchGroups(c v1.DashboardCardEntry, groups []v1.ListGroup) []v1.DashboardGroup {
	typ := ""
	for tok := range strings.FieldsSeq(c.Query) {
		if t, ok := strings.CutPrefix(tok, "type:"); ok {
			for name := range strings.SplitSeq(t, ",") {
				if _, has := d.schema.Entities[name].Properties[c.GroupBy]; has && typ == "" {
					typ = name
				}
			}
		}
	}
	vals := newValuesIn(d.schema, d.in)
	out := make([]v1.DashboardGroup, 0, len(groups))
	for _, g := range groups {
		dg := v1.DashboardGroup{Count: g.Total}
		if v := g.Key[c.GroupBy]; v != nil {
			dg.Value = *v
			dg.Label = vals.Text(typ, c.GroupBy, *v)
		}
		out = append(out, dg)
	}
	return out
}

// recordsCard draws a line card: one series per owner from rela's
// aggregate.
func (d *dashboardBuilder) recordsCard(ctx context.Context, c v1.DashboardCardEntry) ([]halyard.Block, error) {
	r := c.Records
	bucket := r.Bucket
	if bucket == "" {
		bucket = "month"
	}
	q := url.Values{"bucket": {bucket}, "per_owner": {"true"}}
	for _, o := range r.Owners {
		q.Add("owner", o)
	}
	if r.Field != "" {
		q.Set("field", r.Field)
	}
	if from, ok := rangeStart(r.Range); ok {
		q.Set("from", from.Format(time.RFC3339))
	}
	var res struct {
		Points []struct {
			Owner  string    `json:"owner"`
			Start  time.Time `json:"start"`
			Count  int64     `json:"count"`
			Sum    string    `json:"sum"`
			Min    string    `json:"min"`
			Max    string    `json:"max"`
			Avg    string    `json:"avg"`
			Latest string    `json:"latest"`
		} `json:"points"`
	}
	path := viewAPIPath(q, source.Read{}, "_records", r.Type, "_aggregate")
	if err := d.in.API.Do(ctx, "GET", path, nil, &res); err != nil {
		return nil, err
	}
	d.watch("records:"+strconv.Itoa(c.Index), path)
	series := map[string]*vocab.Series{}
	var order []string
	var fields []baseline.Field
	for _, p := range res.Points {
		s, ok := series[p.Owner]
		if !ok {
			s = &vocab.Series{Label: p.Owner}
			series[p.Owner] = s
			order = append(order, p.Owner)
		}
		var text string
		switch r.Stat {
		case "count":
			text = strconv.FormatInt(p.Count, 10)
		case "sum":
			text = p.Sum
		case "min":
			text = p.Min
		case "max":
			text = p.Max
		case "avg":
			text = p.Avg
		default:
			text = p.Latest
		}
		y, err := strconv.ParseFloat(text, 64)
		if err != nil {
			continue
		}
		x := p.Start.Format(viewDayLayout)
		if len(s.Points) < chartMaxPoints {
			s.Points = append(s.Points, vocab.Point{X: x, Y: y})
		}
		fields = append(fields, baseline.Field{Label: p.Owner + " " + x, Value: text})
	}
	if len(order) > chartMaxSeries {
		order = order[:chartMaxSeries]
	}
	titles := d.ownerTitles(ctx, r.Type, order)
	for i := range fields {
		owner, rest, _ := strings.Cut(fields[i].Label, " ")
		if t, ok := titles[owner]; ok {
			fields[i].Label = t + " " + rest
		}
	}
	chart := vocab.ChartV1{Shows: vocab.ChartV1ShowsTrend, Unit: r.Field, Fields: fields}
	for _, o := range order {
		s := *series[o]
		if t, ok := titles[o]; ok {
			s.Label = t
		}
		chart.Series = append(chart.Series, s)
	}
	id := "c:" + strconv.Itoa(c.Index)
	if len(chart.Series) == 0 {
		return []halyard.Block{viewText(id, T(ctx, "No data"), "")}, nil
	}
	return []halyard.Block{{ID: id, Type: vocab.TypeChartV1, Label: c.Title, Props: chart.Encode()}}, nil
}

// ownerTitles reads the title of each owner a line card draws, as the user
// may read it, as the SPA labels its lines. An owner whose title cannot be
// read keeps its id.
func (d *dashboardBuilder) ownerTitles(ctx context.Context, recordType string, owners []string) map[string]string {
	out := map[string]string{}
	var types struct {
		Types []struct {
			Key   string `json:"key"`
			Owner string `json:"owner"`
		} `json:"types"`
	}
	if err := d.in.API.Do(ctx, "GET", "/api/v1/_records", nil, &types); err != nil {
		return out
	}
	ownerType := ""
	for _, t := range types.Types {
		if t.Key == recordType {
			ownerType = t.Owner
		}
	}
	def, ok := d.schema.Entities[ownerType]
	if !ok || def.Plural == "" {
		return out
	}
	for _, o := range owners {
		if e, err := readEntity(ctx, d.in.API, def.Plural, o, d.in.Target.Read); err == nil && e.Title != "" {
			out[o] = e.Title
		}
	}
	return out
}

// rangeStart reads a records range such as 365d or 48h as the time it
// reaches back to.
func rangeStart(s string) (time.Time, bool) {
	if len(s) < 2 {
		return time.Time{}, false
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n <= 0 {
		return time.Time{}, false
	}
	// The start is cut to the whole day or hour, so the card's rela path
	// stays the same between rebuilds and its live subscription holds; it
	// moves, and the page reloads, once a day or an hour.
	switch s[len(s)-1] {
	case 'd':
		return viewNow().UTC().Truncate(24*time.Hour).AddDate(0, 0, -n), true
	case 'h':
		return viewNow().UTC().Truncate(time.Hour).Add(-time.Duration(n) * time.Hour), true
	}
	return time.Time{}, false
}

func (d *dashboardBuilder) validation(ctx context.Context) {
	var res struct {
		Errors   int `json:"errors"`
		Warnings int `json:"warnings"`
	}
	if err := d.in.API.Do(ctx, "GET", "/api/v1/_analyze", nil, &res); err != nil {
		d.tile("t:validation", T(ctx, "Validation"), 1, "", []halyard.Block{viewText("validation", T(ctx, "Could not load"), T(ctx, "The analysis could not be loaded."))})
		return
	}
	tone := vocab.ToneSuccess
	m := vocab.MetricV1{Value: strconv.Itoa(res.Errors), Unit: "errors", Delta: fmt.Sprintf("%d warnings", res.Warnings)}
	if res.Errors > 0 {
		tone = vocab.ToneDanger
	} else if res.Warnings > 0 {
		tone = vocab.ToneWarning
	}
	d.tile("t:validation", T(ctx, "Validation"), 1, tone, []halyard.Block{metricBlock("validation", T(ctx, "Validation"), m, tone)})
	d.page.Actions = append(d.page.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "link:t:validation", Label: T(ctx, "View analysis"),
		Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: "t:validation"}},
		To:    viewPath(d.in.Target, nil, "analyze")})
}

// matrixActions makes each counted cell of matrix card c a link to the
// card's list filtered on the cell's row and column values, as the SPA's
// matrix: an open field action per cell on its row, and per row a class
// whose edit lists the counted cells only (fail closed: an empty cell has
// no link). rows are the card's blocks from matrixRows.
func (d *dashboardBuilder) matrixActions(ctx context.Context, c v1.DashboardCardEntry, m *v1.DashboardMatrix, rows []halyard.Block) {
	if m == nil || m.RowProperty == "" || m.ColumnProperty == "" {
		return
	}
	counted := map[[2]string]bool{}
	for _, cell := range m.Cells {
		counted[[2]string{cell.Row, cell.Column}] = cell.Count > 0
	}
	if d.page.Classes == nil {
		d.page.Classes = map[string]halyard.Class{}
	}
	for i, r := range m.Rows {
		if i >= len(rows) {
			break
		}
		b := &rows[i]
		var edit []string
		for _, col := range m.Columns {
			if !counted[[2]string{r.Value, col.Value}] {
				continue
			}
			edit = append(edit, col.Value)
			q := url.Values{"filter_" + m.RowProperty: {r.Value}, "filter_" + m.ColumnProperty: {col.Value}}
			label := cmpOr(r.Label, r.Value) + ", " + cmpOr(col.Label, col.Value)
			d.page.Actions = append(d.page.Actions, inPanelOf(d.in.Target, halyard.Action{Kind: halyard.KindOpen,
				ID: "cell:" + b.ID + ":" + col.Value, Label: label, To: viewPath(d.in.Target, q, "list", c.List),
				Scope: halyard.Scope{Level: halyard.LevelField, Field: col.Value, Target: &halyard.Target{ID: b.ID}}}))
		}
		if len(edit) > 0 {
			b.Class = "mx:" + b.ID
			d.page.Classes[b.Class] = halyard.Class{Edit: edit}
		}
	}
}
