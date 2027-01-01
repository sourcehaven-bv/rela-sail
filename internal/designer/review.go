//go:build sqlite

package designer

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	h "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/server"
)

func (c Change) target() []string {
	if c.Setting != nil {
		return c.Setting.Path
	}
	if c.Relation != nil {
		return []string{"schema", "relations", c.Relation.Key}
	}
	path := []string{"schema", "entities", c.Entity}
	if c.Field != "" {
		return append(path, "properties", c.Field)
	}
	return path
}
func (c Change) section() string {
	if c.Entity != "" {
		return title(c.Entity)
	}
	if path := c.target(); len(path) > 0 && path[0] == "scripts" {
		return "Lua scripts"
	}
	if f := lookup(c.target()); f != nil {
		return f.group + " · " + f.title
	}
	return "Configuration"
}
func (c Change) removal() bool {
	return strings.HasPrefix(c.Kind, "remove") || c.Setting != nil && c.Setting.Operation == "remove"
}

func (c Change) reviewLabel() string {
	switch c.Kind {
	case "addRelation":
		return c.summary() + " · Added"
	case "addField", "addEntity":
		return c.Label + " · Added"
	case "labelField":
		return c.Label + " · Edited"
	case "removeEntity":
		return title(c.Entity) + " · Removed"
	case "removeField":
		return title(c.Field) + " · Removed"
	}
	return c.summary()
}

func (e *Editor) review(p screen) (*h.Page, error) {
	d := e.current
	p.Title = "Review changes"
	if p.Path == "/design/review" {
		// An Apple document copy can change only its local icon and accent.
		if len(d.Changes) == 0 && d.Name == e.source.AppName && !(e.apple && e.source.Path != "") {
			return nil, server.ErrNotFound
		}
		destination := d.Name
		if e.source.Path != "" || len(e.source.Body) != 0 {
			destination += " · The original stays unchanged."
		}
		p.row("Save as a new app", destination, "")
		if d.Name != e.source.AppName {
			p.row("App name", e.source.AppName+" → "+d.Name, "/design/settings")
		}
		groups := map[string][]int{}
		for i, c := range d.Changes {
			groups[c.section()] = append(groups[c.section()], i)
		}
		for _, key := range sortedGroups(groups) {
			first := len(p.Blocks)
			for _, i := range groups[key] {
				c := d.Changes[i]
				description := c.detail()
				if c.removal() {
					description = "Removal · Check stored values before saving"
				}
				p.row(c.reviewLabel(), description, "/design/review/"+strconv.Itoa(i))
			}
			p.group(first, key)
		}
		p.action("install", "Save copy", "Save "+d.Name+" as a new app?")
		return p.Page, nil
	}
	idx, err := strconv.Atoi(strings.TrimPrefix(p.Path, "/design/review/"))
	if err != nil || idx < 0 || idx >= len(d.Changes) {
		return nil, server.ErrNotFound
	}
	c := d.Changes[idx]
	p.Title = c.summary()
	path := c.target()
	p.row("All changes", d.Name, "/design/review")
	if c.removal() {
		p.row("Check before saving", "Removal may make existing values inaccessible in the copy.", "")
	}
	if path[0] == "scripts" {
		p.row("Original source", text(e.original.scripts[path[1]]), "")
		p.row("Draft source", text(d.result.scripts[path[1]]), "")
	} else if c.Kind == "body" {
		_, before := e.original.form(c.Entity)
		_, after := d.result.form(c.Entity)
		p.row("Notes section", enabled(before)+" → "+enabled(after), "")
	} else {
		old, was := e.original.resolve(path)
		current, is := d.result.resolve(path)
		if !was {
			old = nil
		}
		if !is {
			current = nil
		}
		diff(p, old, current)
	}
	start := len(p.Blocks)
	entities := obj(d.result.schema["entities"])
	if m := obj(entities[c.Entity]); m != nil {
		if c.Field != "" && obj(m["properties"])[c.Field] != nil {
			p.row("Edit field", c.Field, "/design/field/"+c.Entity+"/"+c.Field)
		}
		p.row("Edit entity", label(m, c.Entity), "/design/entity/"+c.Entity)
		if form, _ := d.result.form(c.Entity); form != "" {
			p.row("Preview form", "", "/design/preview/"+c.Entity)
		}
	}
	if path[0] == "scripts" {
		p.row("Lua scripts", "Inspect and test", studio("scripts"))
	} else if isDetailPath(path) && entities[path[2]] != nil {
		p.row("Edit detail layout", title(path[2]), studio("detail", path[2]))
	} else if c.Setting != nil || c.Relation != nil {
		for len(path) > 1 {
			if node, ok := d.result.resolve(path); ok || node != nil {
				break
			}
			path = path[:len(path)-1]
		}
		if fieldsFor(path, false) != "" {
			p.row("Edit settings", strings.Join(path, " › "), route("form", path...))
		}
		p.row("Browse configuration", strings.Join(path, " › "), route("browse", path...))
	}
	p.group(start, "Continue editing")
	p.action("discard", "Discard this change", "Rebuild the draft without this change? Dependent changes must still be valid.")
	return p.Page, nil
}
func sortedGroups(m map[string][]int) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
func enabled(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

func diff(p screen, before, after any) {
	start := len(p.Blocks)
	show := func(v any) string {
		if v == nil {
			return "—"
		}
		return compact(fragment(v))
	}
	if obj(before) != nil || obj(after) != nil {
		keys := object{}
		for k := range obj(before) {
			keys[k] = true
		}
		for k := range obj(after) {
			keys[k] = true
		}
		for _, k := range sortedKeys(keys) {
			a, b := obj(before)[k], obj(after)[k]
			if fragment(a) != fragment(b) {
				p.row(title(k), show(a)+" → "+show(b), "")
			}
		}
	} else {
		p.row("Original", show(before), "")
		p.row("Draft", show(after), "")
	}
	if len(p.Blocks) == start {
		p.row("No net difference", "A later change may override this step.", "")
	}
	p.group(start, "Original → current draft")
}

func (e *Editor) changeReview(d Draft, s *h.Submit) (string, error) {
	idx, err := strconv.Atoi(strings.TrimPrefix(s.Path, "/design/review/"))
	if err != nil || idx < 0 || idx >= len(d.Changes) {
		return "", errors.New("choose a change")
	}
	// Later numeric paths address the list after this change. Removing a
	// reorder or deletion must not silently retarget an edit to another item.
	if s := d.Changes[idx].Setting; s != nil {
		parent := s.Path[:len(s.Path)-1]
		if value, _ := d.result.resolve(parent); seq(value) != nil && (s.Operation == "remove" || s.Operation == "up" || s.Operation == "down") {
			for _, next := range d.Changes[idx+1:] {
				if slices.Equal(parent, next.target()[:min(len(parent), len(next.target()))]) {
					return "", errors.New("discard later edits to this list first")
				}
			}
		}
	}
	d.Changes = slices.Delete(d.Changes, idx, idx+1)
	if err := e.commit(d); err != nil {
		return "", fmt.Errorf("keep this change or edit its dependants first: %w", err)
	}
	if len(d.Changes) == 0 && d.Name == e.source.AppName {
		return "/design", nil
	}
	return "/design/review", nil
}
