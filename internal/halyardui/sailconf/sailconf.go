// Package sailconf reads rela-sail's own block of app.yaml,
// `ui.sail:`: the operator's composition of screens over rela's named
// queries (`queries:`), and how records of each type look. rela keeps the
// selection (queries, their conditions, params, facets and anchors); this
// block only names them. It holds no expressions and grants nothing: every
// read still goes through rela's ACL and the query's own rules.
//
// Version 1 (prototype):
//
//	ui:
//	  sail:
//	    version: 1
//	    types:
//	      <entity type>:
//	        tones: {<property>: {<value>: <tone>}}
//	        facts: [<property>]             # shown with the title, at most 4
//	    screens:
//	      <id>:
//	        title: <text>
//	        show:
//	          query: <rela query>
//	          as: table | board
//	          group: <facet of the query>   # required for board
//	          params: {<param>: <value or list>}
//	          fields: [<property>]          # columns or card fields
//	      <id>:                             # an item screen
//	        for: <entity type>              # its items open here
//	        facts: [<property>]             # instead of the type's; [] for none
//	        badge: <property>               # its value follows the title
//	        tabs:                           # after the implicit details tab
//	          - id: <id>
//	            label: <text>
//	            show: {query: ..., via: <anchor relation>, as: ...}
//	          - id: <id>                    # the rows as a configured view shows them
//	            list: <id>                  # or kanban: <id>
//	            show: {query: ..., via: ..., params: ...}
//	      <id>:                             # a screen in place of a list or board
//	        replaces: list:<id> | kanban:<id>
//	        show: {query: ..., params: ...}  # its rows; the rest stays the list's
//	    menu:
//	      - {label: <text>, screen: <id>, icon: <icon name>, weight: main}
//
// A tab that names a list or board takes its presentation from there:
// columns or card fields, lanes, groups, colors, filter controls, page size
// and create form. Nothing is copied into this block, so a change to the view
// also changes the tab, including computed groups and private order. Rows are read
// through the tab's query and anchor, as the signed-in user, so the tab gives
// no access the query does not. Checked at load: the view exists, the query
// reads its entity type, via is an anchor of the query, and show has no as,
// group or fields. Not checked, since rela does not export them: that the
// board's column and swimlane properties are facets of the query, that the
// board has no columns_from, and that the other end of via can be an item of
// the screen's type. rela refuses such a read, and then the tab, or the
// replaced board, does not open.
//
// A filter control of a list or board shows only when the query has a param
// for its property that params does not preset.
//
// Facts show on the pages of an item: its entity page (also the inspector),
// a configured page about it and its item screen. The entity page and the
// configured page always use the type's facts. A property the reader may not
// read, or without a value, gives no fact and no badge. Files and tables
// give none either. A badge is part of the title, so it has no tone; list the
// property in facts to show its tone.
package sailconf

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"gopkg.in/yaml.v3"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// UIName is the name rela-sail registers under: its block is `ui.sail:`.
const UIName = "sail"

// Version is the block version this build reads.
const Version = 1

func init() {
	uiconf.RegisterLayoutUI(UIName, validate)
}

// Config is `ui.sail:`. Its zero value is an absent block, which keeps
// today's pages.
type Config struct {
	Creation    string                `yaml:"creation"`
	ListLayout  string                `yaml:"list_layout"`
	Boards      map[string]BoardStyle `yaml:"boards"`
	Lists       map[string]ListStyle  `yaml:"lists"`
	Forms       map[string]FormStyle  `yaml:"forms"`
	HideChanges *bool                 `yaml:"hide_changes"`
	Agendas     map[string]Agenda     `yaml:"agendas"`
	Groups      map[string][]Area     `yaml:"groups"`
	Requires    string                `yaml:"requires"`
	Version     int                   `yaml:"version"`
	Types       map[string]TypeStyle  `yaml:"types"`
	Screens     map[string]Screen     `yaml:"screens"`
	Menu        []MenuEntry           `yaml:"menu"`
	// Queries are rela's `queries:`, which the screens name.
	Queries map[string]uiconf.Query `yaml:"-"`
}

// Agenda combines the table cards of one dashboard by date.
type Agenda struct {
	Date    string `yaml:"date"`
	Context string `yaml:"context"`
	Tag     string `yaml:"tag"`
}

// TypeStyle is how records of one entity type look wherever they appear.
type TypeStyle struct {
	Detail       []DetailField          `yaml:"detail"`
	Marker       string                 `yaml:"marker"`
	TaskSections map[string]TaskSection `yaml:"task_sections"`
	ParentLine   string                 `yaml:"parent_line"`
	SingleColumn bool                   `yaml:"single_column"`
	// Icon is the symbol used when this type appears in a relation list.
	Icon string `yaml:"icon"`
	// Relations maps the source of a view section to its relation list widget.
	Relations map[string]string `yaml:"relations"`
	// Tones maps a property and one of its values to a tone.
	Tones map[string]map[string]string `yaml:"tones"`
	// Colors are recognition palette slots. Symbols are read-only status markers.
	Colors  map[string]map[string]int    `yaml:"colors"`
	Symbols map[string]map[string]string `yaml:"symbols"`
	// Facts are the properties shown with the title of an item's pages.
	Facts []string `yaml:"facts"`
}

// Style returns the configured type style or the default presentation.
func (c *Config) Style(typ string) TypeStyle {
	if c == nil {
		return TypeStyle{}
	}
	return c.Types[typ]
}

// Facts are the properties shown with the title of an item of type typ on
// item screen screen, or on its other pages when screen is "". A screen
// that sets facts, even to an empty list, replaces the type's.
func (c *Config) Facts(typ, screen string) []string {
	if c == nil {
		return nil
	}
	if sc, ok := c.Screens[screen]; ok && sc.Facts != nil {
		return sc.Facts
	}
	return c.Types[typ].Facts
}

// Tone is the tone of value of property prop on type typ, or "".
func (c *Config) Tone(typ, prop, value string) string {
	if c == nil {
		return ""
	}
	return c.Types[typ].Tones[prop][value]
}

// Screen is one operator-defined screen: a view over one query.
//
// An item screen (For set) is about one item of that type, its context. It
// has no show of its own: one tab is the item's details, and each
// of Tabs shows a query narrowed to the item through one of the query's
// anchors, as a table, a board or a configured list or board, or a configured
// dashboard or gantt rooted at the item. Open is
// the tab that opens when the screen's address names none; empty is the
// details tab.
type Screen struct {
	Layout  []Area  `yaml:"layout"`
	Details Details `yaml:"details"`
	Header  string  `yaml:"header"`
	Mode    string  `yaml:"mode"`
	Title   string  `yaml:"title"`
	Show    Show    `yaml:"show"`
	For     string  `yaml:"for"`
	Tabs    []Tab   `yaml:"tabs"`
	Open    string  `yaml:"open"`
	// Facts replace the facts of the type on an item screen; nil keeps
	// them. Badge is the property whose value follows its title.
	Facts []string `yaml:"facts"`
	Badge string   `yaml:"badge"`
	// Replaces is "list:<id>" or "kanban:<id>": that configured view keeps
	// its address, columns, forms and filter controls, and reads its rows
	// through Show's query instead. A step from today's views to screens.
	Replaces string `yaml:"replaces"`
}

// Replacing is the id of the screen that replaces configured view id of
// kind ("list" or "kanban"), or "".
func (c *Config) Replacing(kind, id string) string {
	if c == nil {
		return ""
	}
	want := kind + ":" + id
	for _, sid := range slices.Sorted(maps.Keys(c.Screens)) {
		if c.Screens[sid].Replaces == want {
			return sid
		}
	}
	return ""
}

// Tab is a query or a configured view. A standalone tab can use a
// configured list or board directly. With Show, that view supplies
// presentation and the query supplies the rows.
type Tab struct {
	// PageTab reuses a relation-scoped list or board of a rela page.
	PageTab      string            `yaml:"page_tab"`
	RelationTags map[string]string `yaml:"relation_tags"`
	Document     string            `yaml:"document"`
	Tool         string            `yaml:"tool"`
	Item         string            `yaml:"item"`
	Calendar     string            `yaml:"calendar"`
	Grid         string            `yaml:"grid"`
	Sankey       string            `yaml:"sankey"`
	AfterSave    string            `yaml:"after_save"`
	Prompt       string            `yaml:"prompt"`
	ID           string            `yaml:"id"`
	Label        string            `yaml:"label"`
	Show         Show              `yaml:"show"`
	Dashboard    string            `yaml:"dashboard"`
	Gantt        string            `yaml:"gantt"`
	Form         string            `yaml:"form"`
	List         string            `yaml:"list"`
	Kanban       string            `yaml:"kanban"`
}

// Presents is the kind ("list" or "kanban") and id of the configured view
// whose presentation the tab's rows take, or "", "" for none.
func (t Tab) Presents() (kind, id string) {
	switch {
	case t.List != "":
		return "list", t.List
	case t.Kanban != "":
		return "kanban", t.Kanban
	}
	return "", ""
}

// Embedded is the kind and id of the configured
// view the tab shows, or "", "" for a tab that shows a query.
func (t Tab) Embedded() (kind, id string) {
	switch {
	case t.PageTab != "":
		return "page_tab", t.PageTab
	case t.Calendar != "":
		return "calendar", t.Calendar
	case t.Grid != "":
		return "grid", t.Grid
	case t.Sankey != "":
		return "sankey", t.Sankey
	case t.Document != "":
		return "document", t.Document
	case t.Tool != "":
		return "tool", t.Tool
	case t.Item != "":
		return "item", t.Item
	case t.Form != "":
		return "form", t.Form
	case t.Dashboard != "":
		return "dashboard", t.Dashboard
	case t.Gantt != "":
		return "gantt", t.Gantt
	case t.Show.Query == "":
		return t.Presents()
	}
	return "", ""
}

// Details customizes the built-in details tab without changing its URL.
type Details struct {
	After  string `yaml:"after,omitempty"`
	Label  string `yaml:"label,omitempty"`
	Prompt string `yaml:"prompt,omitempty"`
}

// DetailsTab is the id of the implicit tab of an item screen.
const DetailsTab = "details"

// ItemScreen is the id of the item screen for entity type typ, by id, or
// "" when there is none.
func (c *Config) ItemScreen(typ string) string {
	if c == nil || typ == "" {
		return ""
	}
	for _, id := range slices.Sorted(maps.Keys(c.Screens)) {
		if c.Screens[id].For == typ {
			return id
		}
	}
	return ""
}

// Via is the index of the query anchor over relation via, or -1.
func (c *Config) Via(query, via string) int {
	if c == nil {
		return -1
	}
	return slices.IndexFunc(c.Queries[query].Anchors, func(a uiconf.QueryAnchor) bool { return a.Relation == via })
}

// Show names what a screen shows and how.
type Show struct {
	Query  string            `yaml:"query"`
	As     string            `yaml:"as"`
	Group  string            `yaml:"group"`
	Params map[string]Values `yaml:"params"`
	Fields []string          `yaml:"fields"`
	// Via narrows to the context item over this anchor of the query; only
	// on a tab of an item screen.
	Via string `yaml:"via"`
}

// ParamValues are the screen's preset params as request values.
func (s Show) ParamValues() map[string][]string {
	out := make(map[string][]string, len(s.Params))
	for k, v := range s.Params {
		out[k] = v
	}
	return out
}

// Values are the values of a preset param, as the file spells them: a value
// or a list of values. A null or nested one is "", which [checkParams]
// refuses.
type Values []string

// leadingZero matches a number such as 007, which is more likely a code.
var leadingZero = regexp.MustCompile(`^0[0-9]+$`)

// UnmarshalYAML keeps the text of each value, since decoding would change a
// date or 007. Only true, false and whole numbers get the form rela compares
// with: True is true and 0x7 is 7.
func (v *Values) UnmarshalYAML(n *yaml.Node) error {
	nodes := []*yaml.Node{n}
	if n.Kind == yaml.SequenceNode {
		nodes = n.Content
	}
	*v = make(Values, 0, len(nodes))
	for _, c := range nodes {
		if c.Kind == yaml.AliasNode {
			c = c.Alias
		}
		text := ""
		if c.Kind == yaml.ScalarNode && c.ShortTag() != "!!null" {
			text = strings.TrimSpace(c.Value)
		}
		switch tag := c.ShortTag(); {
		case tag == "!!bool":
			text = strings.ToLower(text)
		case tag == "!!int" && !leadingZero.MatchString(text):
			var i any
			if c.Decode(&i) == nil {
				text = fmt.Sprint(i)
			}
		}
		*v = append(*v, text)
	}
	return nil
}

// MenuEntry is one entry of the operator's menu.
type MenuEntry struct {
	Label  string `yaml:"label"`
	Screen string `yaml:"screen"`
	Icon   string `yaml:"icon"`
	Weight string `yaml:"weight"`
}

// Lenses an operator may name in `as:`.
const (
	AsTable = "table"
	AsBoard = "board"
)

var (
	topKeys    = []string{"creation", "list_layout", "version", "requires", "boards", "lists", "forms", "hide_changes", "agendas", "types", "screens", "menu", "groups"}
	typeKeys   = []string{"detail", "tones", "colors", "symbols", "facts", "icon", "relations", "parent_line", "single_column", "task_sections", "marker"}
	screenKeys = []string{"layout", "title", "header", "mode", "show", "for", "tabs", "open", "replaces", "facts", "badge", "details"}
	tabKeys    = []string{"id", "page_tab", "relation_tags", "prompt", "label", "show", "dashboard", "gantt", "form", "after_save", "list", "kanban"}
	showKeys   = []string{"query", "as", "group", "params", "fields", "via"}
	menuKeys   = []string{"label", "screen", "icon", "weight"}
	tones      = []string{"neutral", "info", "active", "waiting", "success", "warning", "danger"}
)

// These embedded views have their own route and accept a single view ID.
var embeddedViews = []string{"calendar", "grid", "sankey", "document"}

// Of decodes `ui.sail:` of cfg. The block passed validation when cfg
// loaded, so an error here means cfg was built without validation.
func Of(cfg *uiconf.Config) (*Config, error) {
	var c Config
	if cfg == nil {
		return &c, nil
	}
	if err := cfg.UI(UIName).Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", uiconf.UIMessagePath(UIName, ""), err)
	}
	c.Queries = cfg.Queries()
	return &c, nil
}

// validate checks `ui.sail:` against the rest of the file. Messages start
// with a path relative to the block.
func validate(sec uiconf.UISection, cfg *uiconf.Config) []string {
	if sec.IsZero() {
		return nil
	}
	var decoded any
	var node yaml.Node
	if err := errors.Join(sec.Decode(&decoded), sec.Decode(&node)); err != nil {
		return []string{": " + err.Error()}
	}
	raw := asMap(rawValue(&node))
	errs := uiconf.UnknownKeysIn("", raw, topKeys)
	errs = append(errs, unknownIn(raw, "agendas", []string{"date", "context", "tag"})...)
	errs = append(errs, checkAgendaShapes(raw["agendas"])...)
	errs = append(errs, unknownIn(raw, "types", typeKeys)...)
	errs = append(errs, unknownIn(raw, "screens", screenKeys)...)
	errs = append(errs, uiconf.UnknownKeysInList("menu", raw["menu"], menuKeys)...)
	if screens, ok := raw["screens"].(map[string]any); ok {
		keys := slices.Concat(tabKeys, embeddedViews, []string{"item", "tool"})
		for id, s := range screens {
			if m, ok := s.(map[string]any); ok {
				errs = append(errs, uiconf.UnknownKeysIn("screens."+id+".details", asMap(m["details"]), []string{"after", "label", "prompt"})...)
				errs = append(errs, uiconf.UnknownKeysIn("screens."+id+".show", asMap(m["show"]), showKeys)...)
				errs = append(errs, uiconf.UnknownKeysInList("screens."+id+".tabs", m["tabs"], keys)...)
				tabs, _ := m["tabs"].([]any)
				for i, t := range tabs {
					errs = append(errs, checkStringMap(fmt.Sprintf("screens.%s.tabs[%d].relation_tags", id, i), asMap(t), "relation_tags")...)
					errs = append(errs, uiconf.UnknownKeysIn(fmt.Sprintf("screens.%s.tabs[%d].show", id, i),
						asMap(asMap(t)["show"]), showKeys)...)
				}
			}
		}
	}
	var c Config
	if err := sec.Decode(&c); err != nil {
		return append(errs, ": "+err.Error())
	}
	errs = append(errs, c.validateDisplay(raw, cfg)...)
	if err := sailversion.Check(c.Requires); err != nil {
		errs = append(errs, "requires: "+err.Error())
	}
	if c.Version != Version {
		errs = append(errs, fmt.Sprintf("version: must be %d", Version))
	}
	for _, name := range slices.Sorted(maps.Keys(c.Agendas)) {
		a := c.Agendas[name]
		if a.Date == "" {
			errs = append(errs, "agendas."+name+".date: required")
		}
		if a.Tag != "" && a.Context == "" {
			errs = append(errs, "agendas."+name+".tag: requires context")
		}
		if _, ok := cfg.ViewEntityType("dashboard", name); !ok {
			errs = append(errs, fmt.Sprintf("agendas.%s: unknown dashboard %q", name, name))
		}
	}
	for _, typ := range slices.Sorted(maps.Keys(c.Types)) {
		errs = append(errs, uiconf.UnknownKeysInList("types."+typ+".detail", asMap(asMap(raw["types"])[typ])["detail"], []string{"property", "place", "edit", "hide_empty", "section", "collapsed"})...)
		if err := CheckDetail(c.Types[typ].Detail); err != nil {
			errs = append(errs, "types."+typ+".detail: "+err.Error())
		}
		for _, source := range slices.Sorted(maps.Keys(c.Types[typ].Relations)) {
			widget := c.Types[typ].Relations[source]
			if source == "" || source == "entry" || (widget != "inline" && widget != "list") {
				errs = append(errs, fmt.Sprintf("types.%s.relations.%s: choose inline or list for a related section source", typ, source))
			}
		}
		for prop, values := range c.Types[typ].Colors {
			for key, slot := range values {
				if slot < 1 || slot > vocab.MaxSlots {
					errs = append(errs, fmt.Sprintf("types.%s.colors.%s.%s: choose an available palette color", typ, prop, key))
				}
			}
		}
		for _, prop := range slices.Sorted(maps.Keys(c.Types[typ].Tones)) {
			for val, tone := range c.Types[typ].Tones[prop] {
				if !slices.Contains(tones, tone) {
					errs = append(errs, fmt.Sprintf("types.%s.tones.%s.%s: tone %q is not one of %s",
						typ, prop, val, tone, strings.Join(tones, ", ")))
				}
			}
		}
	}
	for _, typ := range slices.Sorted(maps.Keys(c.Types)) {
		errs = append(errs, checkFacts("types."+typ, asMap(asMap(raw["types"])[typ])["facts"])...)
	}
	errs = append(errs, c.validateLayouts(raw, cfg)...)
	queries := cfg.Queries()
	fors, replaced := map[string]string{}, map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(c.Screens)) {
		sc := c.Screens[id]
		if sc.Mode != "" && sc.Mode != "tabs" && sc.Mode != "steps" {
			errs = append(errs, "screens."+id+".mode: choose tabs or steps")
		}
		if sc.For == "" && sc.Details != (Details{}) {
			errs = append(errs, "screens."+id+".details: requires an item screen")
		} else if after := sc.Details.After; after != "" && !slices.ContainsFunc(sc.Tabs, func(t Tab) bool { return t.ID == after }) {
			errs = append(errs, "screens."+id+".details.after: choose an existing tab")
		}
		if len(sc.Tabs) == 0 && sc.Mode != "" && sc.For == "" {
			errs = append(errs, "screens."+id+".mode: requires tabs")
		}
		if sc.Replaces != "" && sc.Header != "" {
			errs = append(errs, "screens."+id+".header: configure the header on the replaced view")
		}
		errs = append(errs, checkFacts("screens."+id, asMap(asMap(raw["screens"])[id])["facts"])...)
		if sc.For == "" {
			if sc.Open != "" && len(sc.Tabs) == 0 {
				errs = append(errs, "screens."+id+".open: set tabs before selecting an opening tab")
			}
			if len(sc.Facts) > 0 {
				errs = append(errs, "screens."+id+".facts: only an item screen (for:) has facts")
			}
			if sc.Badge != "" {
				errs = append(errs, "screens."+id+".badge: only an item screen (for:) has a badge")
			}
		}
		if sc.Layout != nil {
			continue
		}
		if sc.Replaces != "" {
			errs = append(errs, checkReplaces("screens."+id, sc, cfg, replaced)...)
			continue
		}
		if sc.For == "" {
			if len(sc.Tabs) > 0 {
				if _, exists := asMap(asMap(raw["screens"])[id])["show"]; exists {
					errs = append(errs, "screens."+id+": set either show or tabs")
				}
				errs = append(errs, checkTabs("screens."+id+".tabs", sc.Tabs, cfg, "")...)
				if sc.Open != "" && !slices.ContainsFunc(sc.Tabs, func(t Tab) bool { return t.ID == sc.Open }) {
					errs = append(errs, fmt.Sprintf("screens.%s.open: %q is not a tab of the screen", id, sc.Open))
				}
				continue
			}
			if sc.Show.Via != "" {
				errs = append(errs, "screens."+id+".show.via: only a tab of an item screen narrows to an item")
			}
			errs = append(errs, checkShow("screens."+id+".show", sc.Show, queries)...)
			continue
		}
		if other, dup := fors[sc.For]; dup {
			errs = append(errs, fmt.Sprintf("screens.%s.for: %q already has item screen %q", id, sc.For, other))
		}
		fors[sc.For] = id
		if len(asMap(asMap(asMap(raw["screens"])[id])["show"])) > 0 {
			errs = append(errs, "screens."+id+".show: an item screen shows its tabs, not a show")
		}
		errs = append(errs, checkTabs("screens."+id+".tabs", sc.Tabs, cfg, sc.For)...)
		if sc.Open != "" && sc.Open != DetailsTab && !slices.ContainsFunc(sc.Tabs, func(t Tab) bool { return t.ID == sc.Open }) {
			errs = append(errs, fmt.Sprintf("screens.%s.open: %q is not a tab of the screen", id, sc.Open))
		}
	}
	for i, m := range c.Menu {
		if sc, ok := c.Screens[m.Screen]; !ok {
			errs = append(errs, fmt.Sprintf("menu[%d].screen: unknown screen %q", i, m.Screen))
		} else if sc.For != "" {
			errs = append(errs, fmt.Sprintf("menu[%d].screen: item screen %q needs an item; it opens from one", i, m.Screen))
		}
		if m.Weight != "" && m.Weight != "main" {
			errs = append(errs, fmt.Sprintf("menu[%d].weight: must be main or empty", i))
		}
	}
	slices.Sort(errs)
	return errs
}

// checkFacts checks the raw facts list v of the entry at: names of
// properties, each once, and no more than a Halyard page may have. It reads
// the raw list, since decoding drops a null entry.
func checkFacts(at string, v any) []string {
	list, _ := v.([]any)
	var errs []string
	if len(list) > halyard.FactsBudget {
		errs = append(errs, fmt.Sprintf("%s.facts: at most %d facts, not %d", at, halyard.FactsBudget, len(list)))
	}
	seen := map[string]bool{}
	for i, x := range list {
		name, _ := x.(string)
		switch {
		case name == "":
			errs = append(errs, fmt.Sprintf("%s.facts[%d]: must name a property", at, i))
		case seen[name]:
			errs = append(errs, fmt.Sprintf("%s.facts[%d]: %q is listed twice", at, i, name))
		}
		seen[name] = true
	}
	return errs
}

// UnknownNames reports the entity types, properties and relations that
// facts, badges, agendas and relation tags of c name and the schema lacks.
// rela does not hand [validate] the schema, so the caller logs these
// instead. The summary merges the properties
// of all types, so a property of another type passes here.
func (c *Config) UnknownNames(sum uihost.SchemaSummary) []string {
	if c == nil {
		return nil
	}
	var errs []string
	typ := func(at, name string) {
		if !slices.Contains(sum.EntityTypes, name) {
			errs = append(errs, uiconf.UIMessagePath(UIName, fmt.Sprintf("%s: unknown entity type %q", at, name)))
		}
	}
	prop := func(at, name string) {
		if !slices.ContainsFunc(sum.Properties, func(p uihost.PropertySummary) bool { return p.Name == name }) {
			errs = append(errs, uiconf.UIMessagePath(UIName, fmt.Sprintf("%s: unknown property %q", at, name)))
		}
	}
	for _, t := range slices.Sorted(maps.Keys(c.Types)) {
		style := c.Types[t]
		facts := style.Facts
		for i, f := range style.Detail {
			prop(fmt.Sprintf("types.%s.detail[%d]", t, i), f.Property)
		}
		if style.Marker != "" {
			prop("types."+t+".marker", style.Marker)
		}
		if len(style.Detail) > 0 || len(facts) > 0 || style.Marker != "" || style.ParentLine != "" || len(style.TaskSections) > 0 || style.SingleColumn {
			typ("types."+t, t)
		}
		for i, f := range facts {
			prop(fmt.Sprintf("types.%s.facts[%d]", t, i), f)
		}
	}
	rel := func(at, name, target string) {
		i := slices.IndexFunc(sum.Relations, func(r uihost.RelationSummary) bool { return r.Name == name })
		switch {
		case i < 0:
			errs = append(errs, uiconf.UIMessagePath(UIName, fmt.Sprintf("%s: unknown relation %q", at, name)))
		case target != "" && !slices.Contains(sum.EntityTypes, target):
			errs = append(errs, uiconf.UIMessagePath(UIName, fmt.Sprintf("%s: unknown entity type %q", at, target)))
		case target != "" && len(sum.Relations[i].TargetTypes) > 0 && !slices.Contains(sum.Relations[i].TargetTypes, target):
			errs = append(errs, uiconf.UIMessagePath(UIName, fmt.Sprintf("%s: relation %q does not lead to %q", at, name, target)))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.Agendas)) {
		a := c.Agendas[name]
		prop("agendas."+name+".date", a.Date)
		if a.Context != "" {
			rel("agendas."+name+".context", a.Context, a.Tag)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(c.Screens)) {
		sc := c.Screens[id]
		if len(sc.Facts) > 0 || sc.Badge != "" {
			typ("screens."+id+".for", sc.For)
		}
		for i, t := range sc.Tabs {
			for _, r := range slices.Sorted(maps.Keys(t.RelationTags)) {
				rel(fmt.Sprintf("screens.%s.tabs[%d].relation_tags.%s", id, i, r), r, t.RelationTags[r])
			}
		}
		for i, f := range sc.Facts {
			prop(fmt.Sprintf("screens.%s.facts[%d]", id, i), f)
		}
		if sc.Badge != "" {
			prop("screens."+id+".badge", sc.Badge)
		}
	}
	return errs
}

// checkReplaces checks a screen that replaces a configured list or board:
// the view exists, only this screen replaces it, and the query reads the
// view's entity type. Its show names only the query and params; the rest
// is the view's.
func checkReplaces(at string, sc Screen, cfg *uiconf.Config, replaced map[string]string) []string {
	var errs []string
	kind, id, _ := strings.Cut(sc.Replaces, ":")
	if kind != "list" && kind != "kanban" {
		return []string{at + ".replaces: must be list:<id> or kanban:<id>"}
	}
	typ, ok := cfg.ViewEntityType(kind, id)
	if !ok {
		return []string{fmt.Sprintf("%s.replaces: unknown %s %q", at, kind, id)}
	}
	if other, dup := replaced[sc.Replaces]; dup {
		errs = append(errs, fmt.Sprintf("%s.replaces: %s is already replaced by screen %q", at, sc.Replaces, other))
	}
	replaced[sc.Replaces] = strings.TrimPrefix(at, "screens.")
	if sc.For != "" || len(sc.Tabs) > 0 || sc.Show.As != "" || sc.Show.Group != "" || len(sc.Show.Fields) > 0 || sc.Show.Via != "" {
		errs = append(errs, at+": a screen that replaces a view takes only show.query and show.params")
	}
	q, ok := cfg.Queries()[sc.Show.Query]
	if !ok {
		return append(errs, fmt.Sprintf("%s.show.query: unknown query %q", at, sc.Show.Query))
	}
	if q.EntityType != typ {
		errs = append(errs, fmt.Sprintf("%s.show.query: query %q reads %s, %s reads %s", at, sc.Show.Query, q.EntityType, sc.Replaces, typ))
	}
	return append(errs, checkParams(at+".show", sc.Show, q)...)
}

func checkTabs(at string, tabs []Tab, cfg *uiconf.Config, itemType string) []string {
	item := itemType != ""
	queries := cfg.Queries()
	var errs []string
	seen := map[string]bool{DetailsTab: item}
	for i, t := range tabs {
		tat := fmt.Sprintf("%s[%d]", at, i)
		if strings.Contains(t.ID, "/") || t.ID == "." || t.ID == ".." {
			errs = append(errs, tat+".id: use a single path segment")
		}
		if t.ID == "" || seen[t.ID] {
			errs = append(errs, fmt.Sprintf("%s.id: must be set, unique and not %q", tat, DetailsTab))
		}
		seen[t.ID] = true
		for _, rel := range slices.Sorted(maps.Keys(t.RelationTags)) {
			if rel == "" || t.RelationTags[rel] == "" {
				errs = append(errs, tat+".relation_tags: map each relation to an entity type")
			}
		}
		set := 0
		for _, ok := range []bool{t.PageTab != "", t.Show.Query != "", t.Dashboard != "", t.Gantt != "", t.Form != "", t.Calendar != "", t.Grid != "", t.Sankey != "", t.Item != "", t.Document != "", t.Tool != ""} {
			if ok {
				set++
			}
		}
		if !item && set == 0 && (t.List != "" || t.Kanban != "") {
			if t.List != "" && t.Kanban != "" {
				errs = append(errs, tat+": set list or kanban, not both")
			}
			set++
		}
		if set != 1 {
			errs = append(errs, tat+": set exactly one query, configured view or form")
			continue
		}
		if kind, vid := t.Embedded(); kind != "" {
			if kind != "list" && kind != "kanban" && (t.List != "" || t.Kanban != "") {
				errs = append(errs, fmt.Sprintf("%s: a %s tab has no list or kanban", tat, kind))
			}
			if t.Show.As != "" || t.Show.Via != "" || len(t.Show.Fields) > 0 || len(t.Show.Params) > 0 || t.Show.Group != "" {
				errs = append(errs, fmt.Sprintf("%s.show: a %s tab has no show", tat, kind))
			}
			if kind == "page_tab" {
				page, tab, _ := strings.Cut(vid, "/")
				if !item || page == "" || tab == "" || strings.Contains(tab, "/") {
					errs = append(errs, tat+".page_tab: use page/tab on an item screen")
				}
				continue
			}
			if kind == "tool" {
				if item || (vid != "search" && vid != "inbox") {
					errs = append(errs, tat+".tool: use search or inbox on a standalone screen")
				}
				continue
			}
			if kind == "item" {
				if !item || (vid != "comments" && vid != "history" && vid != "channels") {
					errs = append(errs, tat+".item: use comments, channels or history on an item screen")
				}
				continue
			}
			// These views only exist in the reader's v1.Config. Their
			// builders check the id when the tab opens.
			if slices.Contains(embeddedViews, kind) {
				if item && kind != "document" {
					errs = append(errs, fmt.Sprintf("%s.%s: only standalone screens can show this view", tat, kind))
				}
				if strings.Contains(vid, "/") || vid == "." || vid == ".." {
					errs = append(errs, fmt.Sprintf("%s.%s: use a single view id", tat, kind))
				}
			} else if kind == "form" {
				typ, ok := cfg.FormEntityType(vid)
				if !ok {
					errs = append(errs, fmt.Sprintf("%s.form: unknown form %q", tat, vid))
				} else if item && typ != itemType {
					errs = append(errs, fmt.Sprintf("%s.form: form %q must edit %s", tat, vid, itemType))
				}
			} else if _, ok := cfg.ViewEntityType(kind, vid); !ok {
				errs = append(errs, fmt.Sprintf("%s.%s: unknown %s %q", tat, kind, kind, vid))
			}
			continue
		}
		if kind, vid := t.Presents(); kind != "" {
			errs = append(errs, checkPresents(tat, t, kind, vid, cfg)...)
		} else {
			errs = append(errs, checkShow(tat+".show", t.Show, queries)...)
		}
		if !item {
			if t.Show.Via != "" {
				errs = append(errs, tat+".show.via: only an item screen has an anchor")
			}
			continue
		}
		q, ok := queries[t.Show.Query]
		switch {
		case !ok:
		case t.Show.Via == "":
			errs = append(errs, tat+".show.via: a tab narrows to the item; name one of the query's anchors")
		case !slices.ContainsFunc(q.Anchors, func(a uiconf.QueryAnchor) bool { return a.Relation == t.Show.Via }):
			errs = append(errs, fmt.Sprintf("%s.show.via: %q is not an anchor of query %q", tat, t.Show.Via, t.Show.Query))
		case anchorsOver(q, t.Show.Via) > 1:
			errs = append(errs, fmt.Sprintf("%s.show.via: query %q has several anchors over %q, so the direction is unclear",
				tat, t.Show.Query, t.Show.Via))
		}
	}
	for i, t := range tabs {
		if t.AfterSave != "" && (t.Form == "" || !seen[t.AfterSave]) {
			errs = append(errs, fmt.Sprintf("%s[%d].after_save: use an existing tab id on a form tab", at, i))
		}
	}
	return errs
}

// checkPresents checks a tab that shows its query as configured view id of
// kind.
func checkPresents(at string, t Tab, kind, id string, cfg *uiconf.Config) []string {
	var errs []string
	if t.List != "" && t.Kanban != "" {
		errs = append(errs, at+": set list or kanban, not both")
	}
	if t.Show.As != "" || t.Show.Group != "" || len(t.Show.Fields) > 0 {
		errs = append(errs, fmt.Sprintf("%s.show: as, group and fields come from the %s", at, kind))
	}
	typ, ok := cfg.ViewEntityType(kind, id)
	if !ok {
		errs = append(errs, fmt.Sprintf("%s.%s: unknown %s %q", at, kind, kind, id))
	}
	q, known := cfg.Queries()[t.Show.Query]
	if !known {
		return append(errs, fmt.Sprintf("%s.show.query: unknown query %q", at, t.Show.Query))
	}
	if ok && q.EntityType != typ {
		errs = append(errs, fmt.Sprintf("%s.show.query: query %q reads %s, %s %q reads %s", at, t.Show.Query, q.EntityType, kind, id, typ))
	}
	return append(errs, checkParams(at+".show", t.Show, q)...)
}

// checkParams checks that query q declares the params s presets and that each
// has a value: rela reads an empty param as absent, which shows more rows.
func checkParams(at string, s Show, q uiconf.Query) []string {
	var errs []string
	for _, p := range slices.Sorted(maps.Keys(s.Params)) {
		def, ok := q.Params[p]
		if !ok {
			errs = append(errs, fmt.Sprintf("%s.params.%s: not a param of query %q", at, p, s.Query))
		}
		vals := s.Params[p]
		if len(vals) == 0 || slices.Contains(vals, "") {
			errs = append(errs, fmt.Sprintf("%s.params.%s: must be a value or a list of values", at, p))
		} else if ok && def.Property == "" { // a mark or query scope, on or off
			if _, err := strconv.ParseBool(vals[0]); err != nil || len(vals) > 1 {
				errs = append(errs, fmt.Sprintf("%s.params.%s: must be true or false", at, p))
			}
		}
	}
	return errs
}

// anchorsOver counts the anchors of q over relation rel.
func anchorsOver(q uiconf.Query, rel string) int {
	n := 0
	for _, a := range q.Anchors {
		if a.Relation == rel {
			n++
		}
	}
	return n
}

func checkShow(at string, s Show, queries map[string]uiconf.Query) []string {
	q, ok := queries[s.Query]
	if !ok {
		return []string{fmt.Sprintf("%s.query: unknown query %q", at, s.Query)}
	}
	var errs []string
	switch s.As {
	case AsTable, AsBoard:
	default:
		errs = append(errs, fmt.Sprintf("%s.as: must be %s or %s", at, AsTable, AsBoard))
	}
	if s.Group != "" && !slices.Contains(q.Facets, s.Group) {
		errs = append(errs, fmt.Sprintf("%s.group: %q is not a facet of query %q", at, s.Group, s.Query))
	}
	if s.As == AsBoard && s.Group == "" {
		errs = append(errs, at+".group: a board needs a group")
	}
	return append(errs, checkParams(at, s, q)...)
}

// rawValue is node n as plain data with every key as the file spells it, which
// is how the typed settings hold it. Decoding to plain data reads a key such as
// 007 as a number, and the checks of the raw block would not find it. The
// caller decodes n first: that refuses an alias cycle.
func rawValue(n *yaml.Node) any {
	switch n.Kind {
	case yaml.AliasNode:
		return rawValue(n.Alias)
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, c := range n.Content {
			out[i] = rawValue(c)
		}
		return out
	case yaml.MappingNode:
		out := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind == yaml.AliasNode {
				k = k.Alias
			}
			if k.ShortTag() != "!!merge" {
				name := k.Value
				_ = k.Decode(&name) // as the typed settings read it
				out[name] = rawValue(v)
				continue
			}
			from := []any{rawValue(v)}
			if list, ok := from[0].([]any); ok {
				from = list
			}
			for _, m := range from {
				for name, x := range asMap(m) {
					if _, own := out[name]; !own {
						out[name] = x
					}
				}
			}
		}
		return out
	}
	var v any
	if n.Decode(&v) != nil {
		return n.Value
	}
	return v
}

// checkAgendaShapes names the agenda key whose value has the wrong YAML
// type, before decoding reports it without a path.
func checkAgendaShapes(v any) []string {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return []string{"agendas: map dashboard names to agendas"}
	}
	var errs []string
	for _, name := range slices.Sorted(maps.Keys(m)) {
		a, ok := m[name].(map[string]any)
		if !ok {
			errs = append(errs, "agendas."+name+": set date, context and tag")
			continue
		}
		for _, k := range []string{"date", "context", "tag"} {
			if x, set := a[k]; set {
				if _, ok := x.(string); !ok {
					errs = append(errs, "agendas."+name+"."+k+": must be a name")
				}
			}
		}
	}
	return errs
}

// checkStringMap reports a value under key of parent that is not a map of
// names to names.
func checkStringMap(at string, parent map[string]any, key string) []string {
	v, set := parent[key]
	if !set || v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return []string{at + ": map each relation to an entity type"}
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if _, ok := m[k].(string); !ok {
			return []string{at + ": map each relation to an entity type"}
		}
	}
	return nil
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// unknownIn checks the keys of each entry of the map under key.
func unknownIn(raw map[string]any, key string, valid []string) []string {
	var errs []string
	for id, v := range asMap(raw[key]) {
		errs = append(errs, uiconf.UnknownKeysIn(key+"."+id, asMap(v), valid)...)
	}
	return errs
}
