//go:build sqlite

package designer

import (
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

func studio(path ...string) string { return route("studio", path...) }
func studioKeys(m any) []string    { return slices.Sorted(maps.Keys(obj(m))) }
func selectInput(key, name string, choices []string, value string) input {
	f := input{Name: key, Label: name, Type: "choice", Required: true, Value: value}
	for _, v := range choices {
		f.Choices = append(f.Choices, baseline.Choice{Label: title(v), Value: v})
	}
	if value == "" && len(choices) > 0 {
		f.Value = choices[0]
	}
	return f
}
func setting(op string, v any, path ...string) *Setting {
	return &Setting{Path: path, Operation: op, Value: fragment(v)}
}
func newKey(v object) (string, string, error) {
	name := strings.TrimSpace(text(v["label"]))
	k := strings.TrimSpace(text(v["key"]))
	if k == "" {
		k = strings.Trim(keyWords.ReplaceAllString(strings.ToLower(name), "_"), "_")
	}
	if name == "" || !designKey.MatchString(k) {
		return "", "", errors.New("enter a label and a lowercase key")
	}
	return k, name, nil
}
func (d Draft) sources(groups bool) []string {
	var out []string
	for _, kind := range []string{"list", "kanban", "form", "dashboard", "calendar", "gantt", "grid", "document"} {
		for _, key := range studioKeys(d.result.app[kind+"s"]) {
			out = append(out, kind+":"+key)
		}
	}
	if groups {
		for _, key := range studioKeys(obj(d.result.roots()["sail"])["groups"]) {
			out = append(out, "group:"+key)
		}
	}
	return out
}
func (d Draft) layoutField(a []any, groups bool) (input, map[string]string) {
	var cells []pages.LayoutCell
	b, _ := json.Marshal(a)
	_ = json.Unmarshal(b, &cells)
	return pages.LayoutInput("Layout", cells, d.sources(groups))
}
func layoutPath(kind, k string) []string {
	path := []string{"sail", kind, k}
	if kind == "screens" {
		path = append(path, "layout")
	}
	return path
}

var widths = []string{"slim", "compact", "medium", "expanded", "wide"}

func (d Draft) studio(p screen, x []string) (*h.Page, error) {
	sail := obj(d.result.roots()["sail"])
	switch x[0] {
	case "detail":
		return d.detailPage(p, x)
	case "presentation":
		return d.presentationPage(p, x)
	case "tabs":
		return d.tabPage(p, x)
	case "automation":
		return d.automationPage(p, x)
	case "references":
		if len(x) != 2 || obj(d.result.schema["entities"])[x[1]] == nil {
			return nil, server.ErrNotFound
		}
		p.Title = "Used by " + title(x[1])
		for _, f := range catalog {
			path := []string{f.root, f.key}
			v, _ := d.result.resolve(path)
			for _, key := range studioKeys(v) {
				if f.key == "entities" && key == x[1] {
					continue
				}
				if references(obj(v)[key], x[1]) {
					p.row(title(key), f.title, route("browse", f.root, f.key, key))
				}
			}
		}
		if len(p.Blocks) == 0 {
			p.row("No direct references", "Expressions and scripts may still use this entity.", "")
		}
		return p.Page, nil
	case "screens", "groups":
	default:
		return nil, server.ErrNotFound
	}
	kind := x[0]
	screenMode := kind == "screens"
	p.Title = "Screens and navigation"
	if len(x) == 1 {
		p.row("List presentation", "Choose the app default and customize each list", studio("presentation"))
		for _, collection := range []string{"screens", "groups"} {
			start := len(p.Blocks)
			for _, k := range studioKeys(sail[collection]) {
				v := obj(sail[collection])[k]
				to := studio(collection, k, "expanded")
				if collection == "screens" && obj(v)["layout"] == nil {
					to = route("browse", "sail", collection, k)
					if len(seq(obj(v)["tabs"])) > 0 && obj(v)["for"] == nil {
						to = studio("tabs", k)
					}
				}
				name := text(obj(v)["title"])
				if name == "" {
					name = title(k)
				}
				p.row(name, k, to)
			}
			p.row("New "+strings.TrimSuffix(collection, "s"), "Choose a starting view", studio(collection, ""))
			if collection == "screens" {
				p.row("New tabs or steps", "Combine views and route form submissions", studio("tabs", ""))
			}
			p.group(start, title(collection))
		}
		start := len(p.Blocks)
		for i, item := range seq(sail["menu"]) {
			m := obj(item)
			p.row(label(m, text(m["screen"])), text(m["weight"]), route("browse", "sail", "menu", strconv.Itoa(i)))
		}
		p.row("Edit menu", "Labels, icons and order", route("browse", "sail", "menu"))
		p.row("Queries", "Filter the data behind a view", route("browse", "app", "queries"))
		p.row("Forms", "Customize input fields", route("browse", "app", "forms"))
		p.group(start, "Navigation and data")
		return p.Page, nil
	}
	k := x[1]
	if k == "" && len(x) == 2 {
		p.Title = "New " + strings.TrimSuffix(kind, "s")
		views := d.sources(screenMode)
		if len(views) == 0 {
			p.row("Add a view", "", "/design/view")
			return p.Page, nil
		}
		fields := []input{nameInput("Planning"), keyInput(), selectInput("source", "First view", views, "")}
		if screenMode {
			fields = append(fields, input{Name: "menu", Label: "Show in menu", Type: "boolean", Value: true})
		}
		pages.EditorForm(p.Page, "Create", fields)
		return p.Page, nil
	}
	path := layoutPath(kind, k)
	v, _ := d.result.resolve(path)
	areas := seq(v)
	if len(areas) == 0 || len(x) < 3 {
		return nil, server.ErrNotFound
	}
	p.Title = title(k)
	if len(x) == 3 && slices.Contains(widths, x[2]) {
		w := x[2]
		start := 0
		used := 0
		line := 1
		for i, a := range areas {
			m := obj(a)
			n, _ := strconv.Atoi(text(obj(m["span"])[w]))
			if n < 1 || n > 12 {
				n = 12
			}
			if n+used > 12 {
				p.group(start, fmt.Sprintf("Row %d · %s", line, title(w)))
				start = len(p.Blocks)
				line++
				used = 0
			}
			detail := text(m["view"]) + text(m["use"]) + text(m["entity"])
			p.row(label(m, text(m["id"])), fmt.Sprintf("%s · %d/12 %s", detail, n, text(obj(m["presentation"])[w])), studio(kind, k, "area", strconv.Itoa(i)))
			used += n
		}
		p.group(start, fmt.Sprintf("Row %d · %s", line, title(w)))
		start = len(p.Blocks)
		for _, size := range widths {
			if size != w {
				p.row(title(size), "", studio(kind, k, size))
			}
		}
		p.group(start, "Preview another width")
		p.row("Add area", "", studio(kind, k, "area", strconv.Itoa(len(areas))))
		p.row("Visual layout", "Arrange areas with the web layout control", studio(kind, k, "canvas"))
		p.row("All settings", "Selection links, labels and order", route("browse", "sail", kind, k))
		return p.Page, nil
	}
	if len(x) == 3 && x[2] == "canvas" {
		field, _ := d.layoutField(areas, screenMode)
		pages.EditorForm(p.Page, "Apply layout", []input{field})
		return p.Page, nil
	}
	if len(x) != 4 || x[2] != "area" {
		return nil, server.ErrNotFound
	}
	i, err := strconv.Atoi(x[3])
	if err != nil || i < 0 || i > len(areas) {
		return nil, server.ErrNotFound
	}
	m := object{}
	fields := []input{}
	if i < len(areas) {
		m = obj(areas[i])
		p.Title = title(text(m["id"]))
		if i > 0 {
			p.action("up", "Move earlier", "")
		}
		if i < len(areas)-1 {
			p.action("down", "Move later", "")
		}
		if len(areas) > 1 {
			p.action("remove", "Remove area", "Remove this area from the layout?")
		}
	} else {
		fields = append(fields, input{Name: "id", Type: "text", Label: "Area key", Required: true})
	}
	source := text(m["view"])
	if m["use"] != nil {
		source = "group:" + text(m["use"])
	}
	if source != "" || i == len(areas) {
		choices := d.sources(screenMode)
		if source != "" && !slices.Contains(choices, source) {
			choices = append(choices, source)
		}
		fields = append(fields, selectInput("source", "View", choices, source))
	}
	fields = append(fields, input{Name: "label", Label: "Label", Type: "text", Value: text(m["label"])})
	for _, size := range widths {
		n := text(obj(m["span"])[size])
		if n == "" {
			n = "12"
		}
		fields = append(fields, selectInput(size, title(size)+" · columns", strings.Fields("1 2 3 4 5 6 7 8 9 10 11 12"), n))
	}
	pages.EditorForm(p.Page, "Save area", fields)
	return p.Page, nil
}

func references(v any, key string) bool {
	switch val := v.(type) {
	case object:
		for k, item := range val {
			if k == key || references(item, key) {
				return true
			}
		}
	case []any:
		for _, item := range val {
			if references(item, key) {
				return true
			}
		}
	case string:
		return val == key
	}
	return false
}

func (d Draft) studioEdit(x []string, s *h.Submit) (string, []*Setting, error) {
	if x[0] == "detail" {
		return d.detailEdit(x, s)
	}
	if x[0] == "presentation" {
		return d.presentationEdit(x, s.Values)
	}
	if x[0] == "tabs" {
		return d.tabEdit(x, s)
	}
	if x[0] == "automation" {
		return d.automationEdit(x, s.Values)
	}
	v := s.Values
	kind, k := x[0], x[1]
	screenMode := kind == "screens"
	source := text(v["source"])
	assign := func(m object) error {
		if !slices.Contains(d.sources(screenMode), source) {
			return errors.New("choose a configured view")
		}
		delete(m, "view")
		delete(m, "use")
		if group, ok := strings.CutPrefix(source, "group:"); ok {
			m["use"] = group
		} else {
			m["view"] = source
		}
		return nil
	}
	if k == "" {
		key, name, err := newKey(v)
		if err != nil {
			return "", nil, err
		}
		area := object{"id": "first"}
		if err := assign(area); err != nil {
			return "", nil, err
		}
		var value any = []any{area}
		if screenMode {
			value = object{"title": name, "layout": value}
		}
		edits := []*Setting{setting("add", value, "sail", kind, key)}
		if screenMode && v["menu"] == true {
			edits = append(edits, setting("append", object{"screen": key, "label": name, "weight": "main"}, "sail", "menu"))
		}
		return studio(kind, key, "expanded"), edits, nil
	}
	path := layoutPath(kind, k)
	node, _ := d.result.resolve(path)
	areas := seq(node)
	to := studio(kind, k, "expanded")
	if x[2] == "canvas" {
		_, sources := d.layoutField(areas, screenMode)
		rows, ok := pages.LayoutRows(text(v["layout"]), sources)
		if !ok {
			return "", nil, errors.New("check area identifiers")
		}
		old := map[string]object{}
		for _, a := range areas {
			old[text(obj(a)["id"])] = obj(a)
		}
		for _, row := range rows {
			for key, val := range old[text(row["id"])] {
				if key != "span" && key != "presentation" {
					row[key] = val
				}
			}
		}
		return to, []*Setting{setting("set", rows, path...)}, nil
	}
	i, _ := strconv.Atoi(x[3])
	if s.Action != "save" {
		return to, []*Setting{setting(s.Action, nil, append(path, x[3])...)}, nil
	}
	m := object{"id": text(v["id"])}
	op := "append"
	if i < len(areas) {
		m = maps.Clone(obj(areas[i]))
		op = "set"
		path = append(path, x[3])
	} else if !designKey.MatchString(text(m["id"])) {
		return "", nil, errors.New("use a lowercase area key")
	}
	if i == len(areas) || source != "" && source != text(m["view"]) && source != "group:"+text(m["use"]) {
		if err := assign(m); err != nil {
			return "", nil, err
		}
	}
	if name := text(v["label"]); name != "" {
		m["label"] = name
	} else {
		delete(m, "label")
	}
	span := object{}
	for _, size := range widths {
		n, err := strconv.Atoi(text(v[size]))
		if err != nil || n < 1 || n > 12 {
			return "", nil, errors.New("choose a width from 1 to 12")
		}
		if n != 12 {
			span[size] = n
		}
	}
	delete(m, "span")
	if len(span) > 0 {
		m["span"] = span
	}
	return to, []*Setting{setting(op, m, path...)}, nil
}
