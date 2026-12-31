//go:build sqlite

package designer

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	h "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"
)

func (d Draft) tabSources() []string {
	sources := d.sources(false)
	for _, key := range d.result.options("sankeys") {
		sources = append(sources, "sankey:"+key)
	}
	for _, key := range d.result.options("queries") {
		sources = append(sources, "query:"+key)
	}
	return append(sources, "tool:search", "tool:inbox")
}
func (d Draft) tabPage(p screen, x []string) (*h.Page, error) {
	if len(x) < 2 || len(x) > 3 {
		return nil, server.ErrNotFound
	}
	k := x[1]
	if k == "" && len(x) == 2 {
		p.Title = "Tabs or steps"
		fields := []input{nameInput("Intake"), keyInput(), selectInput("mode", "Navigation", []string{"tabs", "steps"}, "tabs"), selectInput("first", "Start with", d.tabSources(), ""), selectInput("second", "Then show", d.tabSources(), "tool:search"), {Name: "handoff", Label: "After saving a form on the first tab, open the second", Type: "boolean", Value: false}, {Name: "menu", Label: "Show in menu", Type: "boolean", Value: true}}
		pages.EditorForm(p.Page, "Create screen", fields)
		return p.Page, nil
	}
	value, _ := d.result.resolve([]string{"sail", "screens", k})
	sc := obj(value)
	tabs := seq(sc["tabs"])
	if len(tabs) == 0 || sc["for"] != nil {
		return nil, server.ErrNotFound
	}
	if len(x) == 2 {
		p.Title = text(sc["title"])
		if p.Title == "" {
			p.Title = title(k)
		}
		mode := "Tabs"
		if sc["mode"] == "steps" {
			mode = "Steps"
		}
		labels := map[string]string{}
		for _, tab := range tabs {
			m := obj(tab)
			id := text(m["id"])
			labels[id] = label(m, title(id))
		}
		for i, a := range tabs {
			m := obj(a)
			id := text(m["id"])
			var detail []string
			if sc["open"] == id || sc["open"] == nil && i == 0 {
				detail = append(detail, "Start here")
			}
			if prompt := text(m["prompt"]); prompt != "" {
				detail = append(detail, prompt)
			}
			if after := text(m["after_save"]); after != "" {
				detail = append(detail, "After saving → "+labels[after])
			}
			p.row(fmt.Sprintf("%d. %s", i+1, label(m, title(id))), strings.Join(detail, " · "), studio("tabs", k, strconv.Itoa(i)))
		}
		p.group(0, mode)
		p.row("Add tab", "View, query or tool", studio("tabs", k, strconv.Itoa(len(tabs))))
		p.row("Screen settings", "Header, mode and opening tab", route("browse", "sail", "screens", k))
		return p.Page, nil
	}
	i, err := strconv.Atoi(x[2])
	if err != nil || i < 0 || i > len(tabs) {
		return nil, server.ErrNotFound
	}
	fields := []input{}
	m := object{}
	if i == len(tabs) {
		p.Title = "New tab"
		fields = append(fields, keyInput(), selectInput("source", "Show", d.tabSources(), ""))
	} else {
		m = obj(tabs[i])
		p.Title = title(text(m["id"]))
		if i > 0 {
			p.action("up", "Move earlier", "")
		}
		if i < len(tabs)-1 {
			p.action("down", "Move later", "")
		}
		if len(tabs) > 1 {
			p.action("remove", "Remove tab", "Remove this tab?")
		}
	}
	fields = append(fields, input{Name: "label", Label: "Label", Type: "text", Required: true, Value: label(m, title(text(m["id"])))}, input{Name: "prompt", Label: "Instructions", Type: "longtext", Value: text(m["prompt"])})
	if i == len(tabs) {
		fields[len(fields)-2].Value = ""
	}
	if m["form"] != nil {
		options := []string{"-"}
		for _, t := range tabs {
			options = append(options, text(obj(t)["id"]))
		}
		f := selectInput("after", "After saving", options, text(m["after_save"]))
		f.Choices[0].Label = "Stay here"
		for j, item := range tabs {
			f.Choices[j+1].Label = label(obj(item), options[j+1])
		}
		fields = append(fields, f)
	}
	pages.EditorForm(p.Page, "Save tab", fields)
	return p.Page, nil
}
func (d Draft) makeTab(source, id string) (object, error) {
	if !slices.Contains(d.tabSources(), source) {
		return nil, errors.New("choose an existing view")
	}
	kind, key, _ := strings.Cut(source, ":")
	name := title(key)
	if kind != "tool" && kind != "query" {
		if viewTitle := text(obj(obj(d.result.app[kind+"s"])[key])["title"]); viewTitle != "" {
			name = viewTitle
		}
	}
	m := object{"id": id, "label": name}
	if kind == "query" {
		m["show"] = object{"query": key, "as": "table"}
	} else {
		m[kind] = key
	}
	return m, nil
}
func (d Draft) tabEdit(x []string, s *h.Submit) (string, []*Setting, error) {
	v := s.Values
	k := x[1]
	if k == "" {
		key, name, err := newKey(v)
		if err != nil {
			return "", nil, err
		}
		first, err := d.makeTab(text(v["first"]), "first")
		if err != nil {
			return "", nil, err
		}
		second, err := d.makeTab(text(v["second"]), "second")
		if err != nil {
			return "", nil, err
		}
		if v["handoff"] == true {
			if first["form"] == nil {
				return "", nil, errors.New("choose a form as the first tab to route submissions")
			}
			first["after_save"] = "second"
		}
		if v["mode"] != "tabs" && v["mode"] != "steps" {
			return "", nil, errors.New("choose tabs or steps")
		}
		sc := object{"title": name, "mode": text(v["mode"]), "tabs": []any{first, second}}
		edits := []*Setting{setting("add", sc, "sail", "screens", key)}
		if v["menu"] == true {
			edits = append(edits, setting("append", object{"screen": key, "label": name}, "sail", "menu"))
		}
		return studio("tabs", key), edits, nil
	}
	path := []string{"sail", "screens", k, "tabs"}
	node, _ := d.result.resolve(path)
	tabs := seq(node)
	i, _ := strconv.Atoi(x[2])
	to := studio("tabs", k)
	if s.Action != "save" {
		return to, []*Setting{setting(s.Action, nil, append(path, x[2])...)}, nil
	}
	var m object
	op := "append"
	if i == len(tabs) {
		id, _, err := newKey(v)
		if err != nil {
			return "", nil, err
		}
		m, err = d.makeTab(text(v["source"]), id)
		if err != nil {
			return "", nil, err
		}
	} else {
		m = maps.Clone(obj(tabs[i]))
		op = "set"
		path = append(path, x[2])
		if m["form"] != nil {
			delete(m, "after_save")
			if next := text(v["after"]); next != "" && next != "-" {
				m["after_save"] = next
			}
		}
	}
	m["label"] = strings.TrimSpace(text(v["label"]))
	if m["label"] == "" {
		return "", nil, errors.New("name this tab")
	}
	delete(m, "prompt")
	if prompt := text(v["prompt"]); prompt != "" {
		m["prompt"] = prompt
	}
	return to, []*Setting{setting(op, m, path...)}, nil
}
