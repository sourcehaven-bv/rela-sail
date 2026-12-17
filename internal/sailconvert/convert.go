// Package sailconvert makes a first `queries:` and `ui.sail:` for an
// existing app.yaml, so a project can move to operator-composed screens.
//
// For each configured list and board that a query can read, it writes a
// rela query with the same selection (entity type, filters, condition, query
// scope, sort). The properties a reader can group, sort or filter the view
// by become facets, those to filter by also params, and the relation filter
// controls anchors. It then writes a screen that replaces the view
// (`replaces: list:<id>`): the view keeps its address and presentation, and
// reads its rows by name.
//
// For each page about one item it writes an item screen that opens on the
// page's first tab, when every tab is a converted list or board scoped by a
// relation, a named dashboard or a gantt rooted at the item, or the item's
// details.
//
// A list, board or page that this cannot express in full stays as it is, and
// [Result.Notes] says why. The notes also name what changes in a converted
// one.
package sailconvert

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
)

// Source is the part of app.yaml the conversion reads.
type Source struct {
	Lists   map[string]uiconf.List   `yaml:"lists"`
	Kanbans map[string]uiconf.Kanban `yaml:"kanbans"`
	Pages   map[string]uiconf.Page   `yaml:"pages"`
	Queries map[string]any           `yaml:"queries"`
	UI      map[string]any           `yaml:"ui"`
	// Schema is the project's schema; see [LoadSchema].
	Schema Schema `yaml:"-"`

	Dashboard  dashboard            `yaml:"dashboard"`
	Dashboards map[string]dashboard `yaml:"dashboards"`
}

// dashboard is the part of a dashboard the conversion reads. A matrix card
// links each cell to its list, filtered on its two properties.
type dashboard struct {
	Cards []struct {
		List    string `yaml:"list"`
		Display string `yaml:"display"`
		Rows    any    `yaml:"rows"`
		Columns any    `yaml:"columns"`
	} `yaml:"cards"`
}

// Result is what the conversion made.
type Result struct {
	Queries map[string]uiconf.Query
	Screens map[string]screen
	// Notes say what stays as it is or changes, and why. They quote names
	// from the config, so they are safe to print.
	Notes []string
	// lists and boards map a view id to its query. The name is the id made
	// a valid query name; a board's is "board_<id>" when a list has it.
	lists, boards map[string]string
}

// screen is sailconf.Screen as written: only the keys the conversion sets.
type screen struct {
	Mode     string           `yaml:"mode,omitempty"`
	Header   string           `yaml:"header,omitempty"`
	Details  sailconf.Details `yaml:"details,omitempty"`
	Title    string           `yaml:"title,omitempty"`
	For      string           `yaml:"for,omitempty"`
	Replaces string           `yaml:"replaces,omitempty"`
	Show     *show            `yaml:"show,omitempty"`
	Open     string           `yaml:"open,omitempty"`
	Badge    string           `yaml:"badge,omitempty"`
	Tabs     []tab            `yaml:"tabs,omitempty"`
}

// tab is sailconf.Tab as written.
type tab struct {
	Prompt    string   `yaml:"prompt,omitempty"`
	ID        string   `yaml:"id"`
	Label     string   `yaml:"label,omitempty"`
	Show      *tabShow `yaml:"show,omitempty"`
	Dashboard string   `yaml:"dashboard,omitempty"`
	Gantt     string   `yaml:"gantt,omitempty"`
	List      string   `yaml:"list,omitempty"`
	Kanban    string   `yaml:"kanban,omitempty"`
}

type show struct {
	Query string `yaml:"query"`
}

// tabShow is sailconf.Show as a tab writes it.
type tabShow struct {
	Query string `yaml:"query"`
	Via   string `yaml:"via"`
}

var (
	nameRE    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	notNameRE = regexp.MustCompile(`[^a-z0-9_]`)
	reserved  = []string{"page", "per_page", "sort", "via", "context", "world", "include", "q", "group_by"}
)

// Convert makes the queries and screens for src.
func Convert(src Source) (Result, error) {
	if len(src.Queries) > 0 {
		return Result{}, fmt.Errorf("the file already has queries:; convert only once")
	}
	if _, ok := src.UI[sailconf.UIName]; ok {
		return Result{}, fmt.Errorf("the file already has ui.%s:; convert only once", sailconf.UIName)
	}
	r := Result{Queries: map[string]uiconf.Query{}, Screens: map[string]screen{},
		lists: map[string]string{}, boards: map[string]string{}}
	cells := src.matrixProps()
	for _, id := range slices.Sorted(maps.Keys(src.Lists)) {
		l, what := src.Lists[id], fmt.Sprintf("list %q", id)
		q := uiconf.Query{EntityType: l.EntityType, Filters: l.Filters, Where: l.Condition,
			QueryScope: l.QueryScope, Sort: l.Sort}
		reason := listReason(l)
		if reason == "" {
			reason = src.Schema.check(&q)
		}
		name, ok := r.name(id, "")
		if reason == "" && !ok {
			reason = "its id gives no free query name"
		}
		if reason != "" {
			r.note("%s: %s; left as it is", what, reason)
			continue
		}
		if g := l.GroupBy; g != nil && g.Property != "" {
			q.Facets = append(q.Facets, g.Property)
		}
		var sorts []string
		for _, c := range l.Columns {
			if c.Sortable {
				sorts = append(sorts, c.Property)
			}
		}
		r.addSorts(&q, what, sorts)
		addParams(&q, append(propertiesOf(l.FilterControls), cells[id]...))
		r.addAnchors(&q, what, l.FilterControls, src.Schema)
		r.lists[id] = name
		r.add(name, "list", id, q, l.Title)
	}
	for _, id := range slices.Sorted(maps.Keys(src.Kanbans)) {
		k, what := src.Kanbans[id], fmt.Sprintf("kanban %q", id)
		q := uiconf.Query{EntityType: k.EntityType, Filters: k.Filters, Where: k.Condition, QueryScope: k.QueryScope}
		reason := ""
		switch {
		case k.ColumnsFrom != nil:
			reason = "its columns come from a relation, which a query cannot group by"
		case k.ColumnProperty == "":
			reason = "it has no column_property to group by"
		default:
			reason = src.Schema.check(&q)
		}
		name, ok := r.name(id, "board_")
		if reason == "" && !ok {
			reason = "its id gives no free query name"
		}
		if reason != "" {
			r.note("%s: %s; left as it is", what, reason)
			continue
		}
		q.Facets = append(q.Facets, k.ColumnProperty)
		if k.SwimlaneProperty != "" {
			q.Facets = append(q.Facets, k.SwimlaneProperty)
		}
		// rela-sail sorts cards by the title and the card's own properties.
		sorts := []string{k.Card.Title}
		for _, f := range k.Card.Fields {
			if f.Relation == "" {
				sorts = append(sorts, f.Property)
			}
		}
		r.addSorts(&q, what, sorts)
		addParams(&q, propertiesOf(k.FilterControls))
		r.addAnchors(&q, what, k.FilterControls, src.Schema)
		r.boards[id] = name
		r.add(name, "kanban", id, q, k.Title)
	}
	pages := map[string]int{}
	for _, p := range src.Pages {
		pages[src.Schema.typeName(p.EntityType)]++
	}
	for _, id := range slices.Sorted(maps.Keys(src.Pages)) {
		p := src.Pages[id]
		reason := ""
		switch {
		case p.EntityType == "":
			reason = "it is not about one item, and only such a page becomes an item screen"
		case src.Schema.typeName(p.EntityType) != p.EntityType:
			reason = notAType(p.EntityType)
		case pages[p.EntityType] > 1:
			reason = fmt.Sprintf("%q has several pages, and a type has one item screen", p.EntityType)
		default:
			reason = r.page(id, p, src.Schema)
		}
		if reason != "" {
			r.note("page %q: %s; left as it is", id, reason)
		}
	}
	return r, nil
}

func notAType(name string) string {
	return fmt.Sprintf("its entity type %q is an alias or is not in the schema, and only the type's own name works", name)
}

// listReason says why a query cannot read l as configured; "" when it can.
func listReason(l uiconf.List) string {
	switch {
	case len(l.EntityTypes) > 0:
		return "it has entity_types, and a query reads one entity_type"

	}
	return ""
}

// check returns why rela would refuse q, or "". It first takes out the sorts
// without a property and the filters without a property or value: they have
// no effect on a list or board.
func (s Schema) check(q *uiconf.Query) string {
	if s.typeName(q.EntityType) != q.EntityType {
		return notAType(q.EntityType)
	}
	if q.QueryScope == "all" {
		return "it has query_scope: all, which a query refuses"
	}
	q.Sort = slices.DeleteFunc(slices.Clone(q.Sort), func(s uiconf.SortSpec) bool { return s.Property == "" })
	kept := q.Filters[:0:0]
	seen := map[[2]string]bool{}
	for _, f := range q.Filters {
		key := [2]string{f.Property, strings.Replace(f.Operator, "==", "=", 1)}
		switch {
		case f.Property == "" || f.Value == "":
			continue
		case f.Property == "id" || f.Property == "type":
			return fmt.Sprintf("it filters on %s, which is not a property, and a query filters only on properties", f.Property)
		case strings.TrimSpace(f.Value) == "":
			return fmt.Sprintf("its filter on %q has a blank value, which a query refuses", f.Property)
		case seen[key]:
			return fmt.Sprintf("it has two %q filters on %q, which a query refuses", f.Operator, f.Property)
		}
		seen[key] = true
		kept = append(kept, f)
	}
	q.Filters = kept
	return ""
}

// matrixProps are the properties each list is filtered on by a matrix card.
func (s Source) matrixProps() map[string][]string {
	out := map[string][]string{}
	add := func(d dashboard) {
		for _, c := range d.Cards {
			if c.Display != "matrix" {
				continue
			}
			for _, v := range []any{c.Rows, c.Columns} {
				if p, ok := v.(string); ok && p != "" {
					out[c.List] = append(out[c.List], p)
				}
			}
		}
	}
	add(s.Dashboard)
	for _, id := range slices.Sorted(maps.Keys(s.Dashboards)) {
		add(s.Dashboards[id])
	}
	return out
}

// name makes view id a query name: lower case, with "_" for every other
// character. A taken name gets prefix. It reports false when the result is
// not a valid name or is taken too.
func (r *Result) name(id, prefix string) (string, bool) {
	name := notNameRE.ReplaceAllString(strings.ToLower(id), "_")
	if _, taken := r.Queries[name]; taken {
		name = prefix + name
	}
	_, taken := r.Queries[name]
	return name, !taken && nameRE.MatchString(name)
}

func (r *Result) note(format string, args ...any) {
	r.Notes = append(r.Notes, fmt.Sprintf(format, args...))
}

// add records query name and the screen that replaces view kind:id.
func (r *Result) add(name, kind, id string, q uiconf.Query, title string) {
	slices.Sort(q.Facets)
	q.Facets = slices.Compact(q.Facets)
	r.Queries[name] = q
	r.Screens[name] = screen{Title: title, Replaces: kind + ":" + id, Show: &show{Query: name}}
}

// addSorts makes the properties a reader can sort the view by facets of q,
// since rela lets a query read sort only by those, the query's own sort and
// title. id and modified are no properties, so rela refuses them as a facet.
func (r *Result) addSorts(q *uiconf.Query, what string, props []string) {
	for _, p := range props {
		switch {
		case p == "" || p == "title" || slices.ContainsFunc(q.Sort, func(s uiconf.SortSpec) bool { return s.Property == p }):
		case p == "id" || p == "modified":
			r.note("%s: it can no longer be sorted by %s, which a query allows only in its own sort", what, p)
		default:
			q.Facets = append(q.Facets, p)
		}
	}
}

func propertiesOf(fcs []uiconf.FilterControl) []string {
	var out []string
	for _, fc := range fcs {
		if fc.Relation == "" && fc.Property != "" {
			out = append(out, fc.Property)
		}
	}
	return out
}

// addParams gives q a param for each property of props, under the name of
// the property when that is a valid param name.
func addParams(q *uiconf.Query, props []string) {
	valid := func(p string) bool { return nameRE.MatchString(p) && !slices.Contains(reserved, p) }
	props = slices.Compact(slices.Sorted(slices.Values(props)))
	// Derived names come last, so they do not take the name of a property.
	slices.SortStableFunc(props, func(a, b string) int {
		switch {
		case valid(a) == valid(b):
			return 0
		case valid(a):
			return -1
		}
		return 1
	})
	for _, p := range props {
		if q.Params == nil {
			q.Params = map[string]uiconf.QueryParam{}
		}
		base := p
		if !valid(p) {
			base = paramName(p)
		}
		name := base
		for i := 2; ; i++ {
			if _, taken := q.Params[name]; !taken {
				break
			}
			name = fmt.Sprintf("%s_%d", base, i)
		}
		q.Params[name] = uiconf.QueryParam{Property: p}
		q.Facets = append(q.Facets, p)
	}
}

var wordRE = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// paramName derives a valid param name from property prop, such as due_date
// from dueDate. It leaves room for a number after the name.
func paramName(prop string) string {
	name := strings.ToLower(wordRE.ReplaceAllString(prop, "${1}_${2}"))
	name = strings.TrimLeft(notNameRE.ReplaceAllString(name, "_"), "_0123456789")
	if name == "" || slices.Contains(reserved, name) {
		name = strings.TrimLeft(name+"_value", "_")
	}
	return name[:min(len(name), 56)]
}

// addAnchors gives q an anchor for each relation filter control.
func (r *Result) addAnchors(q *uiconf.Query, what string, fcs []uiconf.FilterControl, s Schema) {
	for _, fc := range fcs {
		if fc.Relation == "" {
			continue
		}
		dir, ok := s.direction(fc.Relation, q.EntityType, fc.Direction)
		if !ok {
			r.note("%s: its filter on relation %q has no anchor, since the schema does not give %q that side of it",
				what, fc.Relation, q.EntityType)
			continue
		}
		if a := (uiconf.QueryAnchor{Relation: fc.Relation, Direction: dir}); !slices.Contains(q.Anchors, a) {
			q.Anchors = append(q.Anchors, a)
			if q.Params == nil {
				q.Params = map[string]uiconf.QueryParam{}
			}
			base := paramName(fc.Relation)
			name := base
			for i := 2; ; i++ {
				if _, taken := q.Params[name]; !taken {
					break
				}
				name = fmt.Sprintf("%s_%d", base, i)
			}
			q.Params[name] = uiconf.QueryParam{Relation: fc.Relation, Direction: dir}
		}
	}
}

// page makes an item screen of entity page id, or returns why it cannot.
func (r *Result) page(id string, p uiconf.Page, s Schema) string {
	if lost := lostSettings(p); len(lost) > 0 {
		return "an item screen cannot express " + strings.Join(lost, ", ")
	}
	var tabs []tab
	open, detail := "", false
	var details sailconf.Details
	anchors := map[string][]uiconf.QueryAnchor{}
	for i, t := range p.Tabs {
		if t.Detail {
			detail = true
			details.Label, details.Prompt = t.Label, t.Prompt
			if i > 0 {
				details.After = p.Tabs[i-1].ID
			}
			continue // the screen's own details tab
		}
		if t.ID == sailconf.DetailsTab {
			return fmt.Sprintf("tab %q has the id of the details tab of an item screen", t.ID)
		}
		if i == 0 {
			open = t.ID
		}
		out := tab{ID: t.ID, Prompt: t.Prompt, Label: t.Label, List: t.List, Kanban: t.Kanban, Dashboard: t.Dashboard.Name(), Gantt: t.Gantt}
		kind, vid, query := "", "", ""
		switch {
		case out.Dashboard != "" || out.Gantt != "":
			if t.Scope == nil || !t.Scope.Root {
				return fmt.Sprintf("tab %q has no scope: root", t.ID)
			}
			tabs = append(tabs, out)
			continue
		case t.List != "":
			kind, vid, query = "list", t.List, r.lists[t.List]
		case t.Kanban != "":
			kind, vid, query = "kanban", t.Kanban, r.boards[t.Kanban]
		default:
			return fmt.Sprintf("tab %q shows no list, kanban, gantt, details or named dashboard", t.ID)
		}
		if query == "" {
			return fmt.Sprintf("tab %q shows %s %q, which is not converted", t.ID, kind, vid)
		}
		if t.Scope == nil || t.Scope.Relation == "" {
			return fmt.Sprintf("tab %q has no scope relation", t.ID)
		}
		// A page scope is seen from the page's item, a query anchor from
		// the row, so the direction flips.
		q, rel := r.Queries[query], t.Scope.Relation
		dir, ok := s.direction(rel, p.EntityType, t.Scope.Direction)
		if ok {
			dir, ok = s.direction(rel, q.EntityType, flip(dir))
		}
		if !ok {
			return fmt.Sprintf("tab %q has a scope over relation %q that the schema does not allow", t.ID, rel)
		}
		a := uiconf.QueryAnchor{Relation: rel, Direction: dir}
		all := append(slices.Clone(q.Anchors), anchors[query]...)
		if slices.ContainsFunc(all, func(o uiconf.QueryAnchor) bool { return o.Relation == rel && o != a }) {
			return fmt.Sprintf("tab %q needs relation %q in one direction, and query %q has it in the other", t.ID, rel, query)
		}
		if !slices.Contains(all, a) {
			anchors[query] = append(anchors[query], a)
		}
		out.Show = &tabShow{Query: query, Via: rel}
		tabs = append(tabs, out)
	}
	for query, as := range anchors {
		q := r.Queries[query]
		q.Anchors = append(q.Anchors, as...)
		r.Queries[query] = q
	}
	sid := "item_" + id
	for i := 2; ; i++ {
		if _, taken := r.Screens[sid]; !taken {
			break
		}
		sid = fmt.Sprintf("item_%s_%d", id, i)
	}
	r.Screens[sid] = screen{Mode: string(p.Mode), Header: p.Header, Details: details, Title: p.Label, For: p.EntityType, Open: open, Badge: p.Badge, Tabs: tabs}
	if !detail {
		r.note("page %q: it gets a tab with the details of the item", id)
	}
	icons := p.Icon != ""
	for _, t := range p.Tabs {
		icons = icons || t.Icon != ""
	}
	if icons {
		r.note("page %q: its icons are left out; rela-sail shows none on a page or tab", id)
	}
	if p.Badge != "" {
		r.note("page %q: its badge now shows the label of %q instead of the stored value", id, p.Badge)
	}
	return ""
}

// lostSettings names the settings of p that an item screen has no place for,
// except icons: rela-sail shows none on a page or tab, so they only get a note.
func lostSettings(p uiconf.Page) []string {
	var out []string
	add := func(set bool, name string) {
		if set {
			out = append(out, name)
		}
	}
	add(p.Assign != nil, "assign")
	add(p.Suggestions != nil, "suggestions")
	// An item screen opens one tab for every link: the page's first.
	add(p.ReplacesDetail && len(p.Tabs) > 0 && !p.Tabs[0].Detail, "replaces_detail with another first tab")
	for _, t := range p.Tabs {
		in := func(name string) string { return fmt.Sprintf("%s of tab %q", name, t.ID) }
		add(t.Permission != "", in("permission"))
		add(t.Walk, in("walk"))
		add(t.DoneWhen != "", in("done_when"))
	}
	return out
}
