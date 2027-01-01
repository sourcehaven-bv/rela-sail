package pages

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// The list page (S4): /list/<id> as a `table@1` page. Its query holds the
// reader's choices, which a query form sets:
//
//	q          free text
//	sort       a sortable column, "-" before it for descending
//	page       the page, from 1
//	filter_<k> a filter control's value; repeated for a multi-select. A
//	           property of the list's type without a control takes one
//	           value, as a dashboard matrix cell links to its rows.
//	deleted    the row just deleted, for its undo
//
// The mapper forwards them to GET /{plural}?list_id=<id>. rela applies the
// list's `condition:` through list_id; the list's static `filters:` and its
// `query_scope` travel on the read as filter[...] and query_scope params,
// as the SPA sends them (listBaseParams), because rela does not apply them
// for a list_id.

// rowEntity is one row of a list read.
type rowEntity = v1.Entity

// rowAddr is the address of the face row e shows, for a write. rela
// refuses a write on a bare id of a faced type (face_required), so a write
// names the face its world resolved, else the one its self link names.
func rowAddr(e *rowEntity) string {
	if e.World != nil && e.World.Face != "" {
		return e.ID + "@" + e.World.Face
	}
	return viewEntityRef(*e)
}

// listPageSize is the page size of a list that sets none, as in the SPA.
const listPageSize = 50

// maxListPageSize caps a configured page size.
const maxListPageSize = 500

// listQueryKeys are the Halyard query keys a list page reads besides the
// filter_ keys; the query form must not reuse them in its `to`.
var listQueryKeys = []string{"q", "sort", "page", "deleted"}

// listDef is the config list with what the page needs of the schema.
type listDef struct {
	options                *listOptions
	preferredSort, density string
	excerpt                bool
	id                     string
	cfg                    v1.List
	typ                    string
	plural                 string
	def                    v1.EntityType
	schema                 *v1.Schema
	// static are the view's configured `filters:`; scope is its
	// `query_scope`. Both go on every read of its rows.
	static []staticFilter
	scope  string
	// named is set when the rows come from a rela named query (a ui.sail
	// screen) rather than a configured list or board.
	named           *namedRead
	relationOptions map[string][]choice
}

// staticFilter is one configured `filters:` entry of a list or board.
type staticFilter struct {
	Property, Operator, Value string
}

// apiOperators maps a config filter operator to rela's filter param
// operator, as the SPA's OPERATOR_MAP does. An operator not in the map is
// passed through, so rela refuses it rather than the mapper guessing.
var apiOperators = map[string]string{
	"=": "eq", "==": "eq", "!=": "ne", ">": "gt", ">=": "gte", "<": "lt", "<=": "lte", "~": "contains", "in": "in",
}

// setStatic adds the static filters fs and the query scope to rq. Two
// filters with the same property and operator join with a comma, as in the
// SPA. An entry without a property, operator or value is skipped, as the
// SPA skips it.
func setStatic(rq url.Values, fs []staticFilter, scope string) {
	for _, f := range fs {
		if f.Property == "" || f.Operator == "" || f.Value == "" {
			continue
		}
		op, ok := apiOperators[f.Operator]
		if !ok {
			op = f.Operator
		}
		key := "filter[" + f.Property + "][" + op + "]"
		if have := rq.Get(key); have != "" {
			rq.Set(key, have+","+f.Value)
		} else {
			rq.Set(key, f.Value)
		}
	}
	if scope != "" {
		rq.Set("query_scope", scope)
	}
}

// setPageScope copies the page tab scope (scope_page, scope_tab, anchor)
// from the view query q to the read rq. rela resolves the tab's relation
// and direction from config and keeps only the rows the anchor reaches, so
// a list or board on an entity page's tab shows that entity's rows.
func setPageScope(rq, q url.Values) {
	for _, k := range []string{"scope_page", "scope_tab", "anchor"} {
		if v := q.Get(k); v != "" {
			rq.Set(k, v)
		}
	}
}

// staticParams are the static filters fs as rela's filter params, keyed by
// param, for a scope descriptor's `filters`.
func staticParams(fs []staticFilter) map[string]string {
	rq := url.Values{}
	setStatic(rq, fs, "")
	if len(rq) == 0 {
		return nil
	}
	out := make(map[string]string, len(rq))
	for k := range rq {
		out[k] = rq.Get(k)
	}
	return out
}

// loadList loads configured list in.Args["id"], reading its rows through the
// query of the screen that replaces it, if any.
func loadList(ctx context.Context, in Input) (*listDef, error) {
	l, err := configuredList(ctx, in)
	if err != nil {
		return nil, err
	}
	l.readBy(replacingRead(in, "list", l.id))
	return l, nil
}

// configuredList is list in.Args["id"] as app.yaml configures it.
func configuredList(ctx context.Context, in Input) (*listDef, error) {
	if in.Config == nil {
		return nil, server.ErrNotFound
	}
	id := in.Args["id"]
	l, ok := in.Config.Lists[id]
	if !ok {
		return nil, server.ErrNotFound
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return nil, ReadError(err)
	}
	def, ok := schema.Entities[l.EntityType]
	if !ok || def.Plural == "" {
		return nil, server.ErrNotFound
	}
	var static []staticFilter
	for _, f := range l.Filters {
		static = append(static, staticFilter(f))
	}
	return &listDef{excerpt: in.Sail.List(id).Preview == "body", id: id, cfg: l, typ: l.EntityType, plural: def.Plural, def: def, schema: schema,
		static: static, scope: l.QueryScope}, nil
}

// colKey is the field key of column c: its property or relation.
func colKey(c listColumn) string {
	if c.Busy != "" {
		return "busy:" + c.Busy
	}
	if c.Face {
		return "_face"
	}
	if c.Relation != "" {
		return c.Relation
	}
	return c.Property
}

// listColumn is the element type of the config's columns.
type listColumn = struct {
	Busy      string
	Face      bool
	Property  string
	Relation  string
	Direction string
	Label     string
	Sortable  bool
	Widget    string
	On, Off   string
	Other     string
}

// columns are the list's columns in the shape the page uses.
func (l *listDef) columns() []listColumn {
	out := make([]listColumn, 0, len(l.cfg.Columns))
	for _, c := range l.cfg.Columns {
		out = append(out, listColumn{
			Busy: c.Busy, Face: c.Face, Property: c.Property, Relation: c.Relation, Direction: string(c.Direction), Label: c.Label,
			Sortable: c.Sortable, Widget: c.Widget, On: c.On, Off: c.Off, Other: c.Other,
		})
	}
	return out
}

// label is the heading of column c.
func (l *listDef) label(c listColumn) string {
	if c.Label != "" {
		return c.Label
	}
	if p, ok := l.def.Properties[c.Property]; ok && p.Label != "" {
		return p.Label
	}
	if c.Relation != "" && l.schema != nil {
		if rt, ok := l.schema.Relations[c.Relation]; ok && rt.Label != "" {
			return rt.Label
		}
	}
	return humanize(colKey(c))
}

// choicesOf are the allowed values of property name: its enum values or
// those of its custom type.
func (l *listDef) choicesOf(name string) []string {
	p, ok := l.def.Properties[name]
	if !ok {
		return nil
	}
	if len(p.Values) > 0 {
		return p.Values
	}
	if t, ok := l.schema.Types[p.Type]; ok {
		return t.Values
	}
	return nil
}

// tableColumns are the columns the table shows: all but the title, which
// is the row's label, and the column the list groups by, which the group
// headings show.
func (l *listDef) tableColumns() []listColumn {
	var out []listColumn
	g := l.groupProp()
	for _, c := range l.columns() {
		if c.Relation == "" && (c.Property == "title" || (c.Property != "" && c.Property == l.def.Primary) || (g != "" && c.Property == g && !l.relativeGroup())) {
			continue
		}
		if gb := l.cfg.GroupBy; gb != nil && gb.Relation != "" && c.Relation == gb.Relation {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (l *listDef) filterControls() []filterControl {
	out := make([]filterControl, 0, len(l.cfg.FilterControls))
	for _, fc := range l.cfg.FilterControls {
		out = append(out, filterControl{Property: fc.Property, Relation: fc.Relation, Direction: string(fc.Direction), Label: fc.Label})
	}
	if l.named != nil {
		out = l.named.controls(out)
	}
	return out
}

func (l *listDef) isToggle(c listColumn) bool {
	return c.Property != "" && (c.Widget == "toggle" || c.Widget == "switch")
}

// restQuery is the GET query of the rows for the Halyard query q.
func (l *listDef) restQuery(q url.Values, world string) url.Values {
	rq := url.Values{"list_id": {l.id}}
	if l.named == nil { // a named query has its own filters and scope
		setStatic(rq, l.static, l.scope)
	}
	setPageScope(rq, q)
	size := l.cfg.PageSize
	if size <= 0 {
		size = listPageSize
	}
	if l.grouped() {
		// A grouped list is not paged for the reader: readAll reads every
		// row up to max_rows in pages of groupReadSize, so no section is
		// cut in half (uiconf.ListGroupBy).
		size = groupReadSize
	} else if p := atoiOr(q.Get("page"), 1); p > 1 {
		rq.Set("page", strconv.Itoa(p))
	}
	if l.excerpt {
		rq.Set("include_content", "true")
	}
	rq.Set("per_page", strconv.Itoa(min(size, maxListPageSize)))
	if slices.ContainsFunc(l.cfg.Columns, func(c v1ListColumn) bool { return c.Relation != "" }) ||
		(l.cfg.GroupBy != nil && l.cfg.GroupBy.Relation != "") {
		// The titles of related rows, for relation columns and groups.
		rq.Set("include", "*")
	}
	for _, c := range l.cfg.Columns {
		if c.Busy != "" {
			rq.Set("busy", c.Busy)
			break
		}
	}
	sort := l.sortParam(q)
	if sort != "" {
		rq.Set("sort", sort)
	}
	if l.named != nil && (l.cfg.Order == "manual" || l.cfg.GroupBy.Computed()) {
		rq.Set("presentation_list", l.id)
	}
	if l.cfg.Order == "manual" && q.Get("sort") == "" {
		rq.Set("manual_order", "1")
	}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		rq.Set("q", s)
	}
	l.applyControls(rq, q, l.filterControls())
	l.linkFilters(rq, q)
	var toggles []string
	for _, c := range l.columns() {
		if l.isToggle(c) {
			toggles = append(toggles, c.Property)
		}
	}
	if len(toggles) > 0 {
		rq.Set("field_verdicts", strings.Join(toggles, ","))
	}
	if world != "" {
		rq.Set("world", world)
	}
	return l.named.apply(rq)
}

// linkFilters adds to rq the filters of q that have no control, such as those
// of a link. Every one counts: leaving one out shows more rows than asked.
func (l *listDef) linkFilters(rq, q url.Values) {
	for k, vals := range q {
		p, ok := strings.CutPrefix(k, "filter_")
		if _, known := l.def.Properties[p]; !ok || !known || l.pinned(p) || rq.Has("filter["+p+"]") || rq.Has("filter["+p+"][in]") {
			continue
		}
		switch vals = nonEmpty(vals); len(vals) {
		case 0:
		case 1:
			rq.Set("filter["+p+"]", vals[0])
		default:
			rq.Set("filter["+p+"][in]", strings.Join(vals, ","))
		}
	}
}

// sortParam is rela's sort for the query: the reader's sort when it names
// a sortable column, else the list's default sort, with the group property
// first on a grouped list.
func (l *listDef) sortParam(q url.Values) string {
	var parts []string
	if s := orStr(q.Get("sort"), l.preferredSort); s != "" && l.sortable(strings.TrimPrefix(s, "-")) {
		parts = append(parts, s)
	} else {
		for _, s := range l.defaultSort() {
			p := s.Property
			if s.Direction == "desc" {
				p = "-" + p
			}
			parts = append(parts, p)
		}
	}
	// The sections order the rows themselves, so a query that cannot sort by
	// the group property loses only which rows come before max_rows.
	if g := l.groupProp(); g != "" && l.named.sorts(g) && !slices.ContainsFunc(parts, func(p string) bool {
		return strings.TrimPrefix(p, "-") == g
	}) {

		parts = append([]string{g}, parts...)
	}
	return strings.Join(parts, ",")
}

// defaultSort is the list's configured sort. A query read keeps what its
// query allows of it; when that is nothing and the list is grouped, it uses
// the query's own sort, which the group property would otherwise replace.
func (l *listDef) defaultSort() []uiconf.SortSpec {
	out := slices.DeleteFunc(slices.Clone(l.cfg.Sort), func(s uiconf.SortSpec) bool { return !l.named.sorts(s.Property) })
	if len(out) == 0 && l.named != nil && l.groupProp() != "" {
		return l.named.def.Sort
	}
	return out
}

// sortable reports whether the reader may sort by prop: a sortable column
// that the read can sort by.
func (l *listDef) sortable(prop string) bool {
	return slices.ContainsFunc(l.columns(), func(c listColumn) bool { return c.Sortable && c.Property == prop }) &&
		l.named.sorts(prop)
}

// grouped reports whether the list has a group_by.
func (l *listDef) grouped() bool { return l.cfg.GroupBy != nil }

// groupProp is the property a grouped list groups by; empty for none.
func (l *listDef) groupProp() string {
	if l.cfg.GroupBy == nil {
		return ""
	}
	return l.cfg.GroupBy.Property
}

func nonEmpty(vs []string) []string {
	out := vs[:0:0]
	for _, v := range vs {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func buildList(ctx context.Context, in Input) (Built, error) {
	lb, path, err := makeList(ctx, in)
	if err != nil {
		return Built{}, err
	}
	return listBuilt(lb, path, in), nil
}

// listBuilt is the Built of list page lb whose rows read at path.
func listBuilt(lb *listBuild, path string, in Input) Built {
	b := Built{Page: withPanel(lb.page, in.Target), Submit: lb.sub.submit}
	// rela refuses a live subscription with q (livepath.go), so a search
	// watches the rows without q; each frame builds the page again, which
	// reads with q and so filters again.
	if lb.sub.restQuery.Get("q") != "" {
		rq := cloneQuery(lb.sub.restQuery)
		rq.Del("q")
		path = apiPath(rq, lb.l.plural)
	}
	b.Live = []uihost.LiveSub{{Key: "rows", Path: path}}
	return b
}

// makeList reads and builds the list page at in, and returns the GET path
// of its rows.
func makeList(ctx context.Context, in Input) (*listBuild, string, error) {
	l, err := loadList(ctx, in)
	if err != nil {
		return nil, "", err
	}
	return makeListOf(ctx, in, l)
}

// makeListOf reads and builds the list page of l.
func makeListOf(ctx context.Context, in Input, l *listDef) (*listBuild, string, error) {
	t := in.Target
	l.prepareOptions(ctx, in)
	rq := l.restQuery(t.Query, t.Read.World)
	if !l.grouped() && l.orderedTab(in) {
		rq.Del("sort")
	}
	path := apiPath(rq, l.plural)
	res, err := getJSON[listRead](ctx, in.API, path)
	if err != nil {
		return nil, "", ReadError(err)
	}
	if l.grouped() {
		if err := l.readRest(ctx, in.API, res, l.restQuery(t.Query, t.Read.World)); err != nil {
			return nil, "", ReadError(err)
		}
	}
	lb := &listBuild{vals: newValuesIn(l.schema, in), l: l, in: in, res: res, page: &halyard.Page{Title: orStr(l.cfg.Title, l.id), Lens: vocab.TypeTableV1}}
	l.loadRelationOptions(ctx, in, l.filterControls())
	lb.loadPiles(ctx)
	for i := range res.Data {
		if allowed(&res.Data[i], "delete") {
			lb.me = currentPerson(ctx, in.API)
			break
		}
	}
	lb.build()
	lb.sub.restQuery = rq
	lb.page.Actions = append(lb.page.Actions, spaceCreateActions(ctx, in)...)
	return lb, path, nil
}

// groupReadSize is the page size a grouped list reads in; rela serves at
// most 100 rows a page, as the SPA's listAllEntities reads.
const groupReadSize = 100

// maxGroupPages bounds the reads of one grouped list.
const maxGroupPages = 20

// readRest reads the pages after the first of a grouped list into res, up
// to max_rows, as the SPA's listAllEntities. HasMore stays set when rows
// remain, so the group counts say they are unknown.
func (l *listDef) readRest(ctx context.Context, api API, res *listRead, rq url.Values) error {
	limit := l.cfg.GroupBy.MaxRows
	if limit <= 0 {
		limit = maxListPageSize
	}
	for page := 2; res.Meta.HasMore && len(res.Data) < limit && page <= maxGroupPages; page++ {
		rq.Set("page", strconv.Itoa(page))
		next, err := getJSON[listRead](ctx, api, apiPath(rq, l.plural))
		if err != nil {
			return err
		}
		res.Data = append(res.Data, next.Data...)
		for k, v := range next.Included {
			if res.Included == nil {
				res.Included = map[string]v1.Entity{}
			}
			res.Included[k] = v
		}
		res.Meta.HasMore = next.Meta.HasMore
		if len(next.Data) == 0 {
			break
		}
	}
	if len(res.Data) > limit {
		res.Data, res.Meta.HasMore = res.Data[:limit], true
	}
	return nil
}

// listRead is a list read with the rows its include named.
type listRead struct {
	v1.ListResponse
	Included map[string]v1.Entity `json:"included,omitempty"`
}

// v1ListColumn is a configured list column.
type v1ListColumn = uiconf.ListColumn

// listBuild grows one list page.
type listBuild struct {
	me   *meResponse
	vals Values
	l    *listDef
	in   Input
	res  *listRead
	page *halyard.Page
	sub  *listSubmit
	// pileIn is the input of the "Add to stack" action; nil without piles.
	pileIn *formInput
}

func (lb *listBuild) createPath(q url.Values) string {
	if lb.in.Sail.List(lb.l.id).AfterCreate == "open" {
		q.Set("after_create", "open")
	}
	return queryWith(inSpace(lb.in.Target.Space, EntryPath("form", lb.l.cfg.CreateForm)), q)
}

func (lb *listBuild) here() string { return lb.in.Target.Query.Get("deleted") }

// selfPath is the page's own path with q.
func (lb *listBuild) selfPath(q url.Values) string {
	return queryWith(inSpace(lb.in.Target.Space, lb.l.entry("list", lb.l.id)), q)
}

// Inline choices need the same recognition colors as named types. Keep
// explicitly configured looks and use the schema order for other choices.
func (lb *listBuild) propertyCell(e *v1.Entity, c listColumn, lk *FieldLook) baseline.Field {
	before := len(lk.Looks)
	f := lb.vals.Field(lb.l.typ, c.Property, lb.l.label(c), e.Properties[c.Property], lk)
	if (len(lk.Looks) == before || lk.Looks[before].Color == nil) && f.Value != "" {
		prop := lb.l.def.Properties[c.Property]
		values := propValues(lb.l.schema, prop)
		if !prop.List && len(values) > 0 {
			val := scalarText(e.Properties[c.Property])
			look := vocab.ColorLook(f.Field, vocab.SlotOf(values, val))
			if len(lk.Looks) > before {
				lk.Looks[before].Color = look.Color
			} else {
				lk.Looks = append(lk.Looks, look)
			}
		}
	}
	return f
}

// Work only with the values in the authorized list response.
func (lb *listBuild) decorateRow(row *rec, e *v1.Entity) {
	l := lb.l
	style := lb.in.Sail.List(l.id)
	row.Thumb = lb.vals.Thumb(l.typ, l.plural, e.ID, e.Properties)
	if style.Preview == "body" {
		body := []rune(strings.Join(strings.Fields(e.Content), " "))
		if len(body) > 180 {
			body = append(body[:179], '…')
		}
		row.Text = string(body)
	}
	if key := style.Thumbnail; key != "" {
		row.Thumb = ""
		if prop := l.def.Properties[key]; prop.Type == "file" && prop.Display != nil && prop.Display.Image {
			if name := firstFileName(e.Properties[key]); name != "" {
				row.Thumb = AttachmentDownloadPath(l.plural, e.ID, key, name)
			}
		}
	}
}

func (lb *listBuild) build() {
	l, t := lb.l, lb.in.Target
	cols := l.tableColumns()
	for i, c := range cols {
		if c.Label != "" {
			continue
		}
		switch {
		case c.Busy != "":
			cols[i].Label = T(lb.in, "Busy")
		case c.Face:
			cols[i].Label = T(lb.in, "Face")
		}
	}
	props := vocab.TableV1{Footer: l.cfg.Footer}
	for _, c := range cols {
		props.Columns = append(props.Columns, vocab.Column{Field: colKey(c), Label: l.label(c)})
	}
	if len(lb.res.Data) == 0 {
		// An empty list has no rows, not a fake one: the message goes under
		// the table, and the page's New action creates the first row.
		msg := l.cfg.EmptyMessage
		for key, values := range t.Query {
			if (key == "q" || strings.HasPrefix(key, "filter_")) && len(nonEmpty(values)) > 0 {
				msg = ""
				break
			}
		}
		if msg == "" {
			msg = Tf(lb.in, "No %s match.", pluralCaption(l.def.LabelPlural, l.plural))
		}
		props.Footer = joinMarkdown(msg, props.Footer)
	}
	lb.page.Props = props.Encode()
	style := lb.in.Sail.List(l.id)
	if l.named == nil && l.id != "" {
		if lb.page.Props == nil {
			lb.page.Props = halyard.Props{}
		}
		lb.page.Props["presentation"] = halyard.Props{
			"creation": style.Creation, "primary": style.Primary, "notes": style.Notes, "quick": style.Quick, "after": style.AfterCreate,
			"form":    inSpace(t.Space, EntryPath("form", l.cfg.CreateForm)),
			"leading": style.Leading, "symbol": style.Symbol, "control": style.Control, "density": orStr(l.density, style.Density), "id": l.id, "layout": style.Layout, "heading": style.Heading,
			"subtitle": style.Subtitle, "trailing": style.Trailing, "badges": style.Badges,
			"preview": style.Preview, "thumbnail": style.Thumbnail,
		}
	}
	lb.page.Blocks = []halyard.Block{}
	lb.sub = &listSubmit{
		style: style, lang: lb.in.Lang, api: lb.in.API, l: l, rows: map[string]*rowEntity{}, restQuery: l.restQuery(t.Query, t.Read.World),
		world: t.Read.World, self: lb.selfPath, query: t.Query, pileIn: lb.pileIn,
	}
	manual := lb.res.Meta.ManualOrder && l.cfg.Order == "manual" && t.Query.Get("sort") == "" && t.Query.Get("q") == ""
	if meta := lb.res.Meta.RelationOrder; meta != nil {
		lb.sub.orderByRelation = movableOrder(l.schema, meta, t)
		manual = lb.sub.orderByRelation != nil && !l.grouped()
		lb.sub.restQuery.Del("sort")
	}
	classes := map[string]halyard.Class{}
	var secs []listSection
	now := viewNow()
	rows := make([]*v1.Entity, len(lb.res.Data))
	for i := range lb.res.Data {
		rows[i] = &lb.res.Data[i]
	}
	if l.grouped() {
		// The rows go in section order, so each group is one run.
		secs = lb.sections(now)
		rows = rows[:0]
		for _, s := range secs {
			rows = append(rows, s.rows...)
		}
	}
	for _, e := range rows {
		lb.sub.rows[e.ID] = e
		lb.sub.order = append(lb.sub.order, e.ID)
		block := halyard.Block{ID: e.ID, Type: vocab.TypeRecordV1, Label: recordTitle(lb.in, e.Title, e.ID)}
		row := rec{Fields: make([]baseline.Field, 0, len(cols))}
		var lk FieldLook
		var edit []string
		exactDay := l.exactDay(e, now)
		for _, c := range cols {
			// The table fills a cell from the field whose key matches the
			// column; the class's edit list says which fields take edits.
			if exactDay && c.Property == l.groupProp() {
				continue
			}
			f := baseline.Field{Field: colKey(c), Label: l.label(c), Value: lb.cell(e, c)}
			if typ := lb.in.relationTags[c.Relation]; typ != "" && c.Relation != "" {
				var names []string
				for _, id := range e.Relations[lb.relKey(c)] {
					related, ok := e.Included[id]
					if !ok {
						related = lb.res.Included[id]
					}
					if related.Type == typ && related.Title != "" && related.Title != id {
						names = append(names, related.Title)
						color := vocab.Picked(3)
						lk.Tags = append(lk.Tags, vocab.Fieldtag{Field: colKey(c), Label: related.Title, Color: &color})
					}
				}
				f.Value = strings.Join(names, ", ")
			} else if c.Relation == "" && !l.isToggle(c) && c.Property != "" {
				f = lb.propertyCell(e, c, &lk)
			}
			if l.isToggle(c) && toggleWritable(e, c) {
				edit = append(edit, c.Property)
			}
			row.Fields = append(row.Fields, f)
		}
		row.look(lk)
		lb.decorateRow(&row, e)
		block.Props = row.props()
		controls := lb.leading(&row, e, &block)
		block.Decor = row.decor()
		if e.Versions != nil {
			block.V = e.Versions.Properties
		}
		acts := lb.rowActions(e)
		acts = append(acts, controls...)
		cls := classFor(classes, acts, edit, manual, l.typ)
		block.Class = cls
		lb.page.Blocks = append(lb.page.Blocks, block)
	}
	if len(classes) > 0 {
		lb.page.Classes = classes
	}
	if l.grouped() {
		lb.groupMarkup(secs)
	} else {
		lb.groups(manual)
	}
	leadText(lb.page, "lead:header", T(lb.in, "About"), joinMarkdown(l.cfg.Description, l.cfg.Header))
	lb.actions(l.columns(), manual)
	lb.controlActions()
}

// classFor returns the id of the class with actions, edit and, for a
// manual list, drop "*", adding it to classes when new. Every row of a list
// is of one type, so all classes share one selection key (core 6.8).
func classFor(classes map[string]halyard.Class, acts, edit []string, drop bool, typ string) string {
	c := halyard.Class{Actions: acts, Edit: edit, Select: typ}
	if drop {
		c.Drop = []string{"*"}
	}
	if len(c.Actions) == 0 && len(c.Edit) == 0 && len(c.Drop) == 0 {
		return ""
	}
	key := strings.Join(acts, ",") + "|" + strings.Join(edit, ",") + "|" + strings.Join(c.Drop, ",")
	for id, have := range classes {
		if strings.Join(have.Actions, ",")+"|"+strings.Join(have.Edit, ",")+"|"+strings.Join(have.Drop, ",") == key {
			return id
		}
	}
	id := "c" + strconv.Itoa(len(classes)+1)
	classes[id] = c
	return id
}

// cell is the text of column c on row e.
func (lb *listBuild) cell(e *v1.Entity, c listColumn) string {
	if c.Busy != "" {
		return busyText(e.Busy)
	}
	if c.Face {
		if e.World == nil || e.World.Face == "" {
			return ""
		}
		face := e.World.Face
		return orStr(lb.l.def.Faces[face].Label, face)
	}
	if c.Relation != "" {
		ids := e.Relations[lb.relKey(c)]
		names := make([]string, 0, len(ids))
		for _, id := range ids {
			if inc, ok := e.Included[id]; ok && inc.Title != "" {
				names = append(names, inc.Title)
			} else {
				names = append(names, lb.title(id))
			}
		}
		return strings.Join(names, ", ")
	}
	if c.Property == "title" && e.Properties["title"] == nil {
		return e.Title
	}
	v := e.Properties[c.Property]
	if lb.l.isToggle(c) {
		return toggleText(v, c)
	}
	return strProp(v)
}

// toggleText is the cell text of a toggle: on, off or the other value.
func toggleText(v any, c listColumn) string {
	switch {
	case v == true || (c.On != "" && v == c.On):
		return "on"
	case v == false || v == nil || (c.Off != "" && v == c.Off):
		return "off"
	}
	return strProp(v)
}

// toggleWritable reports whether row e offers its toggle c: rela marks the
// field writable, and its value is on or off rather than another one.
func toggleWritable(e *v1.Entity, c listColumn) bool {
	if e.FieldAffordances != nil {
		if fa, ok := (*e.FieldAffordances)[c.Property]; ok && fa.Writable != nil && !*fa.Writable {
			return false
		}
	}
	if e.Redacted != nil && slices.Contains(*e.Redacted, c.Property) {
		return false
	}
	t := toggleText(e.Properties[c.Property], c)
	return t == "on" || t == "off"
}

// rowActions are the submit actions row e offers: delete and each of the
// list's configured actions when rela's `_actions` allows it (an action
// key is `action:<id>`), and assign.
func (lb *listBuild) rowActions(e *v1.Entity) []string {
	if lb.in.Sail.List(lb.l.id).HideCheckboxes {
		return nil
	}
	var out []string
	if allowed(e, "delete") && lb.me.canOfferDelete(lb.l.typ, e.ID) {
		out = append(out, "delete")
	}
	for _, a := range lb.l.cfg.Actions {
		if allowed(e, "action:"+a) {
			out = append(out, "run:"+a)
		}
	}
	if lb.l.cfg.Assign != nil {
		out = append(out, "assign")
	}
	if lb.pileIn != nil {
		out = append(out, "pile")
	}
	return out
}

// allowed reports whether rela's `_actions` permits op on e. Rows without
// `_actions` permit it; rela checks every write again.
func allowed(e *v1.Entity, op string) bool {
	if e.Actions == nil {
		return true
	}
	v, ok := e.Actions[op]
	return !ok || v
}

// relKey is the key rela serializes relation column c's edges under: the
// relation, or its inverse for an incoming column, as the SPA's
// relationCellKey.
func (lb *listBuild) relKey(c listColumn) string {
	if c.Direction != "incoming" {
		return c.Relation
	}
	if rt, ok := lb.l.schema.Relations[c.Relation]; ok && rt.Inverse != nil && rt.Inverse.ID != "" {
		return rt.Inverse.ID
	}
	return c.Relation + "_inverse"
}

// groups wraps the rows of a manual list without group_by in one group@1,
// so a row has a drop zone.
func (lb *listBuild) groups(manual bool) {
	rows := lb.res.Data
	if len(rows) == 0 || !manual {
		return
	}
	lb.page.Markup = append(lb.page.Markup, halyard.Markup{
		ID: "rows", Kind: vocab.TypeGroupV1, Label: lb.page.Title, Start: rows[0].ID, End: rows[len(rows)-1].ID,
		Props: vocab.GroupV1{Count: int64(len(rows))}.Encode(),
	})
}

// groupMarkup gives each section of a grouped list a group@1 with its
// tone and count. An empty section is kept as a place to add a row: it
// sits before the next section with rows. When the read stopped at
// max_rows a count is unknown.
func (lb *listBuild) groupMarkup(secs []listSection) {
	for _, s := range secs {
		n := int64(len(s.rows))
		if lb.res.Meta.HasMore {
			n = -1
		}
		m := halyard.Markup{ID: s.id, Kind: vocab.TypeGroupV1, Label: s.label,
			Props: vocab.GroupV1{Count: n}.Encode(), Decor: toneDecor(s.tone)}
		if len(s.rows) > 0 {
			m.Start, m.End = s.rows[0].ID, s.rows[len(s.rows)-1].ID
		}
		lb.page.Markup = append(lb.page.Markup, m)
		lb.groupAdd(s)
	}
	placeEmpty(lb.page.Markup)
}

// groupAdd adds a section's Add action: the create form with the group
// property set to the section's value, as the SPA's section Add control.
func (lb *listBuild) groupAdd(s listSection) {
	l, t := lb.l, lb.in.Target
	if l.cfg.CreateForm == "" || s.prefill == "" || l.groupProp() == "" {
		return
	}
	q := url.Values{formSetPrefix + l.groupProp(): {s.prefill}}
	if w := t.Read.World; w != "" {
		q.Set("world", w)
	}
	lb.page.Actions = append(lb.page.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "new:" + s.id, Label: orStr(lb.in.Sail.List(l.id).AddLabel, T(lb.in, "Add")),
		Help: T(lb.in, "Create an item in this group"), Intent: "task",
		To:    lb.createPath(q),
		Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: s.id}}})
}

// actions adds the page's actions: the row actions, the field toggles,
// manual order, the toolbar, the query form, paging and undo.
func (lb *listBuild) actions(cols []listColumn, manual bool) {
	l, t := lb.l, lb.in.Target
	p := lb.page
	to := viewEntityPattern(t, l.typ)
	if detail := lb.in.Sail.List(l.id).Detail; detail != "" {
		path, q, _ := strings.Cut(viewPath(t, nil, "screen", detail), "?")
		to = path + "/{id}"
		if q != "" {
			to += "?" + q
		}
	}
	rowSel := &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}
	p.Actions = append(p.Actions, inPanelOf(t, halyard.Action{Kind: halyard.KindOpen,
		ID: "open", Label: T(lb.in, "Open"), Scope: halyard.Scope{Level: halyard.LevelBlock, Target: rowSel},
		To: to,
	}))
	if l.cfg.CreateForm != "" {
		p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "new", Label: orStr(lb.in.Sail.List(l.id).AddLabel, T(lb.in, "New")), Weight: "main", Key: "n",
			Scope: halyard.Scope{Level: halyard.LevelPage},
			To:    lb.createPath(url.Values{}), Intent: "task"})
		describeCreate(&p.Actions[len(p.Actions)-1], lb.in, l.cfg.CreateForm, "")
	}
	for _, a := range l.cfg.ToolbarActions {
		p.Actions = append(p.Actions, halyard.Action{ID: "tool:" + a, Label: actionLabel(lb.in.Config, a),
			Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit})
	}
	if !lb.in.Sail.List(l.id).HideCheckboxes {
		// Delete, the configured actions and assign are bulk actions (core 6.8):
		// the binding drops `many` for a client without many@1.
		p.Actions = append(p.Actions, halyard.Action{ID: "delete", Label: T(lb.in, "Delete"), Weight: "danger", Confirm: T(lb.in, "Delete?"),
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: rowSel}, Kind: halyard.KindSubmit, Many: true})
		for _, a := range l.cfg.Actions {
			p.Actions = append(p.Actions, halyard.Action{ID: "run:" + a, Label: actionLabel(lb.in.Config, a),
				Scope: halyard.Scope{Level: halyard.LevelBlock, Target: rowSel}, Kind: halyard.KindSubmit, Many: true})
		}
		if l.cfg.Assign != nil {
			p.Actions = append(p.Actions, halyard.Action{ID: "assign", Label: T(lb.in, "Assign"),
				Scope: halyard.Scope{Level: halyard.LevelBlock, Target: rowSel}, Kind: halyard.KindSubmit, Many: true})
		}
		if a := lb.pileAction(rowSel); a != nil {
			p.Actions = append(p.Actions, *a)
		}
	}
	for _, c := range cols {
		if !l.isToggle(c) {
			continue
		}
		p.Actions = append(p.Actions, editForm(halyard.Action{
			ID: "set:" + c.Property, Label: Tf(lb.in, "Set %s", l.label(c)), Kind: halyard.KindSubmit,
			Scope:   halyard.Scope{Level: halyard.LevelField, Field: c.Property, Target: rowSel},
			Touches: []string{c.Property},
		}, formInput{Name: "value", Label: l.label(c), Type: "boolean"}))
	}
	if manual && len(lb.res.Data) > 0 {
		p.Actions = append(p.Actions, halyard.Action{
			ID: "move", Label: T(lb.in, "Move"), Kind: halyard.KindSubmit,
			Scope: halyard.Scope{Level: halyard.LevelGesture, Gesture: halyard.GestureDrop,
				Target: &halyard.Target{Selector: map[string]string{"kind": vocab.TypeGroupV1}}},
			Props: lb.moveProps(),
		})
	}
	if o := l.options; o != nil {
		p.Actions = append(p.Actions, editForm(halyard.Action{ID: "view-options", Label: T(lb.in, "View options"), Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelPage}}, o.fields...))
	}
	p.Actions = append(p.Actions, lb.queryForm(cols))
	if !l.grouped() {
		p.Actions = append(p.Actions, lb.paging()...)
	}
	if d := lb.here(); d != "" {
		p.Actions = append(p.Actions, halyard.Action{ID: "undo", Label: T(lb.in, "Undo delete"), Weight: "main",
			Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit})
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "deleted", Subject: d, Detail: Tf(lb.in, "Deleted %s.", d)})
	}
}

// actionLabel is the label of configured action id.
func actionLabel(cfg *v1.Config, id string) string {
	if a, ok := cfg.Actions[id]; ok && a.Label != "" {
		return a.Label
	}
	return id
}

// Keep schema namespaces out of search and empty-state labels.
func pluralCaption(label, plural string) string {
	if label != "" {
		return strings.ToLower(label)
	}
	return strings.ToLower(humanize(plural[strings.LastIndexByte(plural, '.')+1:]))
}

// queryForm is the filter bar: search text, sort and the filter controls.
func (lb *listBuild) queryForm(cols []listColumn) halyard.Action {
	l, q := lb.l, lb.in.Target.Query
	form := []formInput{{Name: "q", Label: Tf(lb.in, "Search %s", pluralCaption(l.def.LabelPlural, l.plural)),
		Type: "text", Value: q.Get("q")}}
	sortIn := formInput{Name: "sort", Label: T(lb.in, "Sort"), Type: "choice", Value: q.Get("sort"),
		Choices: []choice{{Value: "", Label: T(lb.in, "Default")}}}
	for _, c := range cols {
		if c.Property != "" && l.sortable(c.Property) {
			sortIn.Choices = append(sortIn.Choices,
				choice{Value: c.Property, Label: Tf(lb.in, "%s ascending", l.label(c))},
				choice{Value: "-" + c.Property, Label: Tf(lb.in, "%s descending", l.label(c))})
		}
	}
	if len(sortIn.Choices) > 1 {
		if !slices.ContainsFunc(sortIn.Choices, func(c choice) bool { return c.Value == q.Get("sort") }) {
			sortIn.Value = ""
		}
		form = append(form, sortIn)
	}
	form = append(form, filterInputs(lb.in.Lang, l, l.filterControls(), q)...)
	return queryFormAction("filter", T(lb.in, "Filter"), lb.selfPath(worldOnly(lb.in.Target.Read.World)), form)
}

// A configured filter always wins over a reader's URL.
func (l *listDef) pinned(key string) bool {
	return l.named == nil && slices.ContainsFunc(l.static, func(f staticFilter) bool { return f.Property == key && f.Operator != "" && f.Value != "" })
}

func (l *listDef) applyControls(rq, q url.Values, controls []filterControl) {
	for _, fc := range controls {
		key := orStr(fc.Relation, fc.Property)
		if key == "" || l.pinned(key) {
			continue
		}
		values := nonEmpty(q["filter_"+key])
		if len(values) == 1 {
			rq.Set("filter["+key+"]", values[0])
		} else if len(values) > 1 {
			rq.Set("filter["+key+"][in]", strings.Join(values, ","))
		}
	}
}

// Read bounded pages of candidates per target type, once per
// type and in the reader's world. A failed read leaves an ID text filter.
func (l *listDef) loadRelationOptions(ctx context.Context, in Input, controls []filterControl) {
	cache := map[string][]choice{}
	l.relationOptions = map[string][]choice{}
	for _, fc := range controls {
		if fc.Relation == "" || l.pinned(fc.Relation) {
			continue
		}
		rt := l.schema.Relations[fc.Relation]
		types := rt.To
		if fc.Direction == "incoming" {
			types = rt.From
		}
		seen := map[string]bool{}
		for _, typ := range types {
			plural := l.schema.Entities[typ].Plural
			if plural == "" {
				continue
			}
			if _, ok := cache[plural]; !ok {
				cache[plural] = nil
				rows, err := pickerRows(ctx, in, plural, url.Values{"per_page": {"100"}})
				if err != nil {
					continue
				}
				for _, e := range rows {
					cache[plural] = append(cache[plural], choice{Value: e.ID, Label: recordTitle(in, e.Title, e.ID)})
				}
			}
			for _, c := range cache[plural] {
				if !seen[c.Value] {
					l.relationOptions[fc.Relation] = append(l.relationOptions[fc.Relation], c)
					seen[c.Value] = true
				}
			}
		}
	}
}

func filterInputs(lang Lang, l *listDef, fcs []filterControl, q url.Values) []formInput {
	var out []formInput
	for _, fc := range fcs {
		if l.pinned(orStr(fc.Relation, fc.Property)) {
			continue
		}
		if fc.Relation != "" {
			name := "filter_" + fc.Relation
			input := formInput{Name: name, Label: l.label(listColumn{Relation: fc.Relation, Label: fc.Label}), Type: "text", Value: q.Get(name)}
			if options := l.relationOptions[fc.Relation]; len(options) > 0 {
				input.Type = "choice"
				input.Choices = append([]choice{{Label: T(lang, "All")}}, options...)
				if v := q.Get(name); v != "" && !slices.ContainsFunc(options, func(c choice) bool { return c.Value == v }) {
					input.Choices = append(input.Choices, choice{Value: v, Label: T(lang, "Untitled")})
				}
			}
			out = append(out, input)
			continue
		}
		if fc.Property == "" {
			continue
		}
		label := fc.Label
		if label == "" {
			label = l.label(listColumn{Property: fc.Property})
		}
		in := formInput{Name: "filter_" + fc.Property, Label: label}
		vals := l.choicesOf(fc.Property)
		p := l.def.Properties[fc.Property]
		switch {
		case p.Type == "boolean":
			in.Type, in.Choices = "choice", []choice{{Value: "", Label: T(l, "All")},
				{Value: "true", Label: T(l, "Yes")}, {Value: "false", Label: T(l, "No")}}
			in.Value = firstOf(q["filter_"+fc.Property])
		case len(vals) > 0:
			in.Type = "multichoice"
			for _, v := range vals {
				in.Choices = append(in.Choices, choice{Value: v, Label: orStr(NewValues(l.schema, nil, lang).Text(l.typ, fc.Property, v), v)})
			}
			sel := []any{}
			for _, v := range nonEmpty(q["filter_"+fc.Property]) {
				if slices.Contains(vals, v) {
					sel = append(sel, v)
				}
			}
			in.Value = sel
		default:
			in.Type, in.Value = "text", firstOf(q["filter_"+fc.Property])
		}
		out = append(out, in)
	}
	return out
}

// filterControl is one filter control of a list or board.
type filterControl struct {
	Property, Relation, Direction, Label string
}

func firstOf(vs []string) string {
	if len(vs) == 0 {
		return ""
	}
	return vs[0]
}

// worldOnly is the query that keeps the world, the one key a query form's
// `to` carries.
func worldOnly(world string) url.Values {
	if world == "" {
		return nil
	}
	return url.Values{"world": {world}}
}

// queryFormAction is a page-level query form (core 6.5.1) to `to`.
func queryFormAction(id, label, to string, form []formInput) halyard.Action {
	return withForm(halyard.Action{Kind: halyard.KindOpen, ID: id, Label: label, Key: "f", Scope: halyard.Scope{Level: halyard.LevelPage},
		To: to}, form...)
}

// paging are the previous and next page actions.
func (lb *listBuild) paging() []halyard.Action {
	m := lb.res.Meta
	page := max(m.Page, 1)
	pages := 1
	if m.PerPage > 0 && m.Total > 0 {
		pages = (m.Total + m.PerPage - 1) / m.PerPage
	}
	at := func(n int) string {
		q := cloneQuery(lb.in.Target.Query)
		q.Del("deleted")
		if n > 1 {
			q.Set("page", strconv.Itoa(n))
		} else {
			q.Del("page")
		}
		return lb.selfPath(q)
	}
	var out []halyard.Action
	if page > 1 {
		out = append(out, pageNav("prev", Tf(lb.in, "Previous page (%d of %d)", page-1, pages), at(page-1)))
	}
	if m.HasMore || page < pages {
		out = append(out, pageNav("next", Tf(lb.in, "Next page (%d of %d)", page+1, pages), at(page+1)))
	}
	return out
}

func cloneQuery(q url.Values) url.Values {
	out := url.Values{}
	for k, v := range q {
		out[k] = slices.Clone(v)
	}
	return out
}
