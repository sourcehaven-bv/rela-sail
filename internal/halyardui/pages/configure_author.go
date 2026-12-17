package pages

import (
	"context"
	"maps"
	"slices"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

func authorShortcut(file string, keys []string) string {
	path := strings.Join(keys, ".")
	switch file {
	case "schema":
		if len(keys) == 3 && keys[0] == "entities" && keys[2] == "properties" {
			return "New property"
		}
		if len(keys) == 3 && keys[0] == "types" && keys[2] == "values" {
			return "Add option"
		}
		return map[string]string{"entities": "New entity type", "relations": "New relation", "types": "New choice list", "validations": "New validation"}[path]
	case "flows":
		if path == "triggers" {
			return "New automation"
		}
	case "data_entry":
		if path == "dashboards" {
			return "New dashboard"
		}
		if path == "dashboard.cards" || len(keys) == 3 && keys[0] == "dashboards" && keys[2] == "cards" {
			return "Add card"
		}
		path = strings.TrimPrefix(path, "spaces.[].")
		for strings.HasSuffix(path, ".[].items") {
			path = strings.TrimSuffix(path, ".[].items")
		}
		if path == "navigation" {
			return "Add navigation entry"
		}
	}
	return ""
}

func authorInputs(ctx context.Context, in Input, tree any, op string, isMap bool) ([]formInput, error) {
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return nil, err
	}
	var inputs []formInput
	add := func(name, label, kind string, required bool, choices ...choice) {
		inputs = append(inputs, formInput{Name: name, Label: T(in, label), Type: kind, Required: required, Choices: choices})
	}
	options := func(keys ...string) []choice {
		var out []choice
		for _, k := range keys {
			out = append(out, choice{Value: k, Label: k})
		}
		return out
	}
	types := options(slices.Sorted(maps.Keys(schema.Entities))...)
	if isMap {
		add("key", "Key", "text", true)
	}
	switch op {
	case "New entity type":
		add("label", "Label", "text", true)
		add("plural", "Plural", "text", true)
		add("id_type", "ID type", "choice", true, options("manual", "sequential", "short")...)
		add("id_prefix", "ID prefix", "text", false)
	case "New property":
		kinds := options("string", "integer", "decimal", "boolean", "date", "datetime")
		for _, c := range configChildren(configGet(tree, "types")) {
			kinds = append(kinds, choice{Value: c.key, Label: c.key})
		}
		add("type", "Type", "choice", true, kinds...)
		add("label", "Label", "text", false)
		add("required", "Required", "boolean", false)
		add("list", "Multiple values", "boolean", false)
	case "New choice list":
		add("values", "One option per line", "longtext", true)
	case "Add option":
		add("value", "Value", "text", true)
	case "New relation":
		add("label", "Label", "text", true)
		add("from", "From", "multichoice", true, types...)
		add("to", "To", "multichoice", true, types...)
		add("inverse", "Inverse name", "text", false)
	case "New validation":
		add("name", "Name", "text", true)
		add("entity_type", "Entity type", "choice", true, types...)
		add("when", "When (one filter per line)", "longtext", false)
		add("then", "Require (one filter per line)", "longtext", true)
		add("severity", "Severity", "choice", true, options("error", "warning")...)
	case "New automation":
		add("description", "Description", "text", true)
		add("entity", "Entity type", "choice", true, types...)
		add("property", "When property", "text", true)
		add("becomes", "Changes to", "text", true)
		add("set", "Set property", "text", true)
		add("value", "Value", "text", true)
	case "New dashboard", "Add card":
		add("title", "Title", "text", true)
		add("query", "Query", "text", true)
		add("display", "Display", "choice", true, options("count", "breakdown")...)
		add("group_by", "Group by", "text", false)
	case "Add navigation entry":
		add("label", "Label", "text", true)
		var targets []choice
		for _, kind := range []string{"list", "kanban", "dashboard", "page", "calendar", "gantt", "grid"} {
			for _, c := range configChildren(configGet(tree, kind+"s")) {
				id := kind + ":" + c.key
				targets = append(targets, choice{Value: id, Label: id})
			}
		}
		for _, c := range types {
			targets = append(targets, choice{Value: "entities:" + c.Value, Label: c.Label})
		}
		add("destination", "Destination", "choice", true, targets...)
	}
	return inputs, nil
}

func authorValue(op string, s *halyard.Submit) any {
	text := func(key string) string { return admValue(s, key) }
	lines := func(key string) []string {
		var result []string
		for _, line := range strings.Split(text(key), "\n") {
			if v := strings.TrimSpace(line); v != "" {
				result = append(result, v)
			}
		}
		return result
	}
	obj := map[string]any{}
	put := func(keys ...string) {
		for _, key := range keys {
			if v := text(key); v != "" {
				obj[key] = v
			}
		}
	}
	switch op {
	case "New entity type":
		put("label", "plural", "id_type", "id_prefix")
		obj["properties"] = map[string]any{"title": map[string]any{"type": "string", "required": true}}
	case "New property":
		put("label", "type")
		for _, k := range []string{"list", "required"} {
			if s.Values[k] == true {
				obj[k] = true
			}
		}
	case "New relation":
		put("label", "inverse")
		obj["from"], obj["to"] = stringList(s.Values["from"]), stringList(s.Values["to"])
	case "New choice list":
		values := lines("values")
		if len(values) == 0 {
			return nil
		}
		obj["values"] = values
	case "Add option":
		return text("value")
	case "New validation":
		put("name", "entity_type", "severity")
		if when := lines("when"); len(when) > 0 {
			obj["when"] = when
		}
		obj["then"] = lines("then")
	case "New automation":
		put("description")
		obj["on"] = map[string]any{"entity": []string{text("entity")}, "property": text("property"), "becomes": text("becomes")}
		obj["outputs"] = []any{map[string]any{"set": map[string]any{"properties": map[string]string{text("set"): text("value")}}}}
	case "New dashboard", "Add card":
		put("title", "query", "display", "group_by")
		if op == "New dashboard" {
			return map[string]any{"title": text("title"), "cards": []any{obj}}
		}
	case "Add navigation entry":
		kind, id, ok := strings.Cut(text("destination"), ":")
		if !ok || !slices.Contains([]string{"entities", "list", "kanban", "dashboard", "page", "calendar", "gantt", "grid"}, kind) {
			return nil
		}
		put("label")
		obj[kind] = id
	default:
		return nil
	}
	return obj
}
