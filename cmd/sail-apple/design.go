//go:build sailapple && sqlite

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
	"gopkg.in/yaml.v3"
)

// The designer edits data, never arbitrary configuration or filesystem paths.
type change struct {
	Relation *relationChange `json:"relation,omitempty"`
	Kind     string          `json:"kind"`
	Entity   string          `json:"entity"`
	Field    string          `json:"field"`
	Label    string          `json:"label"`
	Type     string          `json:"type"`
	Options  string          `json:"options"`
}
type object = map[string]any
type design struct{ schema, app object }

var designKey = regexp.MustCompile("^[a-z][a-z0-9_]{0,39}$")

func obj(x any) object { m, _ := x.(object); return m }
func seq(x any) []any  { a, _ := x.([]any); return a }
func without(a any, key, value string) []any {
	return slices.DeleteFunc(seq(a), func(x any) bool { return obj(x)[key] == value })
}
func (d design) apply(c change) error {
	if !designKey.MatchString(c.Entity) {
		return errors.New("use a lowercase entity key, e.g. book")
	}
	entities, forms, lists := obj(d.schema["entities"]), obj(d.app["forms"]), obj(d.app["lists"])
	spaces := seq(d.app["spaces"])
	if entities == nil || forms == nil || lists == nil || len(spaces) != 1 || obj(spaces[0]) == nil {
		return errors.New("designer needs one space, lists and forms")
	}
	space := obj(spaces[0])
	e := obj(entities[c.Entity])
	c.Label = strings.TrimSpace(c.Label)
	if !strings.HasPrefix(c.Kind, "remove") && (c.Label == "" || len(c.Label) > 100) {
		return errors.New("provide a short label")
	}
	if c.Kind == "addEntity" {
		if entities[c.Entity] != nil || forms[c.Entity] != nil || lists[c.Entity] != nil {
			return fmt.Errorf("%s is already in use", c.Entity)
		}
		entities[c.Entity] = object{"label": c.Label, "label_plural": c.Label + "s", "id_type": "short", "id_prefix": strings.ToUpper(c.Entity) + "-", "properties": object{"title": object{"type": "string", "label": "Title", "required": true}}}
		forms[c.Entity] = object{"title": "New " + c.Label, "entity_type": c.Entity, "body": true, "fields": []any{object{"property": "title"}}}
		lists[c.Entity] = object{"title": c.Label + "s", "entity_type": c.Entity, "create_form": c.Entity, "columns": []any{object{"property": "title", "sortable": true}}}
		space["navigation"] = append(seq(space["navigation"]), object{"label": c.Label + "s", "list": c.Entity})
		if space["home"] == nil {
			space["home"] = object{"list": c.Entity}
		}
		return nil
	}
	if e == nil {
		return fmt.Errorf("unknown entity %q, add it first", c.Entity)
	}
	if c.Kind == "addRelation" {
		return d.addRelation(c)
	}
	if c.Kind == "removeEntity" {
		if d.linked(c.Entity) {
			return errors.New("keep entities used by relationships")
		}
		if len(entities) == 1 {
			return errors.New("keep at least one entity")
		}
		for k, v := range lists {
			if obj(v)["entity_type"] == c.Entity {
				if obj(space["home"])["list"] == k {
					return errors.New("keep the home entity")
				}
				space["navigation"] = without(space["navigation"], "list", k)
				delete(lists, k)
			}
		}
		for k, v := range forms {
			if obj(v)["entity_type"] == c.Entity {
				delete(forms, k)
			}
		}
		delete(entities, c.Entity)
		return nil
	}
	props := obj(e["properties"])
	if props == nil || !designKey.MatchString(c.Field) {
		return errors.New("use a lowercase field key, e.g. due_date")
	}
	p := obj(props[c.Field])
	switch c.Kind {
	case "addField":
		if props[c.Field] != nil {
			return fmt.Errorf("field %s already exists", c.Field)
		}
		p = object{"label": c.Label, "type": c.Type}
		switch c.Type {
		case "string", "integer", "date", "boolean":
		case "enum":
			var values []string
			for _, s := range strings.Split(c.Options, ",") {
				s = strings.TrimSpace(s)
				if !designKey.MatchString(s) || slices.Contains(values, s) {
					return errors.New("use distinct lowercase enum choices separated by commas")
				}
				values = append(values, s)
			}
			if len(values) < 2 {
				return errors.New("add at least two enum choices")
			}
			p["values"] = values
		default:
			return errors.New("use string, boolean, integer, date or enum")
		}
		props[c.Field] = p
	case "removeField", "labelField":
		if p == nil {
			return fmt.Errorf("unknown field %q", c.Field)
		}
		if c.Kind == "labelField" {
			p["label"] = c.Label
			return nil
		}
		if c.Field == "title" || p["required"] == true {
			return errors.New("keep title and required fields")
		}
		delete(props, c.Field)
	default:
		return errors.New("unknown change kind")
	}
	for key, group := range map[string]object{"fields": forms, "columns": lists} {
		for _, v := range group {
			m := obj(v)
			if m["entity_type"] != c.Entity {
				continue
			}
			if c.Kind == "addField" {
				m[key] = append(seq(m[key]), object{"property": c.Field})
			} else {
				m[key] = without(m[key], "property", c.Field)
			}
		}
	}
	return nil
}

// Always work on a disposable snapshot. Even a valid removal must not edit
// the original or run a data migration there.
func designDocument(c documentCommand) (documentReply, error) {
	var reply documentReply
	ctx := context.Background()
	// Foundation resolves the sandbox container even when Go inherits the host TMPDIR.
	dir, err := os.MkdirTemp(c.TemporaryDirectory, "sail-design-")
	if err != nil {
		return reply, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "Draft.rela")
	config := filepath.Join(dir, "config")
	if err = os.Mkdir(config, 0700); err != nil {
		return reply, err
	}
	d := design{object{"version": "1.0", "entities": object{}}, object{"app": object{"name": "My app", "language": "en"}, "spaces": []any{object{"id": "main", "label": "Home"}}, "forms": object{}, "lists": object{}}}
	files := map[string]object{"schema.yaml": d.schema, "app.yaml": d.app}
	if c.Path != "" {
		if err = copyDocument(c.Path, path); err != nil {
			return reply, err
		}
		if _, err = localbackend.ExportConfig(ctx, path, config); err != nil {
			return reply, err
		}
		for key, m := range files {
			data, err := os.ReadFile(filepath.Join(config, key))
			if err != nil {
				return reply, err
			}
			clear(m)
			if err = yaml.Unmarshal(data, &m); err != nil {
				return reply, err
			}
		}
	}
	var changes []change
	if len(c.Body) > 0 {
		if err = json.Unmarshal(c.Body, &changes); err != nil {
			return reply, err
		}
	}
	if len(changes) > 64 {
		return reply, errors.New("use at most 64 changes")
	}
	for i, x := range changes {
		if err = d.apply(x); err != nil {
			return reply, fmt.Errorf("change %d: %w", i+1, err)
		}
	}
	if len(changes) > 0 {
		if name := strings.TrimSpace(c.AppName); name != "" && obj(d.app["app"]) != nil {
			obj(d.app["app"])["name"] = name
		}
		for key, m := range files {
			data, err := yaml.Marshal(m)
			if err != nil {
				return reply, err
			}
			if err = os.WriteFile(filepath.Join(config, key), data, 0600); err != nil {
				return reply, err
			}
		}
		if c.Path == "" {
			err = localbackend.NewDocument(ctx, config, path)
		} else {
			_, err = localbackend.ImportConfig(ctx, path, config)
		}
		if err != nil {
			return reply, err
		}
		if err = relaapp.PrepareProcess(); err != nil {
			return reply, err
		}
		project, err := relaapp.OpenLocal(ctx, localbackend.Opener{}, path)
		if err != nil {
			return reply, err
		}
		if project.NeedsSetup() {
			_ = project.Close()
			return reply, errors.New("missing app configuration")
		}
		if err = project.Close(); err != nil {
			return reply, err
		}
		if c.Destination != "" {
			if err = copyDocument(path, c.Destination); err != nil {
				return reply, err
			}
		}
	}
	d.describeRelations()
	reply.Data, err = json.Marshal(d.schema["entities"])
	return reply, err
}
