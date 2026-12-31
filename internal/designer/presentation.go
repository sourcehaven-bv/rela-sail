//go:build sqlite

package designer

import (
	"errors"
	"maps"
	"slices"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"
)

func listTitle(view object, id string) string {
	if name := text(view["title"]); name != "" {
		return name
	}
	return title(id)
}

func (d Draft) presentationFields(id string) []input {
	sail := obj(d.result.roots()["sail"])
	style := obj(obj(sail["lists"])[id])
	layout := input{Name: "layout", Label: "Layout", Type: "choice", Required: true, Choices: []baseline.Choice{
		{Value: "automatic", Label: "Automatic"}, {Value: "table", Label: "Table"}, {Value: "split", Label: "List & Detail"}, {Value: "comparison", Label: "Table & Detail"},
	}, Help: "Use a table to compare records, or keep the selected record beside the list. Narrow windows open records one at a time."}
	creation := input{Name: "creation", Label: "New records", Type: "choice", Value: "form", Choices: []baseline.Choice{
		{Value: "automatic", Label: "Automatic"}, {Value: "inline", Label: "Inline"}, {Value: "form", Label: "Full form"},
	}, Help: "On Mac, inline entry starts in the list. Automatic uses it for simple forms."}
	if id == "" {
		if v := text(sail["creation"]); v != "" {
			creation.Value = v
		}
		layout.Value = "automatic"
		if v := text(sail["list_layout"]); v != "" {
			layout.Value = v
		}
		return []input{layout, creation}
	}
	list := obj(obj(d.result.app["lists"])[id])
	if list == nil {
		return nil
	}
	layout.Choices = append([]baseline.Choice{{Value: "inherit", Label: "App default"}}, layout.Choices...)
	layout.Value = "inherit"
	if v := text(style["layout"]); v != "" {
		layout.Value = v
	}
	fields := []input{layout}
	columns := []baseline.Choice{{Value: "title", Label: "Record title"}}
	var badges, images, screens []baseline.Choice
	typ := text(list["entity_type"])
	props := d.properties(typ)
	for _, raw := range seq(list["columns"]) {
		col := obj(raw)
		key := text(col["property"])
		if key == "" {
			key = text(col["relation"])
		}
		if key == "" || key == "title" {
			continue
		}
		name := label(col, label(obj(props[key]), title(key)))
		opt := baseline.Choice{Value: key, Label: name}
		columns = append(columns, opt)
		if len(d.result.values(obj(props[key]))) > 0 {
			badges = append(badges, opt)
		}
	}
	for _, k := range sortedKeys(props) {
		if obj(obj(props[k])["display"])["image"] == true {
			images = append(images, baseline.Choice{Value: k, Label: label(obj(props[k]), title(k))})
		}
	}
	for _, k := range sortedKeys(obj(sail["screens"])) {
		screen := obj(obj(sail["screens"])[k])
		if typ != "" && text(screen["for"]) == typ {
			screens = append(screens, baseline.Choice{Value: k, Label: listTitle(screen, k)})
		}
	}
	add := func(key, name, def string, choices []baseline.Choice) {
		value := text(style[key])
		if value == "" {
			value = "default"
		}
		fields = append(fields, input{Name: key, Label: name, Type: "choice", Value: value, Choices: append([]baseline.Choice{{Value: "default", Label: def}}, choices...)})
	}
	if len(columns) > 1 {
		add("heading", "Title", "Record title", columns[1:])
		add("subtitle", "Subtitle", "None", columns[1:])
		add("trailing", "Trailing value", "None", columns[1:])
	}
	if len(badges) > 0 {
		fields = append(fields, input{Name: "badges", Type: "multichoice", Choices: badges, Label: "Badges", Value: style["badges"]})
	}
	add("preview", "Preview text", "None", append([]baseline.Choice{{Value: "body", Label: "Notes excerpt"}}, columns[1:]...))
	add("thumbnail", "Thumbnail", "Automatic", append([]baseline.Choice{{Value: "initials", Label: "Initials"}, {Value: "none", Label: "None"}}, images...))
	if len(screens) > 0 {
		add("detail", "Detail screen", "Default", screens)
	}
	form := obj(obj(d.result.app["forms"])[text(list["create_form"])])
	if form == nil {
		return fields
	}
	creation.Choices = append([]baseline.Choice{{Value: "inherit", Label: "App default"}}, creation.Choices...)
	creation.Value = "inherit"
	if v := text(style["creation"]); v != "" {
		creation.Value = v
	}
	fields = append(fields, creation)
	titles, notes, quick := d.composerChoices(form, props)
	add("primary", "First field", "Automatic", titles)
	add("notes", "Notes", "Automatic", append([]baseline.Choice{{Value: "none", Label: "None"}}, notes...))
	if len(quick) > 0 {
		fields = append(fields, input{Name: "quick", Type: "multichoice", Choices: quick, Label: "Quick actions", Value: style["quick"], Help: "Choose up to three fields to show below the title. Leave blank for automatic choices."})
	}
	after := text(style["after_create"])
	if after == "" {
		after = "stay"
	}
	fields = append(fields, input{Name: "after_create", Label: "After creating", Type: "choice", Value: after, Choices: []baseline.Choice{
		{Value: "stay", Label: "Stay in list"}, {Value: "open", Label: "Open record"}, {Value: "another", Label: "Add another inline"},
	}})
	return fields
}

func (d Draft) composerChoices(form, props object) (titles, notes, quick []baseline.Choice) {
	if form["body"] == true {
		notes = append(notes, baseline.Choice{Value: "body", Label: "Description"})
	}
	for _, raw := range seq(form["fields"]) {
		f := obj(raw)
		key := text(f["property"])
		prop := obj(props[key])
		if rel := text(f["relation"]); rel != "" {
			key = rel
			if text(f["direction"]) == "incoming" {
				r := obj(obj(d.result.schema["relations"])[rel])
				if inv := text(obj(r["inverse"])["id"]); inv != "" {
					key = inv
				}
			}
		}
		if key == "" {
			continue
		}
		opt := baseline.Choice{Value: key, Label: label(f, label(prop, title(key)))}
		if f["hidden"] == true || prop["list"] == true {
			continue
		}
		switch {
		case f["relation"] != nil, prop["type"] == "date", prop["type"] == "boolean", len(d.result.values(prop)) > 0:
			quick = append(quick, opt)
		case f["widget"] == "markdown", f["widget"] == "textarea", prop["type"] == "markdown":
			notes = append(notes, opt)
		case prop["type"] == "string":
			titles = append(titles, opt)
			notes = append(notes, opt)
			quick = append(quick, opt)
		}
	}
	return
}

func (d Draft) presentationPage(p screen, x []string) (*h.Page, error) {
	p.Title = "List presentation"
	if len(x) == 1 {
		p.row("App default", "Layout and creation style for new lists", studio("presentation", ""))
		for _, id := range sortedKeys(obj(d.result.app["lists"])) {
			l := obj(obj(d.result.app["lists"])[id])
			p.row(listTitle(l, id), title(text(l["entity_type"])), studio("presentation", id))
		}
		return p.Page, nil
	}
	if len(x) != 2 {
		return nil, server.ErrNotFound
	}
	fields := d.presentationFields(x[1])
	if len(fields) == 0 {
		return nil, server.ErrNotFound
	}
	p.Title = "Default list layout"
	if x[1] != "" {
		p.Title = listTitle(obj(obj(d.result.app["lists"])[x[1]]), x[1]) + " · Presentation"
	}
	pages.EditorForm(p.Page, "Apply", fields)
	return p.Page, nil
}

func (d Draft) presentationEdit(x []string, v object) (string, []*Setting, error) {
	if len(x) != 2 {
		return "", nil, server.ErrNotFound
	}
	id := x[1]
	fields := d.presentationFields(id)
	if len(fields) == 0 || text(v["layout"]) == "" {
		return "", nil, errors.New("choose a layout")
	}
	path := []string{"sail", "lists", id}
	if id == "" {
		path = []string{"sail", "list_layout"}
	}
	original, exists := d.result.resolve(path)
	style := maps.Clone(obj(original))
	if style == nil {
		style = object{}
	}
	for _, f := range fields {
		raw, ok := v[f.Name]
		if !ok {
			continue
		}
		values := []any{raw}
		if f.Type == "multichoice" {
			values = seq(raw)
			if f.Name == "quick" && len(values) > 3 {
				return "", nil, errors.New("choose up to three quick actions")
			}
		}
		for _, item := range values {
			if !slices.ContainsFunc(f.Choices, func(c baseline.Choice) bool { return c.Value == text(item) }) {
				return "", nil, errors.New("choose an available " + f.Label)
			}
		}
		if len(values) == 0 || raw == "inherit" || raw == "default" {
			delete(style, f.Name)
		} else {
			style[f.Name] = raw
		}
	}
	var value any = style
	if id == "" {
		value = style["layout"]
	}
	op := "add"
	if exists {
		op = "set"
	}
	changes := []*Setting{setting(op, value, path...)}
	if id == "" && style["creation"] != nil {
		op = "add"
		if _, ok := d.result.resolve([]string{"sail", "creation"}); ok {
			op = "set"
		}
		changes = append(changes, setting(op, style["creation"], "sail", "creation"))
	}
	return studio("presentation"), changes, nil
}
