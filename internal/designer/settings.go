//go:build sqlite

package designer

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	"gopkg.in/yaml.v3"
)

// Path segments address configuration keys, never files. Numeric indices are
// resolved against the exact draft revision that produced the form.
type Setting struct {
	Suggested bool     `json:"suggested,omitempty"`
	Navigate  bool     `json:"navigate,omitempty"`
	Space     string   `json:"space,omitempty"`
	Path      []string `json:"path"`
	Operation string   `json:"operation"`
	Value     string   `json:"value"`
}

func fragment(v any) string {
	data, _ := yaml.Marshal(v)
	return strings.TrimSuffix(string(data), "\n")
}

func at(v any, path []string) (any, bool) {
	for _, key := range path {
		switch m := v.(type) {
		case object:
			var ok bool
			v, ok = m[key]
			if !ok {
				return nil, false
			}
		case []any:
			n, err := strconv.Atoi(key)
			if err != nil || n < 0 || n >= len(m) {
				return nil, false
			}
			v = m[n]
		default:
			return nil, false
		}
	}
	return v, true
}

func (d design) configure(c *Setting) error {
	if c == nil || len(c.Path) < 2 || len(c.Path) > 40 {
		return errors.New("choose a configuration section")
	}
	path := c.Path
	for _, s := range path {
		if strings.TrimSpace(s) == "" || len(s) > 256 {
			return errors.New("invalid key")
		}
	}
	if c.Operation == "compose" {
		if len(path) != 3 || path[0] != "flows" || path[1] != "flows" && path[1] != "triggers" {
			return errors.New("choose a workflow or trigger")
		}
		var values object
		if json.Unmarshal([]byte(c.Value), &values) != nil || values == nil {
			return errors.New("invalid automation options")
		}
		values["key"] = path[2]
		kind := map[string]string{"flows": "flow", "triggers": "trigger"}[path[1]]
		draft := Draft{result: Result{design: d}}
		_, edits, err := draft.automationEdit([]string{"automation", kind, text(values["entity"])}, values)
		if err != nil {
			return err
		}
		edits[0].Suggested = c.Suggested
		return d.configure(edits[0])
	}
	if c.Operation == "view" {
		if len(path) != 3 || path[0] != "app" {
			return errors.New("choose a view")
		}
		var values object
		if err := json.Unmarshal([]byte(c.Value), &values); err != nil || values == nil {
			return errors.New("invalid view options")
		}
		values["menu"] = c.Navigate
		values["space"] = c.Space
		values["key"] = path[2]
		built, err := d.makeView(text(values["entity"]), path[1], values)
		if err != nil {
			return err
		}
		return d.configure(built)
	}
	if path[0] == "sail" {
		ui := obj(d.app["ui"])
		if ui == nil {
			ui = object{}
			d.app["ui"] = ui
		}
		if obj(ui["sail"]) == nil {
			ui["sail"] = object{"version": 1}
		}
	}
	root := obj(d.roots()[path[0]])
	if root == nil {
		return errors.New("unknown configuration")
	}
	f := lookup(path)
	if f != nil && root[path[1]] == nil && (len(path) > 2 || c.Operation == "append") {
		if f.shape == "list" {
			root[path[1]] = []any{}
		} else {
			root[path[1]] = object{}
		}
	}
	var value any
	switch c.Operation {
	case "set", "add", "append":
		var err error
		value, err = pages.ConfigFragment(c.Value)
		if err != nil {
			return err
		}
	case "remove", "up", "down":
	default:
		return errors.New("unknown operation")
	}
	if c.Suggested {
		if f == nil || slices.ContainsFunc(path, activeOption) || activeValue(value) {
			return errors.New("edit commands, credentials and executable options manually")
		}
		if c.Operation == "set" && len(path) == 2 && f.shape != "scalar" {
			return errors.New("choose one option instead of replacing a section")
		}
	}
	if path[0] == "schema" && path[1] == "entities" && len(path) == 5 && path[3] == "properties" && path[4] == "title" && c.Operation == "remove" {
		return errors.New("keep the title field")
	}
	if isDetailPath(path) && c.Operation == "set" {
		types := obj(root["types"])
		if types != nil && types[path[2]] == nil {
			types[path[2]] = object{}
		}
	}
	updated, err := mutate(root, path[1:], c.Operation, value)
	if err != nil {
		return err
	}
	if len(path) >= 3 && path[0] == "sail" && path[1] == "types" {
		if _, err := d.detailFields(path[2]); err != nil {
			return err
		}
	}
	if c.Navigate {
		return d.addNavigation(c, value)
	}
	if obj(updated) == nil {
		return errors.New("keep configuration mappings")
	}
	return nil
}

func mutate(node any, path []string, op string, v any) (any, error) {
	if len(path) == 0 {
		if list, ok := node.([]any); ok && op == "append" {
			return append(list, v), nil
		}
		return nil, errors.New("choose a list to append to")
	}
	key := path[0]
	if m, ok := node.(object); ok {
		old, exists := m[key]
		switch {
		case len(path) > 1 || op == "append":
			if !exists {
				return nil, fmt.Errorf("unknown section %q", key)
			}
			update, err := mutate(old, path[1:], op, v)
			if err != nil {
				return nil, err
			}
			m[key] = update
		case op == "remove" && exists:
			delete(m, key)
		case op == "add" && exists:
			return nil, fmt.Errorf("%s already exists", key)
		case op == "set" || op == "add":
			if exists && reflect.DeepEqual(old, v) {
				return nil, errors.New("no changes to apply")
			}
			m[key] = v
		default:
			return nil, errors.New("choose an existing option")
		}
		return m, nil
	}
	if list, ok := node.([]any); ok {
		n, err := strconv.Atoi(key)
		if err != nil || n < 0 || n >= len(list) {
			return nil, errors.New("choose an existing item")
		}
		switch {
		case len(path) > 1 || op == "append":
			list[n], err = mutate(list[n], path[1:], op, v)
		case op == "set":
			list[n] = v
		case op == "remove":
			list = slices.Delete(list, n, n+1)
		case op == "up" && n > 0:
			list[n], list[n-1] = list[n-1], list[n]
		case op == "down" && n+1 < len(list):
			list[n], list[n+1] = list[n+1], list[n]
		default:
			return nil, errors.New("cannot move that item")
		}
		return list, err
	}
	return nil, fmt.Errorf("cannot edit %s inside a scalar", key)
}

func (d design) resolve(path []string) (any, bool) {
	value, exists := at(d.roots(), path)
	if !exists && len(path) == 2 {
		if f := lookup(path); f != nil {
			if f.shape == "scalar" {
				return "", false
			}
			if f.shape == "list" {
				return []any{}, false
			}
			return object{}, false
		}
	}
	return value, exists
}

// Generated configuration may propose declarative settings. Do not feed executable
// hooks, local paths or credential-bearing values to a document being validated.
func activeOption(key string) bool {
	switch strings.ToLower(key) {
	case "script", "lua", "lua_file", "command", "commands", "checkers", "transforms", "webhooks", "webhook", "scan_cmd", "includes", "git", "password", "api_key", "secret", "client_secret", "access_token", "authorization", "token", "env", "allow_acl_bypass", "elevated_updates", "export_render", "capabilities", "request":
		return true
	}
	return false
}
func activeValue(v any) bool {
	switch x := v.(type) {
	case object:
		for key, val := range x {
			if activeOption(key) || activeValue(val) {
				return true
			}
		}
	case []any:
		for _, val := range x {
			if activeValue(val) {
				return true
			}
		}
	}
	return false
}
