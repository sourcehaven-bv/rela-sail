package pages

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"
)

type configSnapshot struct {
	Version       string
	Schema, Flows json.RawMessage
	DataEntry     json.RawMessage `json:"data_entry"`
	Editable      map[string][]string
}

type configEditResult struct {
	Problems  []struct{ File, Path, Message string }
	Migration *struct {
		Title string
		Steps []struct {
			Kind, Property, From, To string
			Entity                   string `json:"entity_type"`
			Count                    int
		}
	}
	Saved, Incomplete bool
}

// Keep just the proposed replacements. Re-read the current tree under
// the caller's permissions on review and save, and pin both to its version.
type configChange struct {
	Migration         *schemaChange
	Edit              *configEdit
	Version, Location string
	Values            map[string]any
	Summary           string
}

var configReviews tokenStore[configChange]

// Ordered pairs in $m and the original $i of each list item must survive
// the round trip, including for parts of the file the user never opens.
type configChild struct {
	key     string
	pathKey string
	pair    []any
	index   int
}

func (c configChild) value() any { return c.pair[c.index] }

func configChildren(node any) []configChild {
	var children []configChild
	switch n := node.(type) {
	case []any:
		for i := range n {
			children = append(children, configChild{strconv.Itoa(i + 1), "[]", n, i})
		}
	case map[string]any:
		pairs, _ := n["$m"].([]any)
		for _, raw := range pairs {
			pair, ok := raw.([]any)
			if !ok || len(pair) != 2 {
				continue
			}
			key, ok := pair[0].(string)
			if ok {
				children = append(children, configChild{key, key, pair, 1})
			}
		}
	}
	return children
}

// This only chooses which controls to present. rela checks every edit.
func configMatches(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		return true
	}
	if pattern[0] == "[]" {
		return len(path) > 0 && path[0] == "[]" && configMatches(pattern[1:], path[1:]) || configMatches(pattern[1:], path)
	}
	return len(path) > 0 && path[0] != "[]" && (pattern[0] == "*" || pattern[0] == path[0]) && configMatches(pattern[1:], path[1:])
}
func configEditable(patterns, path []string) bool {
	// The API flattens nested navigation groups into one nav pattern.
	for _, prefix := range [][]string{{"navigation", "[]"}, {"spaces", "[]", "navigation", "[]"}, {"spaces", "[]", "home"}} {
		if len(path) >= len(prefix) && slices.Equal(path[:len(prefix)], prefix) {
			rest := path[len(prefix):]
			for len(rest) >= 2 && rest[0] == "items" && rest[1] == "[]" {
				rest = rest[2:]
			}
			path = append([]string{"nav"}, rest...)
			break
		}
	}
	for _, pattern := range patterns {
		if configMatches(strings.Split(pattern, "."), path) {
			return true
		}
	}
	return false
}

type configFile struct {
	name, file, label string
	tree              json.RawMessage
}

func buildConfigure(ctx context.Context, in Input) (Built, error) {
	if in.Target.Read.AsOf != "" {
		return Built{}, server.ErrNotFound
	}
	var snap configSnapshot
	if err := admGet(ctx, in, "_configure", nil, &snap); err != nil {
		return Built{}, ReadError(err)
	}
	files := []configFile{
		{"schema", "schema.yaml", T(in, "Data model"), snap.Schema},
		{"data_entry", "app.yaml", T(in, "Screens"), snap.DataEntry},
		{"flows", "flows.yaml", T(in, "Automations"), snap.Flows},
	}
	path := func(q url.Values) string { return viewPath(in.Target, q, "configure") }
	root := path(nil)
	q := in.Target.Query
	if q.Get("migration") == "pending" {
		p := admNoticePage(T(in, "Configure"), T(in, "Configuration saved. Retry the unfinished data migration."))
		p.Actions = append(p.Actions, halyard.Action{ID: "retry", Label: T(in, "Retry"), Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelPage}})
		return Built{Page: p, Submit: func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
			if err := admPost(ctx, in, "_configure/migrate", nil, nil); err != nil {
				return WriteOutcome(langOf(ctx), s.Subject, err)
			}
			return &halyard.Outcome{Outcome: halyard.Stored, To: root}, nil
		}}, nil
	}
	file := q.Get("file")
	if file == "" {
		return configureIndex(in, files)
	}
	for _, f := range files {
		if f.name != file {
			continue
		}
		return configureFile(ctx, in, snap, f)
	}
	return Built{}, server.ErrNotFound
}

func configureFile(ctx context.Context, in Input, snap configSnapshot, f configFile) (Built, error) {
	q := in.Target.Query
	path := func(q url.Values) string { return viewPath(in.Target, q, "configure") }
	root := path(nil)
	file := f.name
	var tree any
	dec := json.NewDecoder(bytes.NewReader(f.tree))
	dec.UseNumber()
	if err := dec.Decode(&tree); err != nil {
		return Built{}, err
	}
	ref := configChild{pair: []any{tree}}
	node := tree
	loc := url.Values{"file": {file}}
	parent := root
	title := f.label
	var keys []string
	for _, part := range q["item"] {
		children := configChildren(node)
		i, err := strconv.Atoi(part)
		if err != nil || i < 0 || i >= len(children) {
			return Built{}, server.ErrNotFound
		}
		parent = path(loc)
		loc.Add("item", part)
		c := children[i]
		keys = append(keys, c.pathKey)
		title += " / " + c.key
		ref = c
		node = c.value()
	}
	p := &halyard.Page{Title: title, Actions: []halyard.Action{admNav("up", T(in, "Back"), parent)}}
	var inputs []formInput
	fields := map[string]configChild{}
	versions := map[string]string{}
	preview := halyard.Action{ID: "preview", Label: T(in, "Preview changes"), Kind: halyard.KindSubmit, Weight: "main", Scope: halyard.Scope{Level: halyard.LevelPage}}
	children := configChildren(node)
	for i, c := range children {
		id := "item" + strconv.Itoa(i)
		input := formInput{Name: id, Label: c.key, Type: "text", Value: c.value()}
		switch v := c.value().(type) {
		case map[string]any, []any:
			dest := maps.Clone(loc)
			dest.Add("item", strconv.Itoa(i))
			label := configLabel(c)
			p.Blocks = append(p.Blocks, admEntry(id, label, ""))
			p.Actions = append(p.Actions, admOpen("open:"+id, T(in, "Open"), id, path(dest)))
			continue
		case bool:
			input.Type = "boolean"
		case json.Number:
			input.Value = v.String()
		case string:
			if strings.Contains(v, "\n") {
				input.Type = "longtext"
			}
		default:
			continue
		}
		if !configEditable(snap.Editable[f.file], append(keys, c.pathKey)) {
			p.Blocks = append(p.Blocks, admEntry(id, c.key, fmt.Sprint(c.value())))
			continue
		}
		fields[id] = c
		versions[id] = snap.Version
		preview.Touches = append(preview.Touches, id)
		inputs = append(inputs, input)
	}
	location := path(loc)
	if tok := q.Get("review"); tok != "" {
		return reviewConfiguration(ctx, in, tok, location, title, snap, file, tree, fields, ref)
	}
	if _, isMap := node.(map[string]any); isMap || ref.pathKey != "" && isConfigList(node) {
		if file == "data_entry" && configEditable(snap.Editable[f.file], []string{"ui", "sail", "screens", "work", "layout", "[]", "id"}) && layoutLocation(keys) {
			if q.Get("op") == "layout" {
				return designLayout(in, tree, ref, loc, snap.Version, keys), nil
			}
			dest := maps.Clone(loc)
			dest.Set("op", "layout")
			p.Actions = append(p.Actions, admNav("config:layout", T(in, "Design layout"), path(dest)))
		}
		if file == "schema" && len(keys) == 3 && (keys[0] == "entities" && keys[2] == "properties" || keys[0] == "types" && keys[2] == "values") && len(children) > 0 {
			label := T(in, "Rename property")
			if keys[0] == "types" {
				label = T(in, "Map removed option")
			}
			if q.Get("op") == "migrate" {
				return migrationForm(in, snap, tree, keys, children, loc, label), nil
			}
			dest := maps.Clone(loc)
			dest.Set("op", "migrate")
			p.Actions = append(p.Actions, admNav("config:migrate", label, path(dest)))
		}
		if op := authorShortcut(file, keys); op != "" {
			if q.Get("op") == op {
				inputs, err := authorInputs(ctx, in, tree, op, isMap)
				if err != nil {
					return Built{}, ReadError(err)
				}
				return configureStructure(in, ref, tree, title, loc, snap.Version, file, op, isMap, inputs, ""), nil
			}
			dest := maps.Clone(loc)
			dest.Set("op", op)
			p.Actions = append(p.Actions, admNav("config:author", T(in, op), path(dest)))
		}
		if op := configShortcut(keys); file == "data_entry" && op != "" && isMap == (len(keys) == 1) {
			if q.Get("op") == op {
				return guidedConfig(ctx, in, ref, tree, title, loc, snap.Version, op, keys)
			}
			dest := maps.Clone(loc)
			dest.Set("op", op)
			p.Actions = append(p.Actions, admNav("config:guided", T(in, op), path(dest)))
		}
		for _, op := range []string{"Add", "Move", "Remove"} {
			if op != "Add" && len(children) == 0 || op == "Move" && len(children) < 2 {
				continue
			}
			if q.Get("op") == op {
				return configureStructure(in, ref, tree, title, loc, snap.Version, file, op, isMap, nil, ""), nil
			}
			dest := maps.Clone(loc)
			dest.Set("op", op)
			p.Actions = append(p.Actions, admNav("config:"+op, T(in, op), path(dest)))
		}
	}
	if len(inputs) == 0 {
		if len(p.Blocks) == 0 {
			p.Blocks = append(p.Blocks, admEntry("empty", f.file, T(in, "No editable fields")))
		}
		return Built{Page: p}, nil
	}
	p.Actions = append(p.Actions, pageForm(preview, versions, inputs...))
	return Built{Page: p, Submit: func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		return previewConfiguration(ctx, in, s, snap.Version, file, tree, loc, inputs, fields)
	}}, nil
}

func previewConfiguration(ctx context.Context, in Input, s *halyard.Submit, version, file string, tree any, loc url.Values, inputs []formInput, fields map[string]configChild) (*halyard.Outcome, error) {
	path := func(q url.Values) string { return viewPath(in.Target, q, "configure") }
	location := path(loc)
	change := configChange{Version: version, Location: location, Values: map[string]any{}}
	var summary []string
	for _, input := range inputs {
		id := input.Name
		v, ok := s.Values[id]
		if !ok {
			continue
		}
		if s.Preconditions[id] != version {
			return admInvalid(s, "", T(in, "Reload the configuration and try again.")), nil
		}
		c := fields[id]
		switch c.value().(type) {
		case bool:
			if _, ok := v.(bool); !ok {
				return admInvalid(s, id, T(in, "Invalid value")), nil
			}
		case json.Number:
			str, _ := v.(string)
			str = strings.TrimSpace(str)
			if str == "" || !json.Valid([]byte(str)) || !strings.ContainsAny(str[:1], "-0123456789") {
				return admInvalid(s, id, T(in, "Invalid number")), nil
			}
			v = json.Number(str)
		default:
			if _, ok := v.(string); !ok {
				return admInvalid(s, id, T(in, "Invalid value")), nil
			}
		}
		if v == c.value() {
			continue
		}
		summary = append(summary, fmt.Sprintf("%s\n%v → %v", c.key, c.value(), v))
		change.Values[id] = v
		c.pair[c.index] = v
	}
	if len(summary) == 0 {
		return admInvalid(s, "", T(in, "No changes")), nil
	}
	return checkConfiguration(ctx, in, s, change, summary, file, tree, loc)
}

func checkConfiguration(ctx context.Context, in Input, s *halyard.Submit, change configChange, summary []string, file string, tree any, loc url.Values) (*halyard.Outcome, error) {
	return previewDraft(ctx, in, s, change, summary, map[string]any{"base_version": change.Version, file: tree}, loc)
}
func previewDraft(ctx context.Context, in Input, s *halyard.Submit, change configChange, summary []string, body map[string]any, loc url.Values) (*halyard.Outcome, error) {
	path := func(q url.Values) string { return viewPath(in.Target, q, "configure") }
	var result configEditResult
	if err := admPost(ctx, in, "_configure/preview", body, &result); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	if len(result.Problems) > 0 {
		var problems []string
		for _, problem := range result.Problems {
			problems = append(problems, strings.TrimSpace(problem.File+" "+problem.Path+" "+problem.Message))
		}
		return admInvalid(s, "", strings.Join(problems, "\n")), nil
	}
	if m := result.Migration; m != nil {
		summary = append(summary, m.Title)
		for _, step := range m.Steps {
			summary = append(summary, fmt.Sprintf("%s %s.%s %s → %s (%d)", step.Kind, step.Entity, step.Property, step.From, step.To, step.Count))
		}
	}
	change.Summary = strings.Join(summary, "\n\n")
	loc.Set("review", configReviews.put(principalOf(ctx), change))
	return &halyard.Outcome{Outcome: halyard.Stored, To: path(loc)}, nil
}

func reviewConfiguration(ctx context.Context, in Input, tok, location, title string, snap configSnapshot, file string, tree any, fields map[string]configChild, ref configChild) (Built, error) {
	version := snap.Version
	change, ok := configReviews.get(principalOf(ctx), tok)
	if !ok || change.Location != location || change.Version != version {
		p := admNoticePage(title, T(in, "Reload the configuration and try again."))
		p.Actions = append(p.Actions, admNav("reload", T(in, "Reload"), location))
		return Built{Page: p}, nil
	}
	if change.Edit != nil {
		if !change.Edit.apply(ref) {
			return Built{}, server.ErrNotFound
		}
	}
	for id, v := range change.Values {
		c, ok := fields[id]
		if !ok {
			return Built{}, server.ErrNotFound
		}
		c.pair[c.index] = v
	}
	body := map[string]any{"base_version": version, file: tree}
	if change.Migration != nil {
		var ok bool
		body, _, ok = change.Migration.draft(snap, tree)
		if !ok {
			return Built{}, server.ErrNotFound
		}
	}
	p := entryPage(title, "changes", T(in, "Review changes"), change.Summary, nil)
	p.Actions = []halyard.Action{admNav("cancel", T(in, "Cancel"), location),
		{ID: "save", Label: T(in, "Save"), Weight: "main", Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelPage}}}
	return Built{Page: p, Submit: func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		var result configEditResult
		if err := admPost(ctx, in, "_configure/save", body, &result); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		if !result.Saved {
			return admInvalid(s, "", T(in, "Reload the configuration and try again.")), nil
		}
		configReviews.drop(principalOf(ctx), tok)
		if result.Incomplete {
			return &halyard.Outcome{Outcome: halyard.Stored, To: viewPath(in.Target, url.Values{"migration": {"pending"}}, "configure")}, nil
		}
		return &halyard.Outcome{Outcome: halyard.Stored, To: location}, nil
	}}, nil
}
