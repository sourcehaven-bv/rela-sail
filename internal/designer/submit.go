//go:build sqlite

package designer

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	h "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
)

func refused(msg string) *h.Outcome {
	return &h.Outcome{Outcome: h.Refused, Refused: []h.Problem{{Code: h.CodeInvalid, Detail: msg}}}
}

func (e *Editor) Submit(ctx context.Context, s *h.Submit, caps manifest.Caps) (*h.Outcome, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.exported {
		return refused("This copy is already saved."), nil
	}
	if s.Position != strconv.Itoa(e.revision) {
		return refused("This page is out of date. Reopen it to try again."), nil
	}
	if strings.HasPrefix(s.Path, "/design/preview/") {
		return refused("This is a preview."), nil
	}
	p, err := e.page(ctx, s.Path, caps)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(p.Actions, func(a h.Action) bool { return a.ID == s.Action && a.Kind == h.KindSubmit }) {
		return refused("Action unavailable."), nil
	}
	to, err := e.apply(s)
	if err != nil {
		return refused(err.Error()), nil
	}
	return &h.Outcome{Outcome: h.Stored, To: to}, nil
}

var keyWords = regexp.MustCompile("[^a-z0-9]+")

func (e *Editor) apply(s *h.Submit) (string, error) {
	const home = "/design"
	draft := e.current
	draft.Changes = slices.Clone(draft.Changes)
	if strings.HasPrefix(s.Path, "/design/config/studio/") {
		_, path, err := location(s.Path)
		if err != nil {
			return "", err
		}
		if path[0] == "scripts" {
			return e.scriptSubmit(draft, path, s)
		}
		to, edits, err := draft.studioEdit(path, s)
		if err != nil {
			return "", err
		}
		for _, edit := range edits {
			draft.Changes = append(draft.Changes, Change{Kind: "configure", Setting: edit})
		}
		if len(edits) == 0 {
			return to, nil
		}
		return to, e.commit(draft)
	}
	if strings.HasPrefix(s.Path, "/design/config/") {
		setting, to, err := draft.editSetting(s)
		if err != nil {
			return "", err
		}
		draft.Changes = append(draft.Changes, Change{Kind: "configure", Setting: setting})
		return to, e.commit(draft)
	}
	if strings.HasPrefix(s.Path, "/design/view/") {
		return e.addView(draft, s)
	}
	if strings.HasPrefix(s.Path, "/design/review/") {
		return e.changeReview(draft, s)
	}
	switch s.Action {
	case "undo", "redo":
		src, dst := &e.undo, &e.redo
		if s.Action == "redo" {
			src, dst = dst, src
		}
		last := len(*src) - 1
		*dst = append(*dst, e.current)
		e.current = (*src)[last]
		*src = (*src)[:last]
		e.revision++
		return home, nil
	case "install":
		if _, err := e.build(draft, true); err != nil {
			return "", err
		}
		e.exported = true
		e.revision++
		return "/design/done", nil
	}
	get := func(key string) string { return strings.TrimSpace(text(s.Values[key])) }
	if s.Path == "/design/settings" {
		draft.Name = get("name")
		if draft.Name == "" || len(draft.Name) > 100 {
			return "", errors.New("enter a short app name")
		}
		return home, e.commit(draft)
	}
	parts := strings.Split(s.Path, "/")
	c := Change{Label: get("label")}
	if len(parts) > 3 {
		c.Entity = parts[3]
	}
	if len(parts) > 4 {
		c.Field = parts[4]
	}
	key := get("key")
	if key == "" {
		key = strings.Trim(keyWords.ReplaceAllString(strings.ToLower(c.Label), "_"), "_")
	}
	to := "/design/entity/" + c.Entity
	entities := obj(draft.result.schema["entities"])
	m := obj(entities[c.Entity])
	idx := draft.index(c.Entity, c.Field)
	switch parts[2] {
	case "new":
		body := get("body") == "true"
		c.Kind = "addEntity"
		c.Space = get("space")
		c.Entity = key
		c.Body = &body
		to = "/design/entity/" + key
	case "entity":
		if s.Action == "remove" {
			c.Kind = "removeEntity"
			to = home
		} else {
			_, on := draft.result.form(c.Entity)
			on = !on
			c.Kind = "body"
			c.Body = &on
		}
	case "link":
		c.Kind = "addRelation"
		target := get("target")
		other := obj(entities[target])
		many := get("many") == "true"
		inverse := get("inverse")
		if inverse == "" {
			inverse = text(m["label_plural"])
			if inverse == "" {
				inverse = label(m, c.Entity)
			}
		}
		if c.Label == "" {
			c.Label = label(other, target)
			if many && other["label_plural"] != nil {
				c.Label = text(other["label_plural"])
			}
		}
		if get("key") == "" {
			key = c.Entity + "_to_" + target
		}
		c.Relation = &RelationChange{Key: key, Target: target, Inverse: inverse, Many: many}
	case "field":
		if s.Action == "remove" {
			c.Kind = "removeField"
			break
		}
		f := obj(obj(m["properties"])[c.Field])
		if c.Field == "" || idx >= 0 {
			c.Kind = "addField"
			if c.Field == "" {
				c.Field = key
			}
			c.Type = get("type")
			for _, o := range optionFields {
				if slices.Contains(o.kinds, c.Type) {
					c.Options = get(o.id)
				}
			}
		} else {
			c.Kind = "labelField"
			c.Type = text(f["type"])
		}
		r := &Rules{Required: c.Field == "title" || get("required") == "true", Unique: get("unique") == "true"}
		if c.Type == "rows" || c.Type == "external_ref" {
			r.Required = false
		}
		if slices.Contains([]string{"file", "image", "rows", "choices", "tags", "external_ref"}, c.Type) {
			r.Unique = false
		}
		if numeric(c.Type) {
			for name, dest := range map[string]**int{"min": &r.Min, "max": &r.Max, "scale": &r.Scale} {
				if get(name) == "" || name == "scale" && c.Type == "integer" {
					continue
				}
				n, err := strconv.Atoi(get(name))
				if err != nil {
					return "", fmt.Errorf("enter a whole number for %s", name)
				}
				*dest = &n
			}
		}
		c.Rules = r
	}
	if idx >= 0 {
		if c.Kind == "removeField" {
			draft.Changes = slices.Delete(draft.Changes, idx, idx+1)
		} else {
			draft.Changes[idx] = c
		}
		draft.Changes = slices.DeleteFunc(draft.Changes, func(x Change) bool { return x.Kind == "labelField" && x.Entity == c.Entity && x.Field == c.Field })
	} else {
		draft.Changes = append(draft.Changes, c)
	}
	return to, e.commit(draft)
}
