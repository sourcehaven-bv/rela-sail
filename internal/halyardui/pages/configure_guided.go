package pages

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"
)

// A shortcut builds a single Add operation. Preview, review, version
// checks and save all use the same path as an operator-supplied value.
func configShortcut(keys []string) string {
	switch {
	case slices.Equal(keys, []string{"lists"}):
		return "New list"
	case slices.Equal(keys, []string{"kanbans"}):
		return "New board"
	case slices.Equal(keys, []string{"forms"}):
		return "New form"
	case len(keys) == 3 && keys[0] == "lists" && keys[2] == "columns":
		return "Add column"
	case len(keys) == 3 && keys[0] == "forms" && keys[2] == "fields",
		len(keys) == 5 && keys[0] == "forms" && keys[2] == "steps" && keys[3] == "[]" && keys[4] == "fields":
		return "Add field"
	}
	return ""
}

func guidedConfig(ctx context.Context, in Input, ref configChild, tree any, title string, loc url.Values, version, op string, keys []string) (Built, error) {
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	typ := in.Target.Query.Get("type")
	if len(keys) > 1 {
		view := configGet(configGet(tree, keys[0]), keys[1])
		typ, _ = configGet(view, "entity_type").(string)
	} else if typ == "" {
		p := &halyard.Page{Title: T(in, op), Actions: []halyard.Action{admNav("cancel", T(in, "Cancel"), viewPath(in.Target, loc, "configure"))}}
		for i, n := range slices.Sorted(maps.Keys(schema.Entities)) {
			dest := maps.Clone(loc)
			dest.Set("op", op)
			dest.Set("type", n)
			id := "type" + strconv.Itoa(i)
			p.Blocks = append(p.Blocks, admEntry(id, admOr(schema.Entities[n].Label, n), n))
			p.Actions = append(p.Actions, admOpen("select:"+id, T(in, "Select"), id, viewPath(in.Target, dest, "configure")))
		}
		return Built{Page: p}, nil
	}
	def, ok := schema.Entities[typ]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	var props, groups []choice
	for _, n := range slices.Sorted(maps.Keys(def.Properties)) {
		prop := def.Properties[n]
		c := choice{Value: n, Label: propLabel(prop, n)}
		props = append(props, c)
		if !prop.List && len(propValues(schema, prop)) > 0 {
			groups = append(groups, c)
		}
	}
	var inputs []formInput
	if len(keys) == 1 {
		inputs = []formInput{
			{Name: "key", Label: T(in, "Key"), Type: "text", Required: true},
			{Name: "title", Label: T(in, "Title"), Type: "text", Required: true},
		}
		if op == "New board" {
			if len(groups) == 0 {
				p := admNoticePage(title, T(in, "This type has no single-choice properties for board columns."))
				p.Actions = append(p.Actions, admNav("back", T(in, "Back"), viewPath(in.Target, loc, "configure")))
				return Built{Page: p}, nil
			}
			inputs = append(inputs, formInput{Name: "column_property", Label: T(in, "Columns by"), Type: "choice", Choices: groups, Required: true}, formInput{Name: "card_title", Label: T(in, "Card title"), Type: "choice", Choices: props})
		}
		inputs = append(inputs, formInput{Name: "properties", Label: T(in, "Properties"), Type: "multichoice", Choices: props, Required: op != "New board"})
	} else {
		inputs = []formInput{
			{Name: "property", Label: T(in, "Property"), Type: "choice", Choices: props, Required: true},
			{Name: "label", Label: T(in, "Label"), Type: "text"},
		}
		if op == "Add column" {
			inputs = append(inputs, formInput{Name: "sortable", Label: T(in, "Sortable"), Type: "boolean", Value: false})
		} else {
			inputs = append(inputs, formInput{Name: "help", Label: T(in, "Help"), Type: "text"}, formInput{Name: "placeholder", Label: T(in, "Placeholder"), Type: "text"})
		}
	}
	return configureStructure(in, ref, tree, title+" · "+typ, loc, version, "data_entry", op, len(keys) == 1, inputs, typ), nil
}

func guidedValue(op, typ string, s *halyard.Submit) string {
	var value any
	switch op {
	case "New list", "New form", "New board":
		key := "columns"
		if op == "New form" {
			key = "fields"
		}
		fields := []map[string]string{}
		for _, name := range stringList(s.Values["properties"]) {
			fields = append(fields, map[string]string{"property": name})
		}
		if op == "New board" {
			card := map[string]any{"fields": fields}

			if title := admValue(s, "card_title"); title != "" {
				card["title"] = title
			}
			value = map[string]any{"title": admValue(s, "title"), "entity_type": typ, "column_property": admValue(s, "column_property"), "card": card}
			break
		}
		if len(fields) == 0 {
			return ""
		}
		value = map[string]any{"title": admValue(s, "title"), "entity_type": typ, key: fields}
	case "Add column", "Add field":
		field := map[string]any{"property": admValue(s, "property")}
		if label := admValue(s, "label"); label != "" {
			field["label"] = label
		}
		if op == "Add column" {
			if s.Values["sortable"] == true {
				field["sortable"] = true
			}
		} else {
			for _, key := range []string{"help", "placeholder"} {
				if v := admValue(s, key); v != "" {
					field[key] = v
				}
			}
		}
		value = field
	default:
		value = authorValue(op, s)
		if value == nil {
			return ""
		}
	}
	b, _ := json.MarshalIndent(value, "", "  ")
	return string(b)
}
