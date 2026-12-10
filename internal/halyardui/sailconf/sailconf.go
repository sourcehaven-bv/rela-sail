// Package sailconf reads rela-sail's own block of data-entry.yaml,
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
//	        icon: <icon name>
//	        tones: {<property>: {<value>: <tone>}}
//	    screens:
//	      <id>:
//	        title: <text>
//	        icon: <icon name>
//	        show:
//	          query: <rela query>
//	          as: table | board
//	          group: <facet of the query>   # required for board
//	          params: {<param>: <value or list>}
//	          fields: [<property>]          # columns or card fields
//	    menu:
//	      - {label: <text>, screen: <id>, icon: <icon name>, weight: main}
package sailconf

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// UIName is the name rela-sail registers under: its block is `ui.sail:`.
const UIName = "sail"

// Version is the block version this build reads.
const Version = 1

func init() {
	uiconf.RegisterUI(UIName, validate)
}

// Config is `ui.sail:`. Its zero value is an absent block, which keeps
// today's pages.
type Config struct {
	Version int                  `yaml:"version"`
	Types   map[string]TypeStyle `yaml:"types"`
	Screens map[string]Screen    `yaml:"screens"`
	Menu    []MenuEntry          `yaml:"menu"`
	// Queries are rela's `queries:`, which the screens name.
	Queries map[string]uiconf.Query `yaml:"-"`
}

// TypeStyle is how records of one entity type look wherever they appear.
type TypeStyle struct {
	Icon string `yaml:"icon"`
	// Tones maps a property and one of its values to a tone.
	Tones map[string]map[string]string `yaml:"tones"`
}

// Tone is the tone of value of property prop on type typ, or "".
func (c *Config) Tone(typ, prop, value string) string {
	if c == nil {
		return ""
	}
	return c.Types[typ].Tones[prop][value]
}

// Screen is one operator-defined screen: a view over one query.
type Screen struct {
	Title string `yaml:"title"`
	Icon  string `yaml:"icon"`
	Show  Show   `yaml:"show"`
}

// Show names what a screen shows and how.
type Show struct {
	Query  string         `yaml:"query"`
	As     string         `yaml:"as"`
	Group  string         `yaml:"group"`
	Params map[string]any `yaml:"params"`
	Fields []string       `yaml:"fields"`
}

// ParamValues are the screen's preset params as request values.
func (s Show) ParamValues() map[string][]string {
	out := make(map[string][]string, len(s.Params))
	for k, v := range s.Params {
		switch t := v.(type) {
		case []any:
			for _, x := range t {
				out[k] = append(out[k], fmt.Sprint(x))
			}
		default:
			out[k] = []string{fmt.Sprint(t)}
		}
	}
	return out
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
	topKeys    = []string{"version", "types", "screens", "menu"}
	typeKeys   = []string{"icon", "tones"}
	screenKeys = []string{"title", "icon", "show"}
	showKeys   = []string{"query", "as", "group", "params", "fields"}
	menuKeys   = []string{"label", "screen", "icon", "weight"}
	tones      = []string{"neutral", "info", "active", "waiting", "success", "warning", "danger"}
)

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
	var raw map[string]any
	if err := sec.Decode(&raw); err != nil {
		return []string{": " + err.Error()}
	}
	errs := uiconf.UnknownKeysIn("", raw, topKeys)
	errs = append(errs, unknownIn(raw, "types", typeKeys)...)
	errs = append(errs, unknownIn(raw, "screens", screenKeys)...)
	errs = append(errs, uiconf.UnknownKeysInList("menu", raw["menu"], menuKeys)...)
	if screens, ok := raw["screens"].(map[string]any); ok {
		for id, s := range screens {
			if m, ok := s.(map[string]any); ok {
				errs = append(errs, uiconf.UnknownKeysIn("screens."+id+".show", asMap(m["show"]), showKeys)...)
			}
		}
	}
	var c Config
	if err := sec.Decode(&c); err != nil {
		return append(errs, ": "+err.Error())
	}
	if c.Version != Version {
		errs = append(errs, fmt.Sprintf("version: must be %d", Version))
	}
	for _, typ := range slices.Sorted(maps.Keys(c.Types)) {
		for _, prop := range slices.Sorted(maps.Keys(c.Types[typ].Tones)) {
			for val, tone := range c.Types[typ].Tones[prop] {
				if !slices.Contains(tones, tone) {
					errs = append(errs, fmt.Sprintf("types.%s.tones.%s.%s: tone %q is not one of %s",
						typ, prop, val, tone, strings.Join(tones, ", ")))
				}
			}
		}
	}
	queries := cfg.Queries()
	for _, id := range slices.Sorted(maps.Keys(c.Screens)) {
		errs = append(errs, checkShow("screens."+id+".show", c.Screens[id].Show, queries)...)
	}
	for i, m := range c.Menu {
		if _, ok := c.Screens[m.Screen]; !ok {
			errs = append(errs, fmt.Sprintf("menu[%d].screen: unknown screen %q", i, m.Screen))
		}
		if m.Weight != "" && m.Weight != "main" {
			errs = append(errs, fmt.Sprintf("menu[%d].weight: must be main or empty", i))
		}
	}
	slices.Sort(errs)
	return errs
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
	for _, p := range slices.Sorted(maps.Keys(s.Params)) {
		if _, ok := q.Params[p]; !ok {
			errs = append(errs, fmt.Sprintf("%s.params.%s: not a param of query %q", at, p, s.Query))
		}
	}
	return errs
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
