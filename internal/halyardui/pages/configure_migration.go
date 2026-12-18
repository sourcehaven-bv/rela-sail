package pages

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

type schemaChange struct {
	Owner, From, To string
	Option          bool
}

func migrationForm(in Input, snap configSnapshot, tree any, keys []string, children []configChild, loc url.Values, label string) Built {
	option := keys[0] == "types"
	var choices []choice
	for _, c := range children {
		key := c.key
		if option {
			key, _ = c.value().(string)
		}
		if key != "" {
			choices = append(choices, choice{Value: key, Label: key})
		}
	}
	from := formInput{Name: "from", Label: T(in, "From"), Type: "choice", Choices: choices, Required: true}
	to := formInput{Name: "to", Label: T(in, "To"), Type: "text", Required: true}
	if option {
		to.Type = "choice"
		to.Choices = choices
	}
	location := viewPath(in.Target, loc, "configure")
	p := &halyard.Page{Title: label + " · " + keys[1]}
	a := halyard.Action{ID: "preview", Kind: halyard.KindSubmit, Label: T(in, "Preview changes"), Scope: halyard.Scope{Level: halyard.LevelPage}, Touches: []string{"from"}}
	p.Actions = []halyard.Action{admNav("cancel", T(in, "Cancel"), location), pageForm(a, map[string]string{"from": snap.Version}, from, to)}
	return Built{Page: p, Submit: func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		if s.Preconditions["from"] != snap.Version {
			return admInvalid(s, "from", T(in, "Reload the configuration and try again.")), nil
		}
		m := schemaChange{keys[1], admValue(s, "from"), admValue(s, "to"), option}
		body, changes, ok := m.draft(snap, tree)
		if !ok {
			return admInvalid(s, "to", T(in, "Invalid value")), nil
		}
		return previewDraft(ctx, in, s, configChange{Version: snap.Version, Location: location, Migration: &m}, changes, body, loc)
	}}
}

func (m schemaChange) draft(snap configSnapshot, schema any) (map[string]any, []string, bool) {
	if m.From == "" || m.To == "" || m.From == m.To {
		return nil, nil, false
	}
	body := map[string]any{"base_version": snap.Version, "schema": schema}
	changes := []string{fmt.Sprintf("%s · %s → %s", m.Owner, m.From, m.To)}
	if m.Option {
		def, ok := mapPath(schema, "types", m.Owner)
		values := anyStrings(configGet(def, "values"))
		i := slices.Index(values, m.From)
		if !ok || i < 0 || !slices.Contains(values, m.To) {
			return nil, nil, false
		}
		vals := configGet(def, "values").([]any)
		configSet(def, "values", slices.Delete(vals, i, i+1))
		for _, key := range []string{"initial", "default"} {
			if configGet(def, key) == m.From {
				configSet(def, key, m.To)
			}
		}
		var mappings []map[string]string
		for _, e := range configChildren(configGet(schema, "entities")) {
			for _, p := range configChildren(configGet(e.value(), "properties")) {
				if configGet(p.value(), "type") != m.Owner {
					continue
				}
				if configGet(p.value(), "default") == m.From {
					configSet(p.value().(map[string]any), "default", m.To)
				}
				mappings = append(mappings, map[string]string{"entity_type": e.key, "property": p.key, "from": m.From, "to": m.To})
				changes = append(changes, e.key+"."+p.key)
			}
		}
		body["value_mappings"] = mappings
		return body, changes, true
	}
	entity, _ := mapPath(schema, "entities", m.Owner)
	props := configGet(entity, "properties")
	if configGet(props, m.From) == nil || configGet(props, m.To) != nil {
		return nil, nil, false
	}
	body["renames"] = []map[string]string{{"entity_type": m.Owner, "from": m.From, "to": m.To}}
	for _, p := range configChildren(props) {
		if p.key == m.From {
			p.pair[0] = m.To
		}
	}
	if configGet(entity, "display_property") == m.From {
		configSet(entity, "display_property", m.To)
		changes = append(changes, "schema.display_property")
	}
	for _, rule := range configChildren(configGet(schema, "validations")) {
		if configGet(rule.value(), "entity_type") == m.Owner {
			m.references(rule.value(), "validations."+rule.key, &changes, false)
		}
	}
	m.references(configGet(entity, "default_sort"), "default_sort", &changes, false)
	for _, file := range []struct {
		name string
		raw  json.RawMessage
	}{{"data_entry", snap.DataEntry}, {"flows", snap.Flows}} {
		if len(file.raw) == 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(file.raw))
		dec.UseNumber()
		var tree any
		if dec.Decode(&tree) != nil {
			return nil, nil, false
		}
		before := len(changes)
		if file.name == "data_entry" {
			m.views(schema, tree, &changes)
		} else {
			m.triggers(tree, &changes)
		}
		if len(changes) != before {
			body[file.name] = tree
		}
	}
	return body, changes, true
}

func names(v any) []string {
	if name, ok := v.(string); ok {
		return []string{name}
	}
	return anyStrings(v)
}

func (m schemaChange) views(schema, tree any, changes *[]string) {
	for _, v := range configChildren(configGet(tree, "views")) {
		entry, _ := configGet(configGet(v.value(), "entry"), "type").(string)
		m.sections(schema, v.value(), entry, "views."+v.key, changes)
	}
	for _, section := range []string{"lists", "forms", "kanbans", "queries"} {
		for _, view := range configChildren(configGet(tree, section)) {
			owners := names(configGet(view.value(), "entity_type"))
			base := section + "." + view.key
			if section == "forms" && len(owners) == 1 {
				m.sections(schema, configGet(view.value(), "side_panel"), owners[0], base+".side_panel", changes)
			}
			if slices.Contains(owners, m.Owner) {
				m.references(view.value(), base, changes, false)
			}
			if section != "kanbans" {
				continue
			}
			for _, f := range configChildren(configGet(configGet(view.value(), "card"), "fields")) {
				rel, _ := configGet(f.value(), "relation").(string)
				if rel == "" {
					continue
				}
				def, _ := mapPath(schema, "relations", rel)
				from, to := names(configGet(def, "from")), names(configGet(def, "to"))
				direction := configGet(f.value(), "direction")
				if direction == "incoming" || direction != "outgoing" && !slices.ContainsFunc(owners, func(t string) bool { return slices.Contains(from, t) }) {
					to = from
				}
				if slices.Contains(to, m.Owner) && configGet(f.value(), "property") == m.From {
					configSet(f.value().(map[string]any), "property", m.To)
					*changes = append(*changes, base+".card.fields."+f.key)
				}
			}
		}
	}
}

func (m schemaChange) triggers(tree any, changes *[]string) {
	for _, rule := range configChildren(configGet(tree, "triggers")) {
		path := "triggers." + rule.key
		on := configGet(rule.value(), "on")
		own := slices.Contains(names(configGet(on, "entity")), m.Owner)
		if own {
			m.references(on, path+".on", changes, true)
		}
		for _, out := range configChildren(configGet(rule.value(), "outputs")) {
			base := path + ".outputs." + out.key
			create := configGet(out.value(), "create")
			if configGet(create, "type") == m.Owner {
				m.renameKey(configGet(create, "properties"), base+".create", changes)
			}
			if own {
				m.renameKey(configGet(configGet(out.value(), "set"), "properties"), base+".set", changes)
				m.references(out.value(), base, changes, true)
			}
		}
	}
}
func (m schemaChange) renameKey(node any, path string, changes *[]string) {
	for _, p := range configChildren(node) {
		if p.key == m.From && configGet(node, m.To) == nil {
			p.pair[0] = m.To
			*changes = append(*changes, path+".properties."+m.From)
		}
	}
}

// Only replace exact references. Keep labels and properties of related records intact.
func (m schemaChange) references(root any, base string, changes *[]string, trigger bool) {
	expr := regexp.MustCompile(`\b(form|entity|old|new)\.` + regexp.QuoteMeta(m.From) + `($|[^a-zA-Z0-9_-])`)
	var visit func(any, string, string)
	visit = func(node any, path, parent string) {
		for _, child := range configChildren(node) {
			key := child.key
			if key == "side_panel" {
				continue
			}
			if child.pathKey == "[]" {
				key = parent
			}
			next := path + "." + child.key
			text, ok := child.value().(string)
			if !ok {
				visit(child.value(), next, key)
				continue
			}
			updated := text
			if trigger || key == "visible_when" || key == "required_when" {
				updated = expr.ReplaceAllStringFunc(text, func(ref string) string {
					prefix, rest, _ := strings.Cut(ref, ".")
					return prefix + "." + m.To + strings.TrimPrefix(rest, m.From)
				})
			}
			if (key == "when" || key == "then" || key == "where") && strings.HasPrefix(text, m.From) && len(text) > len(m.From) && strings.ContainsRune("=<>!", rune(text[len(m.From)])) {
				updated = m.To + text[len(m.From):]
			}
			if text == m.From && parent != "properties" && configGet(node, "relation") == nil {
				switch key {
				case "property", "column_property", "swimlane_property", "group_by", "unset":
					updated = m.To
				case "title":
					if parent == "card" {
						updated = m.To
					}
				}
			}
			if updated != text {
				child.pair[child.index] = updated
				*changes = append(*changes, next)
			}
		}
	}
	visit(root, base, "")
}

// A section's fields refer to its traversal result, which may have a
// different type from the entry itself.
func (m schemaChange) sections(schema, view any, entry, path string, changes *[]string) {
	targets := map[string][]string{"entry": {entry}}
	for _, step := range configChildren(configGet(view, "traverse")) {
		name, _ := configGet(step.value(), "collect_as").(string)
		if name == "" {
			continue
		}
		for key, side := range map[string]string{"follow": "to", "follow_incoming": "from"} {
			rel, _ := configGet(step.value(), key).(string)
			if rel == "" {
				continue
			}
			def, _ := mapPath(schema, "relations", rel)
			targets[name] = names(configGet(def, side))
		}
	}
	for _, sec := range configChildren(configGet(view, "sections")) {
		source, _ := configGet(sec.value(), "source").(string)
		if slices.Contains(targets[source], m.Owner) {
			m.references(sec.value(), path+".sections."+sec.key, changes, false)
		}
	}
}
