package pages

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// The kanban page (S3): /kanban/<id> as a `board@1` page, read in one
// grouped read (GET /{plural}?kanban_id=<id>&group_by=<column>[,<swimlane>]).
// Lane counts and the `column_summary:` lines are the group totals and
// summaries rela computes over the rows the user may read; the mapper
// counts nothing. A `columns_from` board groups by its relation: its lanes
// are the targets of that relation the user may read, and an Other lane
// holds the cards without one. Its query holds `filter_<property>` keys,
// which the filter bar sets, and `cards`, the cards per lane.

// Cards per lane: the first read, and the most rela serves (store.MaxPerGroup).
const (
	boardPerGroup    = 25
	boardMaxPerGroup = 100
)

// boardDef is the config board with what the page needs of the schema.
// A `columns_from` board has rel, the relation it groups by, and target, the
// type of its lanes; col is then empty.
type boardDef struct {
	offerPath   string
	createGroup bool
	groupLinks  map[string]relationsUpdate
	listDef     // for labels, choices and filters; cfg is unused
	id          string
	col         string
	swim        string
	rel         string
	target      string
	board       kanbanCfg
}

// otherLane is the lane value of a `columns_from` board's cards without a
// target the user reads, as the SPA's Other column.
const otherLane = "__other__"

func (b *boardDef) plainWall() bool { return b.board.Layout == "wall" && b.groupKey() == "" }

// groupKey is the property or relation the board groups its columns by.
func (b *boardDef) groupKey() string { return orStr(b.col, b.rel) }

// kanbanCfg is the part of a board's config the page uses.
type kanbanCfg struct {
	Title, CreateForm, Layout string
	Header, Footer            string
	QuickAdd, AddColumn       bool
	Columns                   []laneCfg
	Swimlanes                 []laneCfg
	CardTitle                 string
	CardFields                []uiconf.KanbanCardField
	CellColors                map[string]map[string]string
	Filters                   []filterControl
	Summaries                 []boardSummary
	ColumnsFrom               *boardColumnsFrom
}

// boardSummary is one `column_summary:` entry.
type boardSummary struct{ Function, Property, Label string }

// boardColumnsFrom is the part of a board's `columns_from:` the page uses.
type boardColumnsFrom struct{ Relation, OrderBy, StyleFrom, OfferedBy string }

// laneCfg is one configured column or swimlane. Tone is a `columns_from`
// lane's tone from its target's `style_from` value (Values.Tone).
type laneCfg struct {
	entity             *v1.Entity
	Value, Label, Tone string
	Collapsed          bool
}

// loadBoard loads configured board in.Args["id"], reading its rows through the
// query of the screen that replaces it, if any.
func loadBoard(ctx context.Context, in Input) (*boardDef, error) {
	b, err := configuredBoard(ctx, in)
	if err != nil {
		return nil, err
	}
	b.readBy(replacingRead(in, "kanban", b.id))
	return b, nil
}

// configuredBoard is board in.Args["id"] as app.yaml configures it.
func configuredBoard(ctx context.Context, in Input) (*boardDef, error) {
	if in.Config == nil {
		return nil, server.ErrNotFound
	}
	id := in.Args["id"]
	k, ok := in.Config.Kanbans[id]
	if !ok {
		return nil, server.ErrNotFound
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return nil, ReadError(err)
	}
	def, ok := schema.Entities[k.EntityType]
	if !ok || def.Plural == "" {
		return nil, server.ErrNotFound
	}
	cfg := kanbanCfg{Header: k.Header, Footer: k.Footer, Title: k.Title, CreateForm: k.CreateForm, Layout: k.Layout, QuickAdd: k.QuickAdd, AddColumn: k.AddColumn,
		CardTitle: k.Card.Title, CellColors: map[string]map[string]string{}}
	if cf := k.ColumnsFrom; cf != nil {
		cfg.ColumnsFrom = &boardColumnsFrom{Relation: cf.Relation, OrderBy: cf.OrderBy, StyleFrom: cf.StyleFrom, OfferedBy: cf.OfferedBy}
	}
	for _, sm := range k.ColumnSummary {
		cfg.Summaries = append(cfg.Summaries,
			boardSummary{Function: string(sm.Function), Property: sm.Property, Label: sm.Label})
	}
	for _, c := range k.Columns {
		cfg.Columns = append(cfg.Columns, laneCfg{Value: c.Value, Label: c.Label, Collapsed: c.Collapsed})
	}
	for _, s := range k.Swimlanes {
		cfg.Swimlanes = append(cfg.Swimlanes, laneCfg{Value: s.Value, Label: s.Label})
	}
	cfg.CardFields = slices.Clone(k.Card.Fields)
	for col, row := range k.CellColors {
		cfg.CellColors[col] = map[string]string{}
		for swim, c := range row {
			cfg.CellColors[col][swim] = c.Color
		}
	}
	for _, fc := range k.FilterControls {
		cfg.Filters = append(cfg.Filters, filterControl{Property: fc.Property, Relation: fc.Relation, Direction: string(fc.Direction), Label: fc.Label})
	}
	var static []staticFilter
	for _, f := range k.Filters {
		static = append(static, staticFilter(f))
	}
	b := &boardDef{
		listDef: listDef{typ: k.EntityType, plural: def.Plural, def: def, schema: schema, static: static, scope: k.QueryScope},
		id:      id, col: k.ColumnProperty, swim: k.SwimlaneProperty, board: cfg,
	}
	if k.ColumnProperty == "" && k.ColumnsFrom != nil {
		rt, ok := schema.Relations[k.ColumnsFrom.Relation]
		if !ok || len(rt.To) != 1 {
			return nil, server.ErrNotFound
		}
		b.rel, b.target, b.swim = k.ColumnsFrom.Relation, rt.To[0], ""
	}
	return b, nil
}

// lanes are the column values in order: the configured ones, else the
// property's allowed values.
func (b *boardDef) lanes(prop string, cfg []laneCfg) []laneCfg {
	if len(cfg) > 0 {
		return cfg
	}
	var out []laneCfg
	for _, v := range b.choicesOf(prop) {
		out = append(out, laneCfg{Value: v})
	}
	return out
}

// restQuery is the grouped read for the Halyard query q.
func (b *boardDef) restQuery(q url.Values, world string) url.Values {
	rq := url.Values{"kanban_id": {b.id}}
	// rela applies the board's `condition:` through kanban_id; the SPA
	// filters cards by the static `filters:` itself, so the mapper sends
	// them as filter params for rela to apply.
	if b.named == nil { // a named query has its own filters and scope
		setStatic(rq, b.static, b.scope)
	}
	setPageScope(rq, q)
	by := b.col
	if b.swim != "" {
		by += "," + b.swim
	}
	if b.rel != "" {
		by = b.rel
	}
	rq.Set("group_by", by)
	if len(b.board.Summaries) > 0 && b.swim == "" {
		rq.Set("summary", summaryParam(b.board.Summaries))
	}
	per := boardPerGroup
	if n := atoiOr(q.Get("cards"), 0); n > 0 {
		per = min(n, boardMaxPerGroup)
	}
	rq.Set("per_group", strconv.Itoa(per))
	if b.plainWall() {
		// Plain walls use the ordinary list response. No grouping key or
		// per-group cap applies, and no synthetic column is sent to rela.
		rq.Del("per_group")
		rq.Del("group_by")
		rq.Del("summary")
		rq.Set("per_page", strconv.Itoa(boardMaxPerGroup))
		if page := atoiOr(q.Get("page"), 1); page > 1 {
			rq.Set("page", strconv.Itoa(page))
		}
	}
	for _, field := range b.board.CardFields {
		if field.Busy != "" {
			rq.Set("busy", field.Busy)
			break
		}
	}
	if b.col != "" {
		rq.Set("field_verdicts", b.col)
	}
	// Relation fields show their targets' titles, which rela embeds with
	// include; a count field counts the ids `relations` carries anyway.
	if slices.ContainsFunc(b.board.CardFields, func(f uiconf.KanbanCardField) bool {
		return f.Relation != "" && f.Display != "count"
	}) {
		rq.Set("include", "*")
	}
	if slices.ContainsFunc(b.board.CardFields, func(f uiconf.KanbanCardField) bool { return f.Comments }) {
		rq.Set("comment_counts", "true")
	}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		rq.Set("q", s)
	}
	if s := q.Get("sort"); s != "" && slices.Contains(b.sortFields(), strings.TrimPrefix(s, "-")) {
		rq.Set("sort", s)
	}
	b.applyControls(rq, q, b.board.Filters)
	if b.named != nil {
		b.linkFilters(rq, q)
	}
	if world != "" {
		rq.Set("world", world)
	}
	return b.named.apply(rq)
}

// laneID is the markup id of the lane for column value col in swimlane
// swim (empty without swimlanes).
func laneID(swim, col string) string {
	if swim == "" {
		return "lane:" + col
	}
	return "lane:" + swim + "/" + col
}

func buildKanban(ctx context.Context, in Input) (Built, error) {
	b, err := loadBoard(ctx, in)
	if err != nil {
		return Built{}, err
	}
	return buildBoardOf(ctx, in, b)
}

// buildBoardOf reads and builds the board page of b.
func buildBoardOf(ctx context.Context, in Input, b *boardDef) (Built, error) {
	t := in.Target
	if b.groupKey() == "" && !b.plainWall() {
		return Built{}, server.ErrNotFound
	}
	rq := b.restQuery(t.Query, t.Read.World)
	path := apiPath(rq, b.plural)
	full, err := getJSON[listWithIncluded](ctx, in.API, path)
	if err != nil {
		return Built{}, ReadError(err)
	}
	res := &full.ListResponse
	live := []uihost.LiveSub{{Key: "cards", Path: livePathOf(rq, b.plural)}}
	if path := b.readCardOrder(ctx, in, rq, res); path != "" {
		live = append(live, uihost.LiveSub{Key: "order", Path: path})
	}
	if b.rel != "" {
		targetLive, terr := b.loadTargets(ctx, in)
		if terr != nil {
			return Built{}, ReadError(terr)
		}
		live = append(live, targetLive)
	}
	kb := &boardBuild{ctx: ctx, b: b, in: in, res: res, included: full.Included, sub: &boardSubmit{api: in.API, b: b, rows: map[string]*rowEntity{},
		lanes: map[string][2]string{}, world: t.Read.World}}
	b.loadRelationOptions(ctx, in, b.board.Filters)
	page := kb.build()
	return Built{Page: withPanel(page, t), Live: live, Submit: kb.sub.submit}, nil
}

// livePathOf is the live subscription of the grouped read rq: rela's live
// paths take no `summary` and refuse a search `q`; the summaries, the
// search hits and the embedded targets change with the same rows.
func livePathOf(rq url.Values, plural string) string {
	lq := cloneQuery(rq)
	for _, k := range []string{"summary", "q", "include", "comment_counts"} {
		lq.Del(k)
	}
	return apiPath(lq, plural)
}

// summaryParam writes summaries as the grouped read's `summary` parameter.
func summaryParam(sums []boardSummary) string {
	parts := make([]string, len(sums))
	for i, sm := range sums {
		parts[i] = sm.Function
		if sm.Property != "" {
			parts[i] += ":" + sm.Property
		}
	}
	return strings.Join(parts, ",")
}

// boardTargetPages caps the pages of targets a `columns_from` board reads.
const boardTargetPages = 5

// loadTargets reads the lanes of a `columns_from` board: every target the
// user reads, ordered as the SPA orders them, by `order_by` and then by
// title. It returns the live subscription of the first page.
func (b *boardDef) loadTargets(ctx context.Context, in Input) (uihost.LiveSub, error) {
	def, ok := b.schema.Entities[b.target]
	if !ok || def.Plural == "" {
		return uihost.LiveSub{}, server.ErrNotFound
	}
	cf := b.board.ColumnsFrom
	vals := newValuesIn(b.schema, in)
	var rows []v1.Entity
	first := ""
	for page := 1; page <= boardTargetPages; page++ {
		q := url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}
		if w := in.Target.Read.World; w != "" {
			q.Set("world", w)
		}
		path := apiPath(q, def.Plural)
		if first == "" {
			first = path
		}
		res, err := getJSON[v1.ListResponse](ctx, in.API, path)
		if err != nil {
			return uihost.LiveSub{}, err
		}
		if page == 1 {
			b.createGroup = res.Actions["create"]
		}
		rows = append(rows, res.Data...)
		if !res.Meta.HasMore {
			break
		}
	}
	slices.SortStableFunc(rows, func(x, y v1.Entity) int {
		if cf.OrderBy != "" {
			if c := cmpOrder(x.Properties[cf.OrderBy], y.Properties[cf.OrderBy]); c != 0 {
				return c
			}
		}
		return strings.Compare(orStr(x.Title, x.ID), orStr(y.Title, y.ID))
	})
	rows, err := b.offeredTargets(ctx, in, rows)
	if err != nil {
		return uihost.LiveSub{}, err
	}
	b.board.Columns = b.board.Columns[:0]
	for _, r := range rows {
		lane := laneCfg{entity: &r, Value: r.ID, Label: recordTitle(in, r.Title, r.ID)}
		if cf.StyleFrom != "" {
			lane.Tone = vals.Tone(b.target, cf.StyleFrom, r.Properties[cf.StyleFrom])
		}
		b.board.Columns = append(b.board.Columns, lane)
	}
	return uihost.LiveSub{Key: "targets", Path: first}, nil
}

// cmpOrder orders two `order_by` values as numbers; a missing or
// non-numeric value sorts last, as in the SPA.
func cmpOrder(a, b any) int {
	num := func(v any) (float64, bool) {
		switch x := v.(type) {
		case float64:
			return x, true
		case string:
			f, err := strconv.ParseFloat(x, 64)
			return f, err == nil
		}
		return 0, false
	}
	fa, oka := num(a)
	fb, okb := num(b)
	switch {
	case oka && okb:
		return cmp.Compare(fa, fb)
	case oka:
		return -1
	case okb:
		return 1
	}
	return 0
}

// boardBuild grows one board page.
type boardBuild struct {
	ctx      context.Context
	b        *boardDef
	in       Input
	res      *v1.ListResponse
	included map[string]v1.Entity
	sub      *boardSubmit
}

// groupOf indexes the grouped read: a key "<swim>\x00<col>" to its group.
func (kb *boardBuild) groupOf() map[string]v1.ListGroup {
	out := map[string]v1.ListGroup{}
	for _, g := range kb.res.Meta.Groups {
		val := func(p string) string {
			if v := g.Key[p]; v != nil {
				return *v
			}
			return ""
		}
		swim := ""
		if kb.b.swim != "" {
			swim = val(kb.b.swim)
		}
		col := val(kb.b.groupKey())
		if kb.b.rel != "" && (col == "" || !slices.ContainsFunc(kb.b.board.Columns, func(c laneCfg) bool { return c.Value == col })) {
			col = otherLane
			if previous, ok := out["\x00"+otherLane]; ok {
				g.Total += previous.Total
				g.IDs = slices.Concat(previous.IDs, g.IDs)
				// Averages and other aggregates cannot be added across groups.
				g.Summaries = nil
			}
		}
		out[swim+"\x00"+col] = g
	}
	return out
}

func (kb *boardBuild) build() *halyard.Page {
	b := kb.b
	layout := vocab.BoardV1LayoutColumns
	if b.board.Layout == "wall" {
		layout = vocab.BoardV1LayoutWall
	}
	p := &halyard.Page{Title: orStr(b.board.Title, b.id), Lens: vocab.TypeBoardV1,
		Props: vocab.BoardV1{Layout: layout, Footer: b.board.Footer}.Encode(), Blocks: []halyard.Block{}}
	rows := map[string]*rowEntity{}
	for i := range kb.res.Data {
		rows[kb.res.Data[i].ID] = &kb.res.Data[i]
	}
	kb.sub.order = movableOrder(b.schema, kb.res.Meta.RelationOrder, kb.in.Target)
	if kb.sub.order != nil {
		kb.sub.neighbors = map[string][2]string{}
		kb.sub.cardLane = map[string]string{}
		kb.sub.last = map[string]string{}
	}
	groups := kb.groupOf()
	if b.board.Layout == "wall" && b.rel != "" && kb.in.Target.Read.AsOf == "" {
		kb.sub.partners = map[string]string{}
		kb.sub.linked = map[string]bool{}
		for _, g := range kb.res.Meta.Groups {
			if group := g.Key[b.rel]; group != nil && *group != "" {
				for _, id := range g.IDs {
					kb.sub.linked[id] = true
				}
			}
		}
	}
	cols := b.lanes(b.col, b.board.Columns)
	if b.plainWall() {
		cols = []laneCfg{{Value: "__wall__", Label: p.Title}}
		group := v1.ListGroup{Total: kb.res.Meta.Total}
		for _, row := range kb.res.Data {
			group.IDs = append(group.IDs, row.ID)
		}
		group.Total = max(group.Total, len(group.IDs))
		groups["\x00__wall__"] = group
	}
	if b.rel != "" {
		cols = slices.Clone(b.board.Columns)
		if g, ok := groups["\x00"+otherLane]; (ok && g.Total > 0) || b.board.Layout == "wall" {
			cols = append(cols, laneCfg{Value: otherLane, Label: T(kb.in, "Other")})
		}
	}
	swims := []laneCfg{{}}
	if b.swim != "" {
		swims = b.lanes(b.swim, b.board.Swimlanes)
	}
	classes := map[string]halyard.Class{}
	truncated := false
	for _, sw := range swims {
		groupStart, swimFirst := len(p.Markup), len(p.Blocks)
		for _, c := range cols {
			id := laneID(sw.Value, c.Value)
			kb.sub.lanes[id] = [2]string{c.Value, sw.Value}
			g, ok := groups[sw.Value+"\x00"+c.Value]
			lane := vocab.GroupV1{Count: 0, Collapsed: kb.collapsed(c), Summary: kb.emptySummary()}
			m := halyard.Markup{ID: id, Kind: vocab.TypeGroupV1, Decor: toneDecor(kb.cellTone(c.Value, sw.Value)),
				Label: orStr(c.Label, newValuesIn(b.schema, kb.in).Text(b.typ, b.col, c.Value))}
			if b.swim != "" {
				m.Parent = "swim:" + sw.Value
			}
			first := len(p.Blocks)
			if ok {
				lane.Count = int64(g.Total)
				lane.Summary = kb.summary(g.Summaries)
				truncated = truncated || g.Total > len(g.IDs)
				for _, rid := range g.IDs {
					e, ok := rows[rid]
					if !ok {
						continue
					}
					kb.sub.rows[rid] = e
					if kb.sub.partners != nil && (c.Value != otherLane || b.createGroup && !kb.sub.linked[rid] && len(e.Relations[b.rel]) == 0 && allowed(e, "update")) {
						kb.sub.partners[rid] = id
					}
					p.Blocks = append(p.Blocks, kb.card(e, c.Value, classes, cols, sw.Value))
				}
				if n := len(p.Blocks); n > first {
					m.Start, m.End = p.Blocks[first].ID, p.Blocks[n-1].ID
					kb.orderLane(id, p.Blocks[first:n], classes)
				}
			}
			m.Props = lane.Encode()
			p.Markup = append(p.Markup, m)
		}
		if b.swim != "" {
			grp := halyard.Markup{ID: "swim:" + sw.Value, Kind: vocab.TypeGroupV1, Label: orStr(sw.Label, orStr(newValuesIn(b.schema, kb.in).Text(b.typ, b.swim, sw.Value), T(kb.in, "(none)"))),
				Props: vocab.GroupV1{Count: -1}.Encode()}
			if n := len(p.Blocks); n > swimFirst {
				grp.Start, grp.End = p.Blocks[swimFirst].ID, p.Blocks[n-1].ID
			}
			p.Markup = slices.Insert(p.Markup, groupStart, grp)
		}
	}
	kb.orderActions(p)
	if len(classes) > 0 {
		p.Classes = classes
	}
	placeEmpty(p.Markup)
	leadText(p, "lead:header", T(kb.in, "About"), b.board.Header)
	kb.actions(p, truncated)
	kb.foldActions(p, cols)
	kb.wallActions(p)
	kb.laneCreateActions(p)
	kb.createActions(p)
	return p
}

// cellTone is the tone of a cell: its cell color when that stands for a
// state (stateTone), else the tone of the column value when its style
// means a state (Values.Tone). A color that only names a color gives
// none: lanes have no recognition color.
func (kb *boardBuild) cellTone(col, swim string) string {
	if kb.b.rel != "" {
		for _, c := range kb.b.board.Columns {
			if c.Value == col {
				return c.Tone
			}
		}
		return ""
	}
	if row, ok := kb.b.board.CellColors[col]; ok {
		if c, ok := row[swim]; ok {
			return stateTone(c)
		}
	}
	return newValuesIn(kb.b.schema, kb.in).Tone(kb.b.typ, kb.b.col, col)
}

// placeEmpty gives each empty markup an `at`: the first block of the next
// markup with blocks under the same parent, so an empty lane keeps its
// place among its siblings (core 4.2) instead of moving to the end.
func placeEmpty(ms []halyard.Markup) {
	for i := range ms {
		if !ms[i].Empty() {
			continue
		}
		for j := i + 1; j < len(ms); j++ {
			if ms[j].Parent == ms[i].Parent && ms[j].Start != "" {
				ms[i].At = ms[j].Start
				break
			}
		}
	}
}

// folded are the column values the reader folded or unfolded, from the
// query key `fold`: a fold flips the column's configured state.
func (kb *boardBuild) folded() []string { return nonEmpty(kb.in.Target.Query["fold"]) }

func (kb *boardBuild) collapsed(c laneCfg) bool {
	return c.Collapsed != slices.Contains(kb.folded(), c.Value)
}

// foldActions add a Collapse or Expand action to each lane: a link to the
// page with the column's `fold` flipped. The fold is in the path, so it
// holds on every client and survives a reload.
func (kb *boardBuild) foldActions(p *halyard.Page, cols []laneCfg) {
	t := kb.in.Target
	for _, m := range p.Markup {
		lane, ok := kb.sub.lanes[m.ID]
		if !ok {
			continue
		}
		col := lane[0]
		var c laneCfg
		for _, x := range cols {
			if x.Value == col {
				c = x
			}
		}
		q := cloneQuery(t.Query)
		folds := slices.DeleteFunc(slices.Clone(kb.folded()), func(v string) bool { return v == col })
		if !slices.Contains(kb.folded(), col) {
			folds = append(folds, col)
		}
		q["fold"] = folds
		if len(folds) == 0 {
			q.Del("fold")
		}
		label := T(kb.in, "Collapse")
		if kb.collapsed(c) {
			label = T(kb.in, "Expand")
		}
		p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "fold:" + m.ID, Label: label, To: queryWith(inSpace(t.Space, kb.b.entry("kanban", kb.b.id)), q),
			Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: m.ID}}})
	}
}

// createActions add the SPA's Create menu: one action per type the space
// offers (`create:` in the space config, as GET /_sidebar answers it).
func (kb *boardBuild) createActions(p *halyard.Page) {
	p.Actions = append(p.Actions, spaceCreateActions(kb.ctx, kb.in)...)
}

// card is the record@1 block of row e in column col. Its class lets it drop
// on the lanes its transitions allow, or on any lane without transitions.
func (kb *boardBuild) card(e *rowEntity, col string, classes map[string]halyard.Class, cols []laneCfg, swim string) halyard.Block {
	b := kb.b
	card := rec{Key: e.ID, Fields: []baseline.Field{}}
	vals := newValuesIn(b.schema, kb.in)
	var lk FieldLook
	for _, f := range b.board.CardFields {
		if fld, ok := kb.cardField(e, f, vals, &lk); ok {
			if !f.LabelShown() {
				fld.Label = ""
			}
			card.Fields = append(card.Fields, fld)
		}
	}
	card.look(lk)
	card.Thumb = vals.Thumb(b.typ, b.plural, e.ID, e.Properties)
	title := e.Title
	if b.board.CardTitle != "" {
		if s := strProp(e.Properties[b.board.CardTitle]); s != "" {
			title = s
		}
	}
	block := card.block(e.ID, recordTitle(kb.in, title, e.ID))
	if e.Versions != nil {
		block.V = e.Versions.Properties
	}
	if b.plainWall() {
		if kb.sub.order != nil {
			block.Class = classFor(classes, []string{"open"}, nil, true, b.typ)
		}
		return block
	}
	if !allowed(e, "update") || (b.col != "" && !fieldWritable(e, b.col)) {
		return block
	}
	drop := []string{"*"}
	if e.Transitions != nil {
		if ts, ok := (*e.Transitions)[b.col]; ok {
			drop = []string{}
			for _, tr := range ts {
				if tr.Allowed && slices.ContainsFunc(cols, func(c laneCfg) bool { return c.Value == tr.To }) {
					drop = append(drop, laneID(swim, tr.To))
				}
			}
			slices.Sort(drop)
		}
	}
	if len(drop) == 0 {
		return block
	}
	key := strings.Join(drop, ",")
	for id, c := range classes {
		if len(c.Actions) == 0 && strings.Join(c.Drop, ",") == key {
			block.Class = id
			return block
		}
	}
	id := "d" + strconv.Itoa(len(classes)+1)
	classes[id] = halyard.Class{Drop: drop, Select: b.typ}
	block.Class = id
	return block
}

// cardField is the field f of the card of e, as the SPA's card shows it:
// a property's display value, a relation's target titles or count, a
// related property, or the comment count. ok is false for a field with no
// value.
func (kb *boardBuild) cardField(e *rowEntity, f uiconf.KanbanCardField, vals Values,
	lk *FieldLook) (baseline.Field, bool) {
	b := kb.b
	label := f.Label
	switch {
	case f.Busy != "":
		text := busyText(e.Busy)
		if f.LabelShown() {
			label = orStr(label, T(kb.in, "Busy"))
		} else {
			label = ""
		}
		return baseline.Field{Label: label, Value: text}, text != ""
	case f.Comments:
		if e.CommentCount == nil {
			return baseline.Field{}, false
		}
		return baseline.Field{Label: orStr(label, T(kb.in, "Comments")), Value: strconv.Itoa(*e.CommentCount)}, true
	case f.Relation != "" && f.Property != "":
		text := kb.relatedText(e, f, vals)
		return baseline.Field{Label: orStr(label, f.DisplayLabel()), Value: text}, text != ""
	case f.Relation != "":
		text := calendarRelationText(kb.in.Lang, *e, f, b.schema, kb.included)
		return baseline.Field{Field: f.Relation, Label: orStr(label, relationLabel(b.schema, f)), Value: text}, text != ""
	case f.Property != "":
		if label == "" {
			label = b.label(listColumn{Property: f.Property})
		}
		fld := vals.Field(b.typ, f.Property, label, e.Properties[f.Property], lk)
		return fld, fld.Value != ""
	}
	return baseline.Field{}, false
}

// relatedText is the property f.Property of each target of f's relation,
// read from the targets rela included, joined.
func (kb *boardBuild) relatedText(e *rowEntity, f uiconf.KanbanCardField, vals Values) string {
	key := f.Relation
	if f.Direction.IsIncoming() {
		key = f.Relation + "_inverse"
		if rt, ok := kb.b.schema.Relations[f.Relation]; ok && rt.Inverse != nil && rt.Inverse.ID != "" {
			key = rt.Inverse.ID
		}
	}
	var out []string
	for _, id := range e.Relations[key] {
		t, ok := kb.included[id]
		if !ok {
			continue
		}
		if s := vals.Text(t.Type, f.Property, t.Properties[f.Property]); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

// relationLabel is the label of a relation field without one: the
// relation's label in the schema (its inverse label for an incoming
// field), else the relation name.
func relationLabel(schema *v1.Schema, f uiconf.KanbanCardField) string {
	if rt, ok := schema.Relations[f.Relation]; ok {
		if f.Direction.IsIncoming() && rt.Inverse != nil && rt.Inverse.Label != "" {
			return rt.Inverse.Label
		}
		if !f.Direction.IsIncoming() && rt.Label != "" {
			return rt.Label
		}
	}
	return humanize(f.Relation)
}

// sortFields are the properties a board sorts its cards by: scalar properties,
// with the title and card fields first. A query
// read offers only those its query sorts by.
func (b *boardDef) sortFields() []string {
	out := []string{}
	if t := orStr(b.board.CardTitle, b.def.Primary); t != "" {
		out = append(out, t)
	}
	for _, f := range b.board.CardFields {
		if f.Property != "" && f.Relation == "" && !slices.Contains(out, f.Property) {
			out = append(out, f.Property)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(b.def.Properties)) {
		if !slices.Contains(out, key) {
			out = append(out, key)
		}
	}
	return slices.DeleteFunc(out, func(key string) bool {
		prop := b.def.Properties[key]
		return prop.List || prop.Type == "file" || !b.named.sorts(key)
	})
}

// fieldWritable reports whether rela leaves field of e writable.
func fieldWritable(e *rowEntity, field string) bool {
	if e.FieldAffordances == nil {
		return true
	}
	fa, ok := (*e.FieldAffordances)[field]
	return !ok || fa.Writable == nil || *fa.Writable
}

func (kb *boardBuild) actions(p *halyard.Page, truncated bool) {
	b, t := kb.b, kb.in.Target
	self := func(q url.Values) string { return queryWith(inSpace(t.Space, b.entry("kanban", b.id)), q) }
	p.Actions = append(p.Actions, inPanel(halyard.Action{Kind: halyard.KindOpen,
		ID: "open", Label: T(kb.in, "Open"),
		Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}},
		To:    viewEntityPattern(t, b.typ),
	}))
	if b.plainWall() {
		page := max(1, kb.res.Meta.Page)
		for _, link := range []struct {
			id, label string
			n         int
			show      bool
		}{{"prev", "Previous", page - 1, page > 1}, {"next", "Next", page + 1, kb.res.Meta.HasMore}} {
			if !link.show {
				continue
			}
			q := cloneQuery(t.Query)
			q.Set("page", strconv.Itoa(link.n))
			p.Actions = append(p.Actions, pageNav(link.id, T(kb.in, link.label), self(q)))
		}
		truncated = false
	}
	if !b.plainWall() || kb.sub.order != nil {
		var touches []string
		if !b.plainWall() {
			touches = []string{b.groupKey()}
		}
		if b.swim != "" {
			touches = append(touches, b.swim)
		}
		var props map[string]any
		if kb.sub.order != nil {
			props = map[string]any{"order": "manual"}
		}
		if len(kb.sub.partners) > 0 {
			if props == nil {
				props = map[string]any{}
			}
			var onto []string
			for _, block := range p.Blocks {
				if kb.sub.partners[block.ID] != "" {
					onto = append(onto, block.ID)
				}
			}
			props["onto"] = onto
		}
		p.Actions = append(p.Actions, halyard.Action{
			Props: props,
			ID:    "move", Label: T(kb.in, "Move"), Kind: halyard.KindSubmit, Touches: touches, Many: !b.plainWall(),
			Scope: halyard.Scope{Level: halyard.LevelGesture, Gesture: halyard.GestureDrop,
				Target: &halyard.Target{Selector: map[string]string{"kind": vocab.TypeGroupV1}}},
		})
	}
	if b.board.QuickAdd {
		kb.laneForms(p)
	}
	kb.addColumnForm(p)
	if b.board.CreateForm != "" {
		p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "new", Label: T(kb.in, "New"), Weight: "main", Key: "n",
			Scope: halyard.Scope{Level: halyard.LevelPage},
			To:    inSpace(t.Space, EntryPath("form", b.board.CreateForm)), Intent: "task"})
	}
	p.Actions = append(p.Actions, queryFormAction("filter", T(kb.in, "Filter"), self(kb.formBase()), kb.queryForm()))
	if per := atoiOr(t.Query.Get("cards"), boardPerGroup); truncated && per < boardMaxPerGroup {
		q := cloneQuery(t.Query)
		q.Set("cards", strconv.Itoa(min(per*2, boardMaxPerGroup)))
		p.Actions = append(p.Actions, pageNav("more", T(kb.in, "Show more cards"), self(q)))
	}
}

// formBase is the query the filter form's `to` keeps: the world, the
// folded lanes and the cards per lane, which the form does not set.
func (kb *boardBuild) formBase() url.Values {
	t := kb.in.Target
	q := worldOnly(t.Read.World)
	if q == nil {
		q = url.Values{}
	}
	for _, k := range []string{"fold", "cards"} {
		if v := t.Query[k]; len(v) > 0 {
			q[k] = slices.Clone(v)
		}
	}
	if len(q) == 0 {
		return nil
	}
	return q
}

// queryForm is the board's toolbar, as the SPA's: a search, a sort over
// the title and the card's property fields, and the filter controls.
func (kb *boardBuild) queryForm() []formInput {
	b, q := kb.b, kb.in.Target.Query
	form := []formInput{{Name: "q", Label: Tf(kb.in, "Search %s", pluralCaption(b.def.LabelPlural, b.plural)),
		Type: "text", Value: q.Get("q")}}
	sortIn := formInput{Name: "sort", Label: T(kb.in, "Sort"), Type: "choice", Value: "",
		Choices: []choice{{Value: "", Label: T(kb.in, "Default")}}}
	for _, f := range b.sortFields() {
		label := b.label(listColumn{Property: f})
		for _, cf := range b.board.CardFields {
			if cf.Property == f && cf.Relation == "" && cf.Label != "" {
				label = cf.Label
			}
		}
		sortIn.Choices = append(sortIn.Choices,
			choice{Value: f, Label: Tf(kb.in, "%s ascending", label)},
			choice{Value: "-" + f, Label: Tf(kb.in, "%s descending", label)})
		if s := q.Get("sort"); s == f || s == "-"+f {
			sortIn.Value = s
		}
	}
	if len(sortIn.Choices) > 1 {
		form = append(form, sortIn)
	}
	return append(form, filterInputs(kb.in.Lang, &b.listDef, b.board.Filters, q)...)
}

func (kb *boardBuild) canLinkLane() bool {
	b := kb.b
	form, ok := configForm(kb.in.Config, b.board.CreateForm)
	if !ok || form.edit || form.typ != b.typ {
		return false
	}
	for _, step := range form.steps {
		for _, link := range step.relations {
			if link.relation == b.rel && link.direction != "incoming" && (link.targetType == "" || link.targetType == b.target) {
				return true
			}
		}
	}
	return false
}

// laneCreateActions add the SPA's "+ Add" to each lane of a board with a
// create form: the form with the lane's column (and swimlane) value set.
// For a relation lane the form must expose the link so it can be changed.
func (kb *boardBuild) laneCreateActions(p *halyard.Page) {
	b, t := kb.b, kb.in.Target
	if b.board.CreateForm == "" || b.plainWall() || (b.rel != "" && !kb.canLinkLane()) {
		return
	}
	for _, m := range p.Markup {
		lane, ok := kb.sub.lanes[m.ID]
		if !ok {
			continue
		}
		q := url.Values{}
		if b.rel == "" {
			q.Set(formSetPrefix+b.col, lane[0])
		} else if lane[0] != otherLane {
			q.Set(relPrefillKey, relPrefill(b.schema, b.rel, false, b.target, lane[0]))
		}
		if b.swim != "" && lane[1] != "" {
			q.Set(formSetPrefix+b.swim, lane[1])
		}
		if w := t.Read.World; w != "" {
			q.Set("world", w)
		}
		p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "new:" + m.ID, Label: T(kb.in, "Add"),
			Help: T(kb.in, "Create an item in this lane"), Intent: "task",
			To:    queryWith(inSpace(t.Space, EntryPath("form", b.board.CreateForm)), q),
			Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: m.ID}}})
	}
}

// boardSubmit performs the actions of one built board.
type boardSubmit struct {
	partners       map[string]string
	linked         map[string]bool
	order          *relationOrder
	neighbors      map[string][2]string
	cardLane, last map[string]string
	wall           map[string]wallChange
	api            API
	b              *boardDef
	rows           map[string]*rowEntity
	lanes          map[string][2]string // lane id to column and swimlane value
	world          string
}

func (bs *boardSubmit) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	if w, ok := bs.wall[a.ID]; ok {
		return w.submit(ctx, bs.api, s)
	}
	switch a.ID {
	case cardEarlier, cardLater:
		pair := bs.neighbors[s.Subject]
		if a.ID == cardEarlier && pair[0] != "" {
			return bs.order.move(ctx, bs.api, s.Subject, pair[0], "")
		}
		if a.ID == cardLater && pair[1] != "" {
			return bs.order.move(ctx, bs.api, s.Subject, "", pair[1])
		}
		return unknownSubject(langOf(ctx), s.Subject), nil
	case "move":
		if _, present := s.Values["onto"]; present {
			return bs.groupOnto(ctx, s)
		}
		if bs.b.plainWall() {
			before, _ := s.Values["before"].(string)
			return bs.dropAt(ctx, s, before)
		}
		if len(s.Subjects) > 0 {
			return bs.moveMany(ctx, s)
		}
		if before, ok := s.Values["before"].(string); ok && bs.order != nil {
			return bs.dropAt(ctx, s, before)
		}
		return bs.move(ctx, s)
	case actAddGroup:
		return bs.addGroup(ctx, s)
	case actAddCol:
		return bs.addColumn(ctx, s)
	}
	if strings.HasPrefix(a.ID, actLaneAdd) {
		lane, _ := a.Props["lane"].(string)
		return bs.add(ctx, lane, s)
	}
	return unknownSubject(langOf(ctx), s.Subject), nil
}

// move writes the column (and swimlane) value of the lane a card lands on,
// with the tokens the client saw.
func (bs *boardSubmit) move(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	e, ok := bs.rows[s.Subject]
	lane, laneOK := bs.lanes[s.Target]
	if !ok || !laneOK {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	if bs.b.rel != "" {
		return bs.moveRelation(ctx, s, e, lane[0])
	}
	props := map[string]any{bs.b.col: lane[0]}
	touched := []string{bs.b.col}
	if bs.b.swim != "" {
		props[bs.b.swim] = lane[1]
		touched = append(touched, bs.b.swim)
	}
	pre := map[string]string{}
	for _, f := range touched {
		have := ""
		if e.Versions != nil {
			have = e.Versions.Properties[f]
		}
		t, sent := s.Preconditions[f]
		if have != "" && (!sent || t == "") {
			return Refused(halyard.Problem{Code: halyard.CodeStale, Path: "/fields/" + f, Subject: s.Subject,
				Detail: T(ctx, "The submit lacks the version you saw. Reload the page and try again.")}), nil
		}
		if sent {
			pre[f] = t
		}
	}
	var res rowEntity
	if err := bs.api.Do(ctx, http.MethodPatch, apiPath(worldOnly(bs.world), bs.b.plural, rowAddr(e)),
		patchOf(props, pre), &res); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, res.Warnings), nil
}

// moveMany moves every card of a bulk drop to the target lane (core 6.8),
// each with its own preconditions. A card that is not on the board refuses
// the whole drop; a card rela refuses is a warning, and the rest are stored.
func (bs *boardSubmit) moveMany(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	if len(s.Subjects) > maxBulk {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Detail: T(ctx, "Select between 1 and 500 cards.")}), nil
	}
	seen := map[string]bool{}
	for _, id := range s.Subjects {
		if _, ok := bs.rows[id]; !ok || seen[id] {
			return unknownSubject(langOf(ctx), id), nil
		}
		seen[id] = true
	}
	out := &halyard.Outcome{Outcome: halyard.Stored}
	stored := 0
	for _, id := range s.Subjects {
		one, err := bs.move(ctx, &halyard.Submit{Path: s.Path, Action: s.Action, Subject: id, Target: s.Target,
			Preconditions: s.SubjectPreconditions[id]})
		if err != nil {
			return nil, err
		}
		if one.Outcome == halyard.Refused {
			out.Warnings = append(out.Warnings, one.Refused...)
			continue
		}
		stored++
		out.Warnings = append(out.Warnings, one.Warnings...)
	}
	if stored == 0 {
		return Refused(out.Warnings...), nil
	}
	return out, nil
}

// laneRelation is the relation write that puts a card in lane: a link to
// the lane's target, or no link for the Other lane.
func (bs *boardSubmit) laneRelation(lane string) map[string]relationsUpdate {
	data := []v1.ResourceIdentifier{}
	if lane != otherLane {
		data = append(data, v1.ResourceIdentifier{Type: bs.b.target, ID: lane})
	}
	return map[string]relationsUpdate{bs.b.rel: {Data: &data}}
}

// moveRelation moves a card of a `columns_from` board: it links the card to
// the target of the lane it lands on.
func (bs *boardSubmit) moveRelation(ctx context.Context, s *halyard.Submit, e *rowEntity,
	lane string) (*halyard.Outcome, error) {
	res, err := patchEntity(ctx, bs.api, bs.b.plural, rowAddr(e), entityPatch{Relations: bs.laneRelation(lane)})
	if err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, res.Warnings), nil
}

// add creates a card in the lane the quick add was made in.
func (bs *boardSubmit) add(ctx context.Context, id string, s *halyard.Submit) (*halyard.Outcome, error) {
	lane, ok := bs.lanes[id]
	if !ok {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	title, _ := s.Values["title"].(string)
	title = strings.TrimSpace(title)
	if title == "" {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/title", Subject: s.Subject,
			Detail: T(ctx, "A title is required.")}), nil
	}
	titleProp := orStr(bs.b.board.CardTitle, "title")
	body := createBody{Properties: map[string]any{titleProp: title}}
	if bs.b.rel != "" {
		body.Relations = bs.laneRelation(lane[0])
	} else if bs.b.col != "" {
		body.Properties[bs.b.col] = lane[0]
	}
	if bs.b.swim != "" && lane[1] != "" {
		body.Properties[bs.b.swim] = lane[1]
	}
	var res rowEntity
	if err := bs.api.Do(ctx, http.MethodPost, apiPath(worldOnly(bs.world), bs.b.plural),
		body, &res); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, res.Warnings), nil
}

// summaryLabels are the SPA's default labels of the summary functions.
var summaryLabels = map[string]string{"count": "Count", "sum": "Total", "avg": "Average", "min": "Minimum", "max": "Maximum"}

// emptySummary is the summary of a lane rela returned no group for: no
// rows, so a count and a sum are 0 and the others have no value, as in
// the SPA.
func (kb *boardBuild) emptySummary() string {
	if kb.b.swim != "" || len(kb.b.board.Summaries) == 0 {
		return ""
	}
	sums := make([]v1.GroupSummary, len(kb.b.board.Summaries))
	for i, sm := range kb.b.board.Summaries {
		sums[i] = v1.GroupSummary{Function: sm.Function, Property: sm.Property}
		if sm.Function == "count" || sm.Function == "sum" {
			sums[i].Value = "0"
		}
	}
	return kb.summary(sums)
}

// summary formats rela's summaries of a lane as the SPA's column summary
// lines, one per summary: "Label: value", marked partial when rela left
// out values hidden from the user.
func (kb *boardBuild) summary(sums []v1.GroupSummary) string {
	if len(sums) == 0 {
		return ""
	}
	vals := newValuesIn(kb.b.schema, kb.in)
	lines := make([]string, 0, len(sums))
	for i, sm := range sums {
		label := T(kb.in, summaryLabels[sm.Function])
		if i < len(kb.b.board.Summaries) && kb.b.board.Summaries[i].Label != "" {
			label = kb.b.board.Summaries[i].Label
		}
		value := "–"
		if sm.Value != "" {
			value = vals.Text(kb.b.typ, sm.Property, sm.Value)
		}
		line := orStr(label, sm.Function) + ": " + value
		if sm.Partial {
			line += " (partial)"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
