//go:build sqlite

package designer

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	h "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"
)

func (d design) spacePicker() *input {
	spaces := seq(d.app["spaces"])
	if len(spaces) < 2 {
		return nil
	}
	f := input{Name: "space", Label: "Space", Type: "choice", Required: true}
	for i, item := range spaces {
		m := obj(item)
		id := text(m["id"])
		if i == 0 {
			f.Value = id
		}
		f.Choices = append(f.Choices, baseline.Choice{Label: label(m, id), Value: id})
	}
	return &f
}

var viewKinds = []baseline.Choice{{Value: "lists", Label: "List"}, {Value: "kanbans", Label: "Kanban board"}, {Value: "calendars", Label: "Calendar"}, {Value: "gantts", Label: "Gantt timeline"}, {Value: "dashboards", Label: "Dashboard"}}

func (d Draft) viewPage(p screen) (*h.Page, error) {
	p.Title = "Add a view"
	if p.Path == "/design/view" {
		for _, key := range d.result.options("entity") {
			p.row(label(obj(obj(d.result.schema["entities"])[key]), key), "", "/design/view/"+key)
		}
		return p.Page, nil
	}
	parts := strings.Split(strings.TrimPrefix(p.Path, "/design/view/"), "/")
	k := parts[0]
	entity := obj(obj(d.result.schema["entities"])[k])
	if entity == nil {
		return nil, server.ErrNotFound
	}
	if len(parts) == 1 {
		for _, kind := range viewKinds {
			p.row(kind.Label, label(entity, k), p.Path+"/"+kind.Value)
		}
		p.row("More views", "Grids, diagrams and pages", "/design/config")
		return p.Page, nil
	}
	kind := parts[1]
	n := slices.IndexFunc(viewKinds, func(c baseline.Choice) bool { return c.Value == kind })
	if n < 0 {
		return nil, server.ErrNotFound
	}
	p.Title = "New " + strings.ToLower(viewKinds[n].Label)
	fields := []input{{Name: "label", Label: "Title", Type: "text", Required: true}, keyInput()}
	props := obj(entity["properties"])
	picker := func(key, name string, valid func(object) bool) {
		f := input{Name: key, Label: name, Type: "choice", Required: true}
		for _, id := range sortedKeys(props) {
			m := obj(props[id])
			if valid(m) {
				f.Choices = append(f.Choices, baseline.Choice{Value: id, Label: label(m, id)})
			}
		}
		if len(f.Choices) == 0 {
			p.row("Add a field first", name, "/design/field/"+k)
			return
		}
		f.Value = f.Choices[0].Value
		fields = append(fields, f)
	}
	date := func(m object) bool { return m["type"] == "date" || m["type"] == "datetime" }
	switch kind {
	case "kanbans":
		picker("column", "Group by a choice field", func(m object) bool { return len(d.result.values(m)) > 0 && m["list"] != true })
	case "calendars":
		picker("date", "Date field", date)
	case "gantts":
		picker("start", "Start date", date)
		picker("end", "End date", date)
		fields = append(fields, input{Name: "hierarchy", Label: "Hierarchy relationship", Type: "text", Required: true})
	case "lists":
		fields = append(fields, input{Name: "columns", Label: "Columns", Type: "multichoice", Choices: propertyChoices(props), Value: []string{"title"}})
	case "dashboards":
		pickerList := input{Name: "list", Label: "Show list", Type: "choice", Required: true}
		for _, key := range d.result.options("lists") {
			if obj(obj(d.result.app["lists"])[key])["entity_type"] == k {
				pickerList.Choices = append(pickerList.Choices, baseline.Choice{Value: key, Label: key})
			}
		}
		if len(pickerList.Choices) == 0 {
			p.row("Create a list first", "", "/design/view/"+k+"/lists")
		} else {
			pickerList.Value = pickerList.Choices[0].Value
			fields = append(fields, pickerList)
		}
	}
	if len(p.Blocks) > 0 {
		return p.Page, nil
	}
	if space := d.result.spacePicker(); space != nil {
		fields = append(fields, *space)
	}
	fields = append(fields, input{Name: "menu", Label: "Show in navigation", Type: "boolean", Value: true})
	pages.EditorForm(p.Page, "Add view", fields)
	return p.Page, nil
}
func propertyChoices(m object) []baseline.Choice {
	var choices []baseline.Choice
	for _, key := range sortedKeys(m) {
		choices = append(choices, baseline.Choice{Label: label(obj(m[key]), key), Value: key})
	}
	return choices
}
func (d design) values(m object) []any {
	v := m["values"]
	if v == nil {
		v = obj(obj(d.schema["types"])[text(m["type"])])["values"]
	}
	if keys, ok := v.([]string); ok {
		var out []any
		for _, k := range keys {
			out = append(out, k)
		}
		return out
	}
	return seq(v)
}
func (e *Editor) addView(d Draft, s *h.Submit) (string, error) {
	path := strings.Split(s.Path, "/")
	k, kind := path[3], path[4]
	change, err := d.result.makeView(k, kind, s.Values)
	if err != nil {
		return "", err
	}
	d.Changes = append(d.Changes, Change{Kind: "configure", Setting: change})
	return route("browse", change.Path...), e.commit(d)
}

func (d design) makeView(k, kind string, values object) (*Setting, error) {
	get := func(key string) string { return strings.TrimSpace(text(values[key])) }
	name, key := get("label"), get("key")
	if key == "" {
		key = strings.Trim(keyWords.ReplaceAllString(strings.ToLower(name), "_"), "_")
	}
	if name == "" || !designKey.MatchString(key) {
		return nil, errors.New("enter a title and a lowercase view key")
	}
	entry := object{"title": name}
	props := obj(obj(obj(d.schema["entities"])[k])["properties"])
	if props == nil {
		return nil, errors.New("choose an existing entity")
	}
	switch kind {
	case "lists":
		entry["entity_type"] = k
		var cols []any
		for _, id := range seq(values["columns"]) {
			if props[text(id)] == nil {
				return nil, errors.New("choose existing columns")
			}
			cols = append(cols, object{"property": id})
		}
		if len(cols) == 0 {
			cols = []any{object{"property": "title"}}
		}
		entry["columns"] = cols
		if form, _ := d.form(k); form != "" {
			entry["create_form"] = form
		}
	case "kanbans":
		col := get("column")
		m := obj(props[col])
		var columns []any
		for _, value := range d.values(m) {
			columns = append(columns, object{"value": value, "label": title(text(value))})
		}
		if len(columns) == 0 {
			return nil, errors.New("choose an enumerated field")
		}
		entry["entity_type"] = k
		entry["columns"] = columns
		entry["column_property"] = col
		entry["card"] = object{"title": "title"}
	case "calendars":
		if t := obj(props[get("date")])["type"]; t != "date" && t != "datetime" {
			return nil, errors.New("choose a date field")
		}
		entry["sources"] = []any{object{"entity_type": k, "date": get("date"), "summary": "title"}}
	case "gantts":
		if obj(d.schema["relations"])[get("hierarchy")] == nil {
			return nil, errors.New("choose a relationship for the hierarchy")
		}
		entry["hierarchy"] = []any{get("hierarchy")}
		entry["sources"] = object{k: object{"start": get("start"), "end": get("end")}}
	case "dashboards":
		if obj(obj(d.app["lists"])[get("list")])["entity_type"] != k {
			return nil, errors.New("select an existing list for this entity")
		}
		entry["cards"] = []any{object{"title": name, "list": get("list"), "display": "count"}}
	default:
		return nil, errors.New("choose a supported view")
	}
	change := &Setting{Path: []string{"app", kind, key}, Operation: "add", Value: fragment(entry)}
	if get("menu") == "true" {
		change.Navigate = true
		change.Space = get("space")
	}
	return change, nil
}
func (d design) addNavigation(c *Setting, value any) error {
	if len(c.Path) != 3 || c.Path[0] != "app" || c.Operation != "add" {
		return errors.New("choose a new view")
	}
	dest := map[string]string{"lists": "list", "kanbans": "kanban", "calendars": "calendar", "gantts": "gantt", "dashboards": "dashboard", "grids": "grid", "sankeys": "sankey", "pages": "page", "documents": "document"}[c.Path[1]]
	if dest == "" {
		return fmt.Errorf("cannot navigate to %s", c.Path[1])
	}
	target := d.app
	if spaces := seq(d.app["spaces"]); len(spaces) > 0 {
		target = nil
		for _, item := range spaces {
			if c.Space == "" || obj(item)["id"] == c.Space {
				target = obj(item)
				break
			}
		}
		if target == nil {
			return errors.New("choose a space")
		}
	}
	name := text(obj(value)["title"])
	if name == "" {
		name = title(c.Path[2])
	}
	target["navigation"] = append(seq(target["navigation"]), object{dest: c.Path[2], "label": name})
	return nil
}
