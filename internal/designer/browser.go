//go:build sqlite

package designer

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"
)

func route(mode string, path ...string) string {
	b, _ := json.Marshal(path)
	return "/design/config/" + mode + "/" + base64.RawURLEncoding.EncodeToString(b)
}
func location(url string) (string, []string, error) {
	mode, encoded, _ := strings.Cut(strings.TrimPrefix(url, "/design/config/"), "/")
	var path []string
	b, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || json.Unmarshal(b, &path) != nil || len(path) < 1 || len(path) > 40 {
		return "", nil, server.ErrNotFound
	}
	return mode, path, nil
}

func (d Draft) catalogPage(p screen) {
	p.Title = "Configuration"
	// Keep the full catalog available, with the most common destinations
	// grouped up front. The wizard still uses the original catalog order.
	primary := []string{"schema/entities", "schema/relations", "app/forms", "app/lists", "app/spaces", "sail/screens"}
	for _, key := range primary {
		for _, f := range catalog {
			if f.root+"/"+f.key == key {
				d.catalogRow(p, f)
				break
			}
		}
	}
	p.group(0, "Structure and navigation")
	for i := 0; i < len(catalog); {
		group := catalog[i].group
		start := len(p.Blocks)
		for i < len(catalog) && catalog[i].group == group {
			f := catalog[i]
			i++
			if !slices.Contains(primary, f.root+"/"+f.key) {
				d.catalogRow(p, f)
			}
		}
		p.group(start, group)
	}
	start := len(p.Blocks)
	for _, key := range []string{"schema", "app", "sail", "flows"} {
		p.row(title(key), "All settings", route("browse", key))
	}
	p.group(start, "Advanced")
}

func (d Draft) catalogRow(p screen, f feature) {
	path := []string{f.root, f.key}
	detail := ""
	if v, ok := d.result.resolve(path); ok {
		detail = short(v)
		if f.shape == "map" {
			if entries, ok := v.(object); ok {
				detail = counted(len(entries), "item")
			}
		}
	}
	p.row(f.title, detail, route("browse", path...))
}

func short(v any) string {
	switch x := v.(type) {
	case object:
		for _, k := range []string{"title", "label", "name", "id", "property", "relation"} {
			if s, ok := x[k].(string); ok && s != "" {
				return s
			}
		}
		return counted(len(x), "setting")
	case []any:
		return counted(len(x), "item")
	}
	return compact(text(v))
}
func compact(s string) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > 95 {
		return string(r[:94]) + "…"
	}
	return string(r)
}

func (d Draft) configPage(p screen, apple bool) (*h.Page, error) {
	if p.Path == "/design/config" {
		d.catalogPage(p)
		return p.Page, nil
	}
	mode, path, err := location(p.Path)
	if err != nil {
		return nil, err
	}
	node, exists := d.result.resolve(path)
	if !exists && node == nil && !(mode == "assistant" && isDetailPath(path) && d.properties(path[2]) != nil) {
		return nil, server.ErrNotFound
	}
	f := lookup(path)
	p.Title = title(path[len(path)-1])
	if len(path) == 2 && f != nil {
		p.Title = f.title
	}
	parent, _ := d.result.resolve(path[:len(path)-1])
	switch mode {
	case "assistant":
		if !apple || lookup(path) == nil {
			return nil, server.ErrNotFound
		}
		p.Title = "Apple Intelligence"
		p.row(p.Title, "", "")
	case "browse":
		start := 0
		if len(path) > 2 {
			p.row("Back to "+title(path[len(path)-2]), "", route("browse", path[:len(path)-1]...))
		} else {
			p.row("Configuration", "", "/design/config")
		}
		start = len(p.Blocks)
		switch v := node.(type) {
		case object:
			for _, k := range slices.Sorted(maps.Keys(v)) {
				if path[0] == "app" && len(path) == 2 && path[1] == "app" && k == "name" {
					p.row("Name", d.Name, "/design/settings")
					continue
				}
				p.row(title(k), short(v[k]), route("browse", append(slices.Clone(path), k)...))
			}
		case []any:
			for i, item := range v {
				p.row(fmt.Sprintf("%d · %s", i+1, short(item)), "", route("browse", append(slices.Clone(path), strconv.Itoa(i))...))
			}
		default:
			p.row(p.Title, short(node), route("value", path...))
		}
		p.group(start, p.Title)
		start = len(p.Blocks)
		if fieldsFor(path, false) != "" {
			p.row("Edit settings", "", route("form", path...))
		}
		if _, ok := node.(object); ok || seq(node) != nil {
			if fieldsFor(path, true) != "" {
				p.row("Add item", "Guided setup", route("create", path...))
			}
			p.row("Add custom value", "YAML or JSON", route("add", path...))
			if len(path) > 1 {
				p.row("Edit as YAML", "All options", route("value", path...))
			}
		}
		if apple && len(path) > 1 && lookup(path) != nil {
			p.row("Suggest changes", "Apple Intelligence", route("assistant", path...))
		}
		p.group(start, "Edit")
		if items, ok := parent.([]any); ok {
			n, _ := strconv.Atoi(path[len(path)-1])
			if n > 0 {
				p.action("up", "Move up", "")
			}
			if n+1 < len(items) {
				p.action("down", "Move down", "")
			}
		}
		if exists && len(path) > 1 {
			p.action("remove", "Remove "+p.Title, "Remove this setting from the copy?")
		}
	case "create", "form":
		if fieldsFor(path, mode == "create") == "" {
			return nil, server.ErrNotFound
		}
		d.guided(p, path, node, mode == "create")
	case "value", "add":
		if mode == "value" && len(path) < 2 {
			return nil, server.ErrNotFound
		}
		var inputs []input
		val := ""
		if mode == "add" {
			if _, isMap := node.(object); isMap {
				inputs = append(inputs, input{Name: "key", Label: "Key", Type: "text", Required: true})
			}
			p.Title = "Add to " + p.Title
		} else if exists {
			val = fragment(node)
		}
		hint := "Enter a single YAML value. JSON is also accepted."
		if f != nil && f.example != "" {
			hint += " Example: " + f.example
		}
		typ := "longtext"
		if _, ok := node.(bool); ok && mode == "value" {
			typ = "boolean"
		}
		field := input{Name: "value", Label: "Value", Type: typ, Value: val, Help: hint, Required: true}
		if typ == "boolean" {
			field.Value = node
			field.Help = ""
			field.Required = false
		}
		inputs = append(inputs, field)
		pages.EditorForm(p.Page, "Apply", inputs)
	default:
		return nil, server.ErrNotFound
	}
	return p.Page, nil
}

func fieldsFor(path []string, adding bool) string {
	f := lookup(path)
	if f == nil {
		return ""
	}
	n := len(path)
	if adding {
		n++
	}
	if n == 2 && f.shape == "object" || n == 3 && f.shape != "object" {
		return f.fields
	}
	if f.root == "sail" && f.key == "groups" && n == 4 {
		return "id use label view entity select span+ presentation+"
	}
	if n == 5 && len(path) >= 4 {
		switch path[3] {
		case "properties":
			return propertyFields
		case "navigation":
			return navFields
		case "layout":
			return "id use label view entity select span+ presentation+"
		case "sections":
			return "heading source display render fields+ columns+ group_by empty_message link children parent_columns+ child_columns+ create+ totals+ sort+"
		case "columns":
			if f.key == "kanbans" {
				return "value label icon collapsed?"
			}
			return "property relation direction label sortable? link+ face busy+ render primary? widget on off other"
		case "fields":
			return "property label placeholder help hint widget required? required_when visible_when clear_when_hidden? default+ hidden? transitions+ keep_on_add_another? span#"
		case "relations":
			return "relation direction target_type@entity label help hint required? visible_when widget display+ properties+ fields+ empty_message"
		case "cards":
			return "title list@lists query@queries display group_by+ property columns+ sort+ limit# match+ width+ hide_empty? permission scope+ records+"
		case "tabs":
			if f.root == "sail" {
				return "id label show+ dashboard gantt form list kanban page_tab relation_tags+ document tool item calendar grid sankey after_save prompt"
			}
			return "id " + navFields + " detail prompt walk done_when scope+"
		case "sources":
			if f.key == "calendars" {
				return "entity_type@entity date end_date summary description label color max_span+"
			}
			return "start end committed where+ label color"
		}
	}
	return ""
}

func spec(token string) (string, string) {
	name, target, _ := strings.Cut(token, "@")
	if target != "" {
		return name, target
	}
	return strings.TrimRight(name, "+?#"), ""
}

// Names used in the configuration file stay stable when a label changes.
var entitySettings = map[string]struct{ label, help string }{
	"label":            {"Singular name", "How one record appears in the app, such as Task."},
	"label_plural":     {"Plural name", "Used for collections of records, such as Tasks."},
	"description":      {"Description", "Explain what belongs in this kind of record."},
	"display_property": {"Record name field", "Enter the field key to show in links and lists. Leave it blank to let Sail choose."},
	"id_type":          {"ID style", "Use short for a compact code, sequential for increasing numbers or manual to enter IDs yourself."},
	"id_prefix":        {"ID prefix", "Text at the start of a new ID, such as TAS-."},
	"id_caps":          {"Short ID letter case", "Use upper or lower for letters after the prefix. The default is upper."},
	"notice":           {"Notice", "A message shown on every record of this type."},
	"color":            {"Color", "The color used to represent this type in diagrams."},
	"border_color":     {"Border color", "The outline color for this type in diagrams."},
	"abstract":         {"Shared definition", "Choose Yes to define fields for other record types without storing records here."},
	"extends":          {"Inherit from", "Enter the key of a shared definition to reuse its fields."},
	"aliases":          {"Other names", "Alternative names that also refer to this record type."},
	"properties":       {"Fields", "Defines the information each record can hold. Use the field editor for individual changes."},
	"faces":            {"Content versions", "Define separate versions of a record’s content, such as draft and published."},
	"query_scopes":     {"Search scopes", "Name reusable filters that limit which records a query can return."},
}

func (d Draft) guided(p screen, path []string, node any, adding bool) {
	var fields []input
	m := obj(node)
	if adding {
		p.Title = "Add to " + p.Title
		if m != nil {
			fields = append(fields, input{Name: "key", Label: "Key", Type: "text", Required: true})
		}
		m = nil
	}
	specs := fieldsFor(path, adding)
	for _, token := range strings.Fields(specs) {
		key, target := spec(token)
		v, ok := m[key]
		in := input{Name: key, Label: title(key), Type: "text", Value: v}
		if path[0] == "schema" && path[1] == "entities" && (len(path) == 3 && !adding || len(path) == 2 && adding) {
			if info, ok := entitySettings[key]; ok {
				in.Label, in.Help = info.label, info.help
			}
		}
		if specs == propertyFields {
			in.Help = fieldHelp[key]
		}
		if key == "body" && path[0] == "app" && path[1] == "forms" {
			in.Label = "Notes section"
			in.Help = notesHelp
		}
		switch {
		case strings.HasSuffix(token, "+"):
			in.Type = "longtext"
			in.Help = strings.TrimSpace(in.Help + " YAML or JSON")
			if ok {
				in.Value = fragment(v)
			}
		case strings.HasSuffix(token, "?"):
			in.Type = "choice"
			in.Choices = []baseline.Choice{{Label: "Default", Value: "default"}, {Label: "Yes", Value: "true"}, {Label: "No", Value: "false"}}
			in.Value = "default"
			if ok {
				in.Value = text(v)
			}
		case strings.HasSuffix(token, "#"):
			in.Type = "number"
		case target != "":
			choices := d.result.options(target)
			if len(choices) > 0 && (v == nil || slices.Contains(choices, text(v))) {
				in.Type = "choice"
				for _, k := range choices {
					in.Choices = append(in.Choices, baseline.Choice{Label: k, Value: k})
				}
			}
		default:
			if _, ok := v.(string); v != nil && !ok {
				continue
			}
		}
		fields = append(fields, in)
	}
	pages.EditorForm(p.Page, "Apply", fields)
}

func (d Draft) editSetting(s *h.Submit) (*Setting, string, error) {
	mode, path, err := location(s.Path)
	if err != nil {
		return nil, "", err
	}
	node, _ := d.result.resolve(path)
	to := route("browse", path...)
	c := &Setting{Path: path, Operation: "set"}
	if s.Action != "save" {
		c.Operation = s.Action
		return c, route("browse", path[:len(path)-1]...), nil
	}
	get := func(k string) string { return strings.TrimSpace(text(s.Values[k])) }
	adding := mode == "create" || mode == "add"
	if adding {
		if _, ok := node.([]any); ok {
			c.Operation = "append"
		} else {
			c.Path = append(slices.Clone(path), get("key"))
			c.Operation = "add"
		}
	}
	c.Value = text(s.Values["value"])
	if mode == "form" || mode == "create" {
		m := maps.Clone(obj(node))
		if adding || m == nil {
			m = object{}
		}
		for _, token := range strings.Fields(fieldsFor(path, adding)) {
			k, _ := spec(token)
			raw := get(k)
			if _, present := s.Values[k]; !present {
				continue
			}
			switch {
			case raw == "" || strings.HasSuffix(token, "?") && raw == "default":
				delete(m, k)
			case strings.HasSuffix(token, "?"):
				b, err := strconv.ParseBool(raw)
				if err != nil {
					return nil, "", errors.New("choose yes or no")
				}
				m[k] = b
			case strings.HasSuffix(token, "#"):
				n, err := strconv.Atoi(raw)
				if err != nil {
					return nil, "", fmt.Errorf("%s must be a whole number", title(k))
				}
				m[k] = n
			case strings.HasSuffix(token, "+"):
				value, err := pages.ConfigFragment(raw)
				if err != nil {
					return nil, "", fmt.Errorf("%s: %w", title(k), err)
				}
				m[k] = value
			default:
				m[k] = raw
			}
		}
		c.Value = fragment(m)
	}
	return c, to, nil
}
