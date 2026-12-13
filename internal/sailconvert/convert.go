// Package sailconvert makes a first `queries:` and `ui.sail:` for an
// existing app.yaml, so a project moves to operator-composed screens
// without losing what it has.
//
// For each configured list and board it writes a rela query with the same
// selection (entity type, filters, condition, query scope, sort), its
// group property, sortable columns and filter controls as facets and params,
// and its relation filter controls as anchors. It then writes a screen that
// replaces the view (`replaces: list:<id>`), so the view keeps its address,
// columns, forms and filter controls and only reads its rows by name.
//
// For each entity page whose tabs are lists or boards scoped by a
// relation, named dashboards and gantts rooted at the item, or the item's
// details, it writes an item screen that opens on the page's first tab.
// Pages with other tabs stay as they are; the report says why.
//
// The output is a YAML block to append: the existing file is left as it
// is, comments included.
package sailconvert

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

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
	// Notes say what was left out, and why.
	Notes []string
	// lists and boards map a view id to its query. The name is the id made
	// a valid query name; a board's is "board_<id>" when a list has it.
	lists, boards map[string]string
}

// screen is sailconf.Screen as written: only the keys the conversion sets.
type screen struct {
	Title    string `yaml:"title,omitempty"`
	Icon     string `yaml:"icon,omitempty"`
	For      string `yaml:"for,omitempty"`
	Replaces string `yaml:"replaces,omitempty"`
	Show     *show  `yaml:"show,omitempty"`
	Open     string `yaml:"open,omitempty"`
	Badge    string `yaml:"badge,omitempty"`
	Tabs     []tab  `yaml:"tabs,omitempty"`
}

// tab is sailconf.Tab as written.
type tab struct {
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
		l := src.Lists[id]
		if len(l.EntityTypes) > 0 {
			r.note("list %s: it has several entity types, and a query reads one; left as it is", id)
			continue
		}
		name, ok := r.name(id, "")
		if !ok {
			r.note("list %s: its id gives no free query name; left as it is", id)
			continue
		}
		q := uiconf.Query{EntityType: l.EntityType, Filters: l.Filters, Where: l.Condition,
			QueryScope: l.QueryScope, Sort: l.Sort}
		if !checkFilters(&q) {
			r.note("list %s: it has two filters with one property and operator, which a query refuses; left as it is", id)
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
		r.addSorts(&q, "list "+id, sorts)
		r.addControls(&q, "list "+id, append(controlsOf(l.FilterControls), cells[id]...))
		r.lists[id] = name
		r.add(name, "list", id, q, l.Title)
	}
	for _, id := range slices.Sorted(maps.Keys(src.Kanbans)) {
		k := src.Kanbans[id]
		if k.ColumnProperty == "" {
			r.note("kanban %s: its columns come from a relation, which a query cannot group by; left as it is", id)
			continue
		}
		q := uiconf.Query{EntityType: k.EntityType, Filters: k.Filters, Where: k.Condition, QueryScope: k.QueryScope}
		if !checkFilters(&q) {
			r.note("kanban %s: it has two filters with one property and operator, which a query refuses; left as it is", id)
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
		r.addSorts(&q, "kanban "+id, sorts)
		r.addControls(&q, "kanban "+id, controlsOf(k.FilterControls))
		name, ok := r.name(id, "board_")
		if !ok {
			r.note("kanban %s: its id gives no free query name; left as it is", id)
			continue
		}
		r.boards[id] = name
		r.add(name, "kanban", id, q, k.Title)
	}
	pages := map[string]int{}
	for _, p := range src.Pages {
		pages[p.EntityType]++
	}
	for _, id := range slices.Sorted(maps.Keys(src.Pages)) {
		if typ := src.Pages[id].EntityType; typ != "" && pages[typ] > 1 {
			r.note("page %s: %s has several pages, and a type has one item screen; the page stays as it is", id, typ)
			continue
		}
		r.page(id, src)
	}
	return r, nil
}

// checkFilters leaves out the filters of q without a value, which have no
// effect on a list or board either. It reports false when two filters have
// the same property and operator.
func checkFilters(q *uiconf.Query) bool {
	kept := q.Filters[:0:0]
	seen := map[[2]string]bool{}
	for _, f := range q.Filters {
		if strings.TrimSpace(f.Value) == "" {
			continue
		}
		key := [2]string{f.Property, strings.Replace(f.Operator, "==", "=", 1)}
		if seen[key] {
			return false
		}
		seen[key] = true
		kept = append(kept, f)
	}
	q.Filters = kept
	return true
}

// matrixProps are the properties each list is filtered on by a matrix card.
func (s Source) matrixProps() map[string][]control {
	out := map[string][]control{}
	add := func(d dashboard) {
		for _, c := range d.Cards {
			if c.Display != "matrix" {
				continue
			}
			for _, v := range []any{c.Rows, c.Columns} {
				if p, ok := v.(string); ok && p != "" {
					out[c.List] = append(out[c.List], control{Property: p})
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

// addControls turns filter controls into params (properties) and anchors
// (relations).
func (r *Result) addControls(q *uiconf.Query, what string, fcs []control) {
	for _, fc := range fcs {
		switch {
		case fc.Relation != "":
			a := anchor(fc.Relation, fc.Incoming)
			if !slices.Contains(q.Anchors, a) {
				q.Anchors = append(q.Anchors, a)
			}
		case fc.Property != "":
			if !nameRE.MatchString(fc.Property) || slices.Contains(reserved, fc.Property) {
				r.note("%s: filter on %q has no param, since the name is not a valid param name", what, fc.Property)
				continue
			}
			if q.Params == nil {
				q.Params = map[string]uiconf.QueryParam{}
			}
			q.Params[fc.Property] = uiconf.QueryParam{Property: fc.Property}
			q.Facets = append(q.Facets, fc.Property)
		}
	}
}

// page makes an item screen of entity page id when every tab can be one.
func (r *Result) page(id string, src Source) {
	p := src.Pages[id]
	if p.EntityType == "" {
		return
	}
	var tabs []tab
	open := ""
	anchors := map[string][]uiconf.QueryAnchor{}
	for i, t := range p.Tabs {
		root := t.Scope != nil && t.Scope.Root
		switch {
		case t.Detail:
			continue // the screen's own details tab, which opens by default
		case t.Dashboard != "" || t.Gantt != "":
			// The default dashboard has no name a tab can give.
			if !root || t.Dashboard != "" && t.Dashboard.Name() == "" {
				r.note("page %s: tab %s is not a named dashboard or a gantt rooted at the item; the page stays as it is", id, t.ID)
				return
			}
			tabs = append(tabs, tab{ID: t.ID, Label: t.Label, Dashboard: t.Dashboard.Name(), Gantt: t.Gantt})
			if i == 0 {
				open = t.ID
			}
			continue
		}
		query := r.lists[t.List]
		if t.Kanban != "" {
			query = r.boards[t.Kanban]
		}
		q, ok := r.Queries[query]
		if query == "" || !ok || t.Scope == nil || t.Scope.Relation == "" {
			r.note("page %s: tab %s is not a list or board scoped by a relation; the page stays as it is", id, t.ID)
			return
		}
		// A page scope runs from the page's item to the rows; a query
		// anchor runs from the row, so the direction flips. A scope without
		// a direction has only one possible one, which rela infers for the
		// anchor too.
		a := anchor(t.Scope.Relation, t.Scope.Direction != "" && !t.Scope.Direction.IsIncoming())
		all := append(slices.Clone(q.Anchors), anchors[query]...)
		if slices.ContainsFunc(all, func(o uiconf.QueryAnchor) bool { return o.Relation == a.Relation && o != a }) {
			r.note("page %s: tab %s needs relation %s in one direction, and query %s has it in another; the page stays as it is",
				id, t.ID, a.Relation, query)
			return
		}
		if !slices.Contains(all, a) {
			anchors[query] = append(anchors[query], a)
		}
		tabs = append(tabs, tab{ID: t.ID, Label: t.Label, List: t.List, Kanban: t.Kanban,
			Show: &tabShow{Query: query, Via: t.Scope.Relation}})
		if i == 0 {
			open = t.ID
		}
	}
	for query, as := range anchors {
		q := r.Queries[query]
		q.Anchors = append(q.Anchors, as...)
		r.Queries[query] = q
	}
	r.Screens["item_"+id] = screen{Title: p.Label, Icon: p.Icon, For: p.EntityType, Open: open, Badge: p.Badge, Tabs: tabs}
	if p.Badge != "" {
		r.note("page %s: its badge now shows the label of %s instead of the stored value", id, p.Badge)
	}
}

// control is a filter control: on a property or, with a direction from the
// row, on a relation.
type control struct {
	Property, Relation string
	Incoming           bool
}

func controlsOf(fcs []uiconf.FilterControl) []control {
	out := make([]control, 0, len(fcs))
	for _, fc := range fcs {
		out = append(out, control{Property: fc.Property, Relation: fc.Relation, Incoming: fc.Direction.IsIncoming()})
	}
	return out
}

func anchor(relation string, incoming bool) uiconf.QueryAnchor {
	a := uiconf.QueryAnchor{Relation: relation}
	if incoming {
		a.Direction = "incoming"
	}
	return a
}

// Apply adds r to the text of app.yaml: the queries at the end, and the
// sail block under the file's top-level `ui:` key, or under a new one at
// the end. The rest of the file is kept byte for byte.
func (r Result) Apply(file []byte) ([]byte, error) {
	qs, err := marshal(map[string]any{"queries": r.Queries})
	if err != nil {
		return nil, err
	}
	ss, err := marshal(map[string]any{sailconf.UIName: map[string]any{"version": sailconf.Version, "screens": r.Screens}})
	if err != nil {
		return nil, err
	}
	text := strings.TrimRight(string(file), "\n") + "\n"
	sail := indent(string(ss))
	lines := strings.SplitAfter(text, "\n")
	if i := slices.IndexFunc(lines, func(l string) bool { return strings.TrimRight(l, " \n") == "ui:" }); i >= 0 {
		lines = slices.Insert(lines, i+1, sail)
		text = strings.Join(lines, "")
	} else {
		text += "\n" + header + "ui:\n" + sail
	}
	return []byte(text + "\n" + header + string(qs)), nil
}

const header = "# Generated by sail-convert: a query for each list and board, and ui.sail\n" +
	"# screens that read them by name. Edit freely.\n"

// plainRE matches the strings written without quotes. Anything else, such
// as "=" (a special value in YAML 1.1) or an expression, is quoted, so
// every YAML reader takes it as a string.
var plainRE = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_. -]*$`)

func marshal(v any) ([]byte, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	quote(&n)
	var b strings.Builder
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&n); err != nil {
		return nil, err
	}
	err := enc.Close()
	return []byte(b.String()), err
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return strings.Join(lines, "\n") + "\n"
}

// quote quotes the string values under n that are not plain.
func quote(n *yaml.Node) {
	if n.Kind == yaml.MappingNode {
		for i := 1; i < len(n.Content); i += 2 {
			quote(n.Content[i])
		}
		return
	}
	for _, c := range n.Content {
		quote(c)
	}
	if n.Kind == yaml.ScalarNode && n.Tag == "!!str" && !plainRE.MatchString(n.Value) {
		n.Style = yaml.DoubleQuotedStyle
	}
}
