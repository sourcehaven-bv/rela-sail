//go:build sqlite

package designer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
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
type Request struct {
	Path, Destination, TemporaryDirectory, AppName string
	Body                                           []byte
}

type Result struct {
	Data      []byte
	scripts   object
	projected object
	design
}

type Change struct {
	Setting  *Setting        `json:"setting,omitempty"`
	Space    string          `json:"space,omitempty"`
	Rules    *Rules          `json:"rules,omitempty"`
	Body     *bool           `json:"body,omitempty"`
	Relation *RelationChange `json:"relation,omitempty"`
	Kind     string          `json:"kind"`
	Entity   string          `json:"entity"`
	Field    string          `json:"field"`
	Label    string          `json:"label"`
	Type     string          `json:"type"`
	Options  string          `json:"options"`
}

type object = map[string]any
type design struct{ schema, app, flows object }

var designKey = regexp.MustCompile("^[a-z][a-z0-9_]{0,39}$")

func obj(x any) object { m, _ := x.(object); return m }
func seq(x any) []any  { a, _ := x.([]any); return a }
func without(a any, key, value string) []any {
	return slices.DeleteFunc(seq(a), func(x any) bool { return obj(x)[key] == value })
}

func (d design) apply(c Change) error {
	if c.Kind == "configure" {
		return d.configure(c.Setting)
	}
	if !designKey.MatchString(c.Entity) {
		return errors.New("use a lowercase entity key, e.g. book")
	}
	entities, forms, lists := obj(d.schema["entities"]), obj(d.app["forms"]), obj(d.app["lists"])
	spaces := seq(d.app["spaces"])
	if entities == nil {
		return errors.New("missing entities")
	}
	space := d.app
	if len(spaces) > 0 {
		space = obj(spaces[0])
		if c.Space != "" {
			space = nil
			for _, item := range spaces {
				if obj(item)["id"] == c.Space {
					space = obj(item)
					break
				}
			}
		}
		if space == nil {
			return errors.New("choose an existing space")
		}
	}
	if c.Kind == "addEntity" {
		if forms == nil {
			forms = object{}
			d.app["forms"] = forms
		}
		if lists == nil {
			lists = object{}
			d.app["lists"] = lists
		}
	}
	e := obj(entities[c.Entity])
	c.Label = strings.TrimSpace(c.Label)
	if c.Kind == "body" {
		if c.Body == nil || e == nil {
			return errors.New("choose an entity and body setting")
		}
		found := false
		for _, raw := range forms {
			if f := obj(raw); f["entity_type"] == c.Entity {
				f["body"] = *c.Body
				found = true
			}
		}
		if !found {
			return errors.New("no configured form for this entity")
		}
		return nil
	}
	if !strings.HasPrefix(c.Kind, "remove") && (c.Label == "" || len(c.Label) > 100) {
		return errors.New("provide a short label")
	}
	if c.Kind == "addEntity" {
		if entities[c.Entity] != nil || forms[c.Entity] != nil || lists[c.Entity] != nil {
			return fmt.Errorf("%s is already in use", c.Entity)
		}
		entities[c.Entity] = object{"label": c.Label, "label_plural": c.Label + "s", "id_type": "short", "id_prefix": strings.ToUpper(c.Entity) + "-", "properties": object{"title": object{"type": "string", "label": "Title", "required": true}}}
		forms[c.Entity] = object{"title": "New " + c.Label, "entity_type": c.Entity, "body": c.Body == nil || *c.Body, "fields": []any{object{"property": "title"}}}
		lists[c.Entity] = object{"title": c.Label + "s", "entity_type": c.Entity, "create_form": c.Entity, "columns": []any{object{"property": "title", "sortable": true}}}
		space["navigation"] = append(seq(space["navigation"]), object{"label": c.Label + "s", "list": c.Entity})
		if len(spaces) > 0 && space["home"] == nil {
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
				for _, row := range append(slices.Clone(spaces), any(d.app)) {
					space := obj(row)
					if space == nil {
						continue
					}
					if obj(space["home"])["list"] == k {
						return errors.New("keep the home entity")
					}
					space["navigation"] = without(space["navigation"], "list", k)
				}
				delete(lists, k)
			}
		}
		for k, v := range forms {
			if obj(v)["entity_type"] == c.Entity {
				delete(forms, k)
			}
		}
		delete(obj(obj(d.roots()["sail"])["types"]), c.Entity)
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
		case "string", "integer", "date", "boolean", "decimal", "datetime", "file", "rrule":
		case "enum", "choices":
			p["type"] = "enum"
			if c.Type == "choices" {
				p["list"] = true
			}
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
			if err := d.special(p, c); err != nil {
				return err
			}
		}
		if err := rules(p, c); err != nil {
			return err
		}
		props[c.Field] = p
	case "removeField", "labelField":
		if p == nil {
			return fmt.Errorf("unknown field %q", c.Field)
		}
		if c.Kind == "labelField" {
			p["label"] = c.Label
			if err := rules(p, c); err != nil {
				return err
			}
			for _, raw := range forms {
				f := obj(raw)
				if f["entity_type"] == c.Entity {
					for _, item := range seq(f["fields"]) {
						if field := obj(item); field["property"] == c.Field {
							if field["label"] != nil {
								field["label"] = c.Label
							}
							if c.Rules != nil {
								delete(field, "required")
							}
						}
					}
				}
			}
			return nil
		}
		if c.Field == "title" || p["required"] == true {
			return errors.New("keep title and required fields")
		}
		style := obj(obj(obj(d.roots()["sail"])["types"])[c.Entity])
		if style["detail"] != nil {
			style["detail"] = without(style["detail"], "property", c.Field)
		}
		delete(props, c.Field)
	default:
		return errors.New("unknown Change kind")
	}
	for key, group := range map[string]object{"fields": forms, "columns": lists} {
		for _, v := range group {
			m := obj(v)
			if m["entity_type"] != c.Entity {
				continue
			}
			if c.Kind == "addField" {
				if c.Type == "rows" || (key == "fields" && c.Type == "external_ref") {
					continue
				}
				field := object{"property": c.Field}
				if key == "fields" && (c.Type == "textarea" || c.Type == "markdown") {
					field["widget"] = c.Type
				}
				m[key] = append(seq(m[key]), field)
			} else {
				m[key] = without(m[key], "property", c.Field)
			}
		}
	}
	return nil
}

// Always work on a disposable snapshot. Even a valid removal must not edit
// the original or run a data migration there.
func Build(c Request) (Result, error) {
	var reply Result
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
	d := design{object{"version": "1.0", "entities": object{}}, object{"app": object{"name": "My app", "language": "en"}, "spaces": []any{object{"id": "main", "label": "Home"}}, "forms": object{}, "lists": object{}}, object{}}
	files := map[string]object{"schema.yaml": d.schema, "app.yaml": d.app, "flows.yaml": d.flows}
	if c.Path != "" {
		if err = copyDocument(c.Path, path); err != nil {
			return reply, err
		}
		if _, err = localbackend.ExportConfig(ctx, path, config); err != nil {
			return reply, err
		}
		for key, m := range files {
			data, err := os.ReadFile(filepath.Join(config, key))
			if key == "flows.yaml" && os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return reply, err
			}
			clear(m)
			if err = yaml.Unmarshal(data, &m); err != nil {
				return reply, err
			}
		}
	}
	reply.scripts, err = readScripts(config)
	if err != nil {
		return reply, err
	}
	var changes []Change
	if len(c.Body) > 0 {
		if err = json.Unmarshal(c.Body, &changes); err != nil {
			return reply, err
		}
	}
	if len(changes) > 64 {
		return reply, errors.New("use at most 64 changes")
	}
	for i, x := range changes {
		if x.Kind == "configure" && x.Setting != nil && len(x.Setting.Path) > 0 && x.Setting.Path[0] == "scripts" {
			s := x.Setting
			if s.Suggested {
				if s.Operation != "add" || !designKey.MatchString(x.Entity) || obj(d.schema["entities"])[x.Entity] == nil || s.Value != scriptStarter(x.Entity) {
					return reply, errors.New("only a built-in form for an existing entity can be suggested")
				}
				// Check the entire source, not a model-selected command or file path.
				copy := *s
				copy.Suggested = false
				s = &copy
			}
			err = writeScript(config, reply.scripts, s)
		} else {
			err = d.apply(x)
		}
		if err != nil {
			return reply, fmt.Errorf("Change %d: %w", i+1, err)
		}
	}
	changed := len(changes) > 0 || c.Path != "" && c.AppName != "" && obj(d.app["app"])["name"] != c.AppName
	if changed {
		if name := strings.TrimSpace(c.AppName); name != "" && obj(d.app["app"]) != nil {
			obj(d.app["app"])["name"] = name
		}
		for key, m := range files {
			if key == "flows.yaml" && len(m) == 0 {
				if err := os.Remove(filepath.Join(config, key)); err != nil && !os.IsNotExist(err) {
					return reply, err
				}
				continue
			}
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
	reply.design = d
	if !changed && c.Path != "" && c.Destination != "" {
		if err := copyDocument(path, c.Destination); err != nil {
			return reply, err
		}
	}
	projected := design{schema: object{"relations": d.schema["relations"]}}
	entities := object{}
	for k, v := range obj(d.schema["entities"]) {
		entity := maps.Clone(obj(v))
		// Expose choices from shared types to controls without inlining them
		// in the saved document or changing the original field definitions.
		if props := maps.Clone(obj(entity["properties"])); props != nil {
			for name, raw := range props {
				field := obj(raw)
				def := obj(obj(d.schema["types"])[text(field["type"])])
				if field == nil || field["values"] != nil || def["values"] == nil {
					continue
				}
				field = maps.Clone(field)
				field["values"] = def["values"]
				if field["labels"] == nil && def["labels"] != nil {
					field["labels"] = def["labels"]
				}
				props[name] = field
			}
			entity["properties"] = props
		}
		entities[k] = entity
	}
	projected.schema["entities"] = entities
	projected.describeRelations()
	reply.projected = entities
	reply.Data, err = json.Marshal(entities)
	return reply, err
}

func copyDocument(src, dst string) error {
	for _, ext := range []string{"-wal", "-journal"} {
		if info, err := os.Stat(src + ext); err == nil && info.Size() > 0 {
			return errors.New("close the source document before installing it")
		}
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return errors.Join(err, out.Close())
}
