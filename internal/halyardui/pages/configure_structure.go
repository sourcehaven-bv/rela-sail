package pages

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"gopkg.in/yaml.v3"
)

func isConfigList(v any) bool { _, ok := v.([]any); return ok }

func configLabel(c configChild) string {
	for _, child := range configChildren(c.value()) {
		switch child.key {
		case "label", "title", "name", "property", "id", "relation":
			if s, ok := child.value().(string); ok && s != "" {
				return c.key + " · " + s
			}
		}
	}
	if s, ok := c.value().(string); ok && c.pathKey == "[]" {
		return c.key + " · " + s
	}
	return c.key
}

// Keep the operation, never a mutable tree, in the review token. Moving
// a sequence element must carry its original $i with it.
type configEdit struct {
	Op, Key, Raw  string
	Index, Before int
}

func (edit configEdit) apply(ref configChild) bool {
	node := ref.value()
	m, isMap := node.(map[string]any)
	entries, _ := node.([]any)
	if isMap {
		entries, _ = m["$m"].([]any)
	}
	if edit.Before < 0 || edit.Before > len(entries) {
		return false
	}
	var item any
	switch edit.Op {
	case "Layout":
		return edit.applyLayout(ref)
	case "Add":
		value, ok := configValue(edit.Raw)
		if !ok {
			return false
		}
		item = value
		if isMap {
			if edit.Key == "" {
				return false
			}
			for _, child := range configChildren(m) {
				if child.key == edit.Key {
					return false
				}
			}
			item = []any{edit.Key, value}
		}
	case "Move", "Remove":
		if edit.Index < 0 || edit.Index >= len(entries) {
			return false
		}
		item = entries[edit.Index]
		if edit.Index < edit.Before {
			edit.Before--
		}
		if edit.Op == "Move" && edit.Index == edit.Before {
			return false
		}
		entries = slices.Delete(entries, edit.Index, edit.Index+1)
	default:
		return false
	}
	if edit.Op != "Remove" {
		entries = slices.Insert(entries, edit.Before, item)
	}
	if isMap {
		m["$m"] = entries
	} else {
		ref.pair[ref.index] = entries
	}
	return true
}

// New settings use the project's YAML notation. Convert just the new
// subtree, preserving order and rejecting aliases, duplicate keys and
// extra documents. rela owns schema and permission checks.
func configValue(raw string) (any, bool) {
	if len(raw) > 64<<10 {
		return nil, false
	}
	dec := yaml.NewDecoder(strings.NewReader(raw))
	var doc yaml.Node
	if dec.Decode(&doc) != nil || len(doc.Content) != 1 || dec.Decode(&yaml.Node{}) != io.EOF {
		return nil, false
	}
	return configNode(doc.Content[0], 0)
}

func configNode(n *yaml.Node, depth int) (any, bool) {
	if depth > 40 || n.Anchor != "" || n.Style&yaml.TaggedStyle != 0 {
		return nil, false
	}
	switch n.Kind {
	case yaml.MappingNode:
		pairs := []any{}
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Value == "" || seen[key.Value] {
				return nil, false
			}
			seen[key.Value] = true
			v, ok := configNode(n.Content[i+1], depth+1)
			if !ok {
				return nil, false
			}
			pairs = append(pairs, []any{key.Value, v})
		}
		return map[string]any{"$m": pairs}, true
	case yaml.SequenceNode:
		items := []any{}
		for _, child := range n.Content {
			v, ok := configNode(child, depth+1)
			if !ok {
				return nil, false
			}
			items = append(items, v)
		}
		return items, true
	case yaml.ScalarNode:
		switch n.Tag {
		case "!!str", "!!timestamp":
			return n.Value, true
		case "!!bool", "!!int", "!!float", "!!null":
			var v any
			if err := n.Decode(&v); err != nil {
				return nil, false
			}
			if f, ok := v.(float64); ok && (math.IsNaN(f) || math.IsInf(f, 0)) {
				return nil, false
			}
			return v, true
		}
	}
	return nil, false
}

func configureStructure(in Input, ref configChild, tree any, title string, loc url.Values, version, file, op string, isMap bool, inputs []formInput, typ string) Built {
	children := configChildren(ref.value())
	items := make([]choice, 0, len(children)+1)
	for i, c := range children {
		items = append(items, choice{Value: strconv.Itoa(i), Label: configLabel(c)})
	}
	end := strconv.Itoa(len(children))
	shortcut := op
	guided := len(inputs) > 0
	label := T(in, op)
	if guided {
		op = "Add"
	} else if op == "Add" {
		if isMap {
			inputs = append(inputs, formInput{Name: "key", Label: T(in, "Key"), Type: "text", Required: true})
		}
		inputs = append(inputs, formInput{Name: "yaml", Label: T(in, "Value (YAML)"), Type: "longtext", Required: true, Help: T(in, "Enter one value, for example true or {property: title}.")})
	} else {
		inputs = append(inputs, formInput{Name: "item", Label: T(in, "Item"), Type: "choice", Choices: items, Required: true})
	}
	if op != "Remove" && len(items) > 0 {
		positions := append(items, choice{Value: end, Label: T(in, "At the end")})
		inputs = append(inputs, formInput{Name: "before", Label: T(in, "Before"), Type: "choice", Choices: positions, Value: end, Required: true})
	}
	location := viewPath(in.Target, loc, "configure")
	p := &halyard.Page{Title: label + " · " + title}
	preview := halyard.Action{ID: "preview", Label: T(in, "Preview changes"), Kind: halyard.KindSubmit, Weight: "main", Scope: halyard.Scope{Level: halyard.LevelPage}}
	versions := map[string]string{}
	for _, f := range inputs {
		versions[f.Name] = version
		preview.Touches = append(preview.Touches, f.Name)
	}
	p.Actions = []halyard.Action{admNav("cancel", T(in, "Cancel"), location), pageForm(preview, versions, inputs...)}
	return Built{Page: p, Submit: func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		if s.Preconditions[inputs[0].Name] != version {
			return admInvalid(s, "", T(in, "Reload the configuration and try again.")), nil
		}
		edit := configEdit{Op: op, Key: admValue(s, "key"), Before: len(items)}
		edit.Raw, _ = s.Values["yaml"].(string)
		if guided {
			edit.Raw = guidedValue(shortcut, typ, s)
		}
		summary := strings.Join([]string{label, edit.Key, edit.Raw}, " ")
		if op != "Add" {
			idx, err := strconv.Atoi(admValue(s, "item"))
			if err != nil || idx < 0 || idx >= len(items) {
				return admInvalid(s, "item", T(in, "Invalid value")), nil
			}
			edit.Index = idx
			summary = T(in, op) + " " + items[idx].Label
		}
		if op != "Remove" && len(items) > 0 {
			idx, err := strconv.Atoi(admValue(s, "before"))
			if err != nil || idx < 0 || idx > len(items) {
				return admInvalid(s, "before", T(in, "Invalid value")), nil
			}
			edit.Before = idx
			position := T(in, "At the end")
			if idx < len(items) {
				position = T(in, "Before") + " " + items[idx].Label
			}
			summary = fmt.Sprintf("%s\n%s", summary, position)
		}
		if !edit.apply(ref) {
			return admInvalid(s, "", T(in, "Check the key, value and position. The change must be different.")), nil
		}
		return checkConfiguration(ctx, in, s, configChange{Version: version, Location: location, Edit: &edit}, []string{summary}, file, tree, loc)
	}}
}

// ConfigFragment decodes the same bounded YAML subset used in the configuration editor.
// A document draft uses ordinary maps, not the ordered wire representation.
func ConfigFragment(raw string) (any, error) {
	if _, ok := configValue(raw); !ok {
		return nil, fmt.Errorf("enter one YAML value without duplicate keys, aliases or tags (64 KiB maximum)")
	}
	var v any
	err := yaml.Unmarshal([]byte(raw), &v)
	return v, err
}
