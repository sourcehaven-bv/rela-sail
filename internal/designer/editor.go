//go:build sqlite

package designer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/domain/manifest"
	"github.com/sourcehaven-bv/halyard/go/server"
)

// One editor owns a private draft. Only the host chooses filesystem paths.
type Editor struct {
	mu         sync.Mutex
	source     Request
	original   Result
	apple      bool
	current    Draft
	undo, redo []Draft
	revision   int
	trial      *luaTrial
	exported   bool
}

type Draft struct {
	Name    string   `json:"name"`
	Changes []Change `json:"changes"`
	result  Result
}

func New(r Request, apple bool) (*Editor, error) {
	if r.AppName == "" {
		r.AppName = "My app"
	}
	e := &Editor{source: r, apple: apple}
	e.current = Draft{Name: r.AppName, Changes: []Change{}}
	r.Destination = ""
	result, err := Build(r)
	if err != nil {
		return nil, err
	}
	e.current.result = result
	e.original = result
	if r.Path != "" && r.AppName == "My app" {
		if name := text(obj(result.app["app"])["name"]); name != "" {
			e.current.Name = name
			e.source.AppName = name
		}
	}
	return e, nil
}

func (e *Editor) Snapshot() any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return object{"name": e.current.Name, "changes": e.current.Changes, "schema": json.RawMessage(e.current.result.Data), "features": e.current.result.features()}
}

func (e *Editor) Accept(changes []Change) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(changes) <= len(e.current.Changes) || !slices.EqualFunc(e.current.Changes, changes[:len(e.current.Changes)], func(a, b Change) bool {
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		return string(x) == string(y)
	}) {
		return errors.New("the draft changed, try again")
	}
	return e.commit(Draft{Name: e.current.Name, Changes: changes})
}

func (e *Editor) build(d Draft, save bool) (Result, error) {
	req := e.source
	if !save {
		req.Destination = ""
	}
	req.AppName = d.Name
	req.Body, _ = json.Marshal(d.Changes)
	return Build(req)
}

func (e *Editor) commit(next Draft) error {
	result, err := e.build(next, false)
	if err != nil {
		return err
	}
	next.result = result
	e.undo = append(e.undo, e.current)
	if len(e.undo) > 64 {
		e.undo = e.undo[1:]
	}
	e.redo = nil
	e.current = next
	e.revision++
	return nil
}

func (e *Editor) Shell(context.Context) (*h.Shell, error) {
	return &h.Shell{Halyard: h.Version, Title: "Sail App Designer", Home: "/design", Lang: "en"}, nil
}

func (e *Editor) Page(ctx context.Context, path string, caps manifest.Caps) (*h.Page, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.page(ctx, path, caps)
}

type screen struct {
	*h.Page
	apple bool
}

func (p screen) row(label, detail, to string) {
	id := fmt.Sprintf("row-%d", len(p.Blocks))
	p.Blocks = append(p.Blocks, h.Block{ID: id, Label: label, Type: baseline.TypeEntryV1, Props: baseline.EntryV1{Text: detail, Fields: []baseline.Field{}}.Encode()})
	if to != "" {
		p.Actions = append(p.Actions, h.Action{ID: "open-" + id, Label: label, Kind: h.KindOpen, Scope: h.Scope{Level: h.LevelBlock, Target: &h.Target{ID: id}}, To: to})
	}
}

func (p screen) group(first int, label string) {
	if len(p.Blocks) > first {
		p.Markup = append(p.Markup, h.Markup{ID: fmt.Sprintf("section-%d", first), Kind: baseline.TypeSectionV1, Label: label, Start: p.Blocks[first].ID, End: p.Blocks[len(p.Blocks)-1].ID})
	}
}

func (p screen) action(id, label, confirm string) {
	a := h.Action{ID: id, Label: label, Confirm: confirm, Kind: h.KindSubmit, Scope: h.Scope{Level: h.LevelPage}}
	if id == "install" {
		a.Weight = "main"
	}
	p.Actions = append(p.Actions, a)
}

func text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func label(m object, key string) string {
	if l := text(m["label"]); l != "" {
		return l
	}
	return key
}

func (e *Editor) page(ctx context.Context, path string, caps manifest.Caps) (*h.Page, error) {
	d := e.current
	p := screen{apple: e.apple, Page: &h.Page{Halyard: h.Version, Title: d.Name, Path: path, Position: strconv.Itoa(e.revision), Blocks: []h.Block{}}}
	entities := obj(d.result.schema["entities"])
	keys := slices.Sorted(maps.Keys(entities))
	if path == "/design/done" && e.exported {
		p.row("Saved a copy", d.Name, "")
		return p.Page, nil
	}
	if path == "/design" {
		for _, k := range keys {
			m := obj(entities[k])
			p.row(label(m, k), fieldCount(len(obj(m["properties"]))), "/design/entity/"+k)
		}
		p.row("Add entity", "A new kind of record", "/design/new")
		p.group(0, "Entities")
		start := len(p.Blocks)
		if len(keys) > 0 {
			p.row("Add a view", "Lists, boards, calendars and timelines", "/design/view")
			p.row("Screens and navigation", "Combine views and arrange the menu", route("studio", "screens"))
			p.row("Lua scripts", "Write and test with sample data", studio("scripts"))
			p.row("Automations", "Workflows and triggers", studio("automation"))
			p.row("Configuration", "Model, views, navigation and automation", "/design/config")
		}
		p.row("App settings", d.Name, "/design/settings")
		if e.apple {
			if len(keys) == 0 {
				p.row("Start with an example", "Library, Trips or Garden", "/design/examples")
			}
			p.row("Apple Intelligence", "Describe your app or suggest a change", "/design/assistant")
		}
		if len(d.Changes) > 0 || (len(keys) > 0 && d.Name != e.source.AppName) {
			count := len(d.Changes)
			if d.Name != e.source.AppName {
				count++
			}
			p.row("Review changes", counted(count, "change"), "/design/review")
		}
		p.group(start, "App")
		if len(e.undo) > 0 {
			p.action("undo", "Undo", "")
		}
		if len(e.redo) > 0 {
			p.action("redo", "Redo", "")
		}
		return p.Page, nil
	}
	if e.apple && path == "/design/assistant/script" {
		p.Title = "Create a form script"
		p.row(p.Title, "", "")
		return p.Page, nil
	}
	if e.apple && (path == "/design/assistant" || path == "/design/examples") {
		p.Title = map[string]string{"/design/assistant": "Apple Intelligence", "/design/examples": "Examples"}[path]
		p.row(p.Title, "", "")
		return p.Page, nil
	}
	if path == "/design/settings" {
		p.Title = "App settings"
		pages.EditorForm(p.Page, "Done", []input{{Name: "name", Label: "App name", Type: "text", Required: true, Value: d.Name}})
		return p.Page, nil
	}
	if path == "/design/new" {
		p.Title = "New entity"
		fields := []input{nameInput("Book"), {Name: "body", Label: "Notes section", Help: notesHelp, Type: "boolean", Value: true}}
		if field := d.result.spacePicker(); field != nil {
			fields = append(fields, *field)
		}
		pages.EditorForm(p.Page, "Add entity", append(fields, keyInput()))
		return p.Page, nil
	}
	if path == "/design/view" || strings.HasPrefix(path, "/design/view/") {
		return d.viewPage(p)
	}
	if strings.HasPrefix(path, "/design/config/studio/") {
		_, path, err := location(path)
		if err != nil {
			return nil, err
		}
		if path[0] == "scripts" {
			return e.scriptPage(p, path)
		}
		return d.studio(p, path)
	}
	if strings.HasPrefix(path, "/design/config") {
		return d.configPage(p, e.apple)
	}
	if path == "/design/review" || strings.HasPrefix(path, "/design/review/") {
		return e.review(p)
	}
	parts := strings.Split(strings.TrimPrefix(path, "/design/"), "/")
	if !strings.HasPrefix(path, "/design/") || len(parts) < 2 || len(parts) > 3 {
		return nil, server.ErrNotFound
	}
	k := parts[1]
	m := obj(entities[k])
	if m == nil {
		return nil, server.ErrNotFound
	}
	props := obj(m["properties"])
	p.Title = label(m, k)
	switch parts[0] {
	case "entity":
		fields := slices.Sorted(maps.Keys(props))
		if idx := slices.Index(fields, "title"); idx > 0 {
			copy(fields[1:idx+1], fields[:idx])
			fields[0] = "title"
		}
		for _, key := range fields {
			f := obj(props[key])
			desc := d.result.fieldKind(k, key, f)
			if f["required"] == true {
				desc += " · Required"
			}
			p.row(label(f, key), desc, "/design/field/"+k+"/"+key)
		}
		p.row("Add field", "", "/design/field/"+k)
		p.group(0, "Fields")
		start := len(p.Blocks)
		for _, link := range seq(obj(d.result.projected[k])["designer_relations"]) {
			l := obj(link)
			direction := "To"
			if l["incoming"] == true {
				direction = "From"
			}
			count := "one"
			if l["many"] == true {
				count = "many"
			}
			p.row(label(l, text(l["key"])), direction+" "+strings.Trim(text(l["targets"]), "[]")+" · "+count, route("browse", "schema", "relations", text(l["key"])))
		}
		p.row("Add relationship", "", "/design/link/"+k)
		p.group(start, "Relationships")
		if _, on := d.result.form(k); on {
			p.action("body", "Hide notes section", "")
		} else {
			p.action("body", "Show notes section", "")
		}
		start = len(p.Blocks)
		p.row("Detail layout", "Summary, quick edits and named sections", studio("detail", k))
		p.row("Entity settings", "Identity, labels and display", route("form", "schema", "entities", k))
		if form, _ := d.result.form(k); form != "" {
			p.row("Form layout", "Fields, sections and pickers", route("browse", "app", "forms", form))
			p.row("Preview form", "", "/design/preview/"+k)
		}
		p.row("Add a view", "", "/design/view/"+k)
		p.row("Used by", "Views and settings that refer to this entity", route("studio", "references", k))
		p.group(start, "Layout and settings")
		if len(keys) > 1 {
			p.action("remove", "Remove entity", "Remove this entity and its forms and lists from the copy?")
		}
	case "field":
		field := ""
		if len(parts) == 3 {
			field = parts[2]
			if props[field] == nil {
				return nil, server.ErrNotFound
			}
		}
		d.field(p, k, field, obj(props[field]))
		if field != "" {
			p.row("Field settings", "Defaults, format, formulas and display", route("browse", "schema", "entities", k, "properties", field))
		}
	case "link":
		p.Title = "Link " + p.Title
		choices := []baseline.Choice{}
		for _, key := range keys {
			choices = append(choices, baseline.Choice{Label: label(obj(entities[key]), key), Value: key})
		}
		pages.EditorForm(p.Page, "Add relationship", []input{
			{Name: "target", Label: "Related entity", Type: "choice", Choices: choices, Required: true},
			{Name: "many", Label: "Allow multiple records", Type: "boolean", Help: "Let people link more than one record here, such as several authors for a book."},
			{Name: "label", Label: "Picker label", Type: "text", Placeholder: "Use related entity name"},
			{Name: "inverse", Label: "Reverse label", Type: "text", Help: "What people see on the other side of the link, such as Books on an author’s page.", Placeholder: text(m["label_plural"])}, keyInput()})
	case "preview":
		return e.preview(p.Page, k)
	default:
		return nil, server.ErrNotFound
	}
	return p.Page, nil
}

func (d design) form(k string) (string, bool) {
	forms := obj(d.app["forms"])
	for _, id := range slices.Sorted(maps.Keys(forms)) {
		m := obj(forms[id])
		if m["entity_type"] == k && m["mode"] != "edit" {
			return id, m["body"] != false
		}
	}
	return "", false
}

func counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func fieldCount(n int) string {
	if n == 1 {
		return "1 field"
	}
	return fmt.Sprintf("%d fields", n)
}
