package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

func layoutLocation(keys []string) bool {
	if len(keys) < 3 || keys[0] != "ui" || keys[1] != "sail" {
		return false
	}
	switch keys[2] {
	case "groups":
		return len(keys) == 3 || len(keys) == 4
	case "screens":
		return len(keys) == 3 || len(keys) == 5 && keys[4] == "layout"
	}
	return false
}

type layoutCell = LayoutCell

// LayoutCell is the geometry sent to the Halyard layout control.
type LayoutCell struct {
	ID           string            `json:"id"`
	Span         map[string]int    `json:"span,omitempty"`
	Presentation map[string]string `json:"presentation,omitempty"`
}

// Only geometry and ordering change for existing cells. Preserve the original
// sequence index, view, selection links and any future metadata.
func (edit configEdit) applyLayout(ref configChild) bool {
	cells, ok := configValue(edit.Raw)
	if !ok || !isConfigList(cells) || len(configChildren(cells)) == 0 {
		return false
	}
	if edit.Key != "" {
		if edit.Index == 1 {
			cells = map[string]any{"$m": []any{[]any{"layout", cells}}}
		}
		m, ok := ref.value().(map[string]any)
		if !ok || configGet(m, edit.Key) != nil {
			return false
		}
		configSet(m, edit.Key, cells)
		return true
	}
	old := map[string]map[string]any{}
	for _, c := range configChildren(ref.value()) {
		id, _ := configGet(c.value(), "id").(string)
		old[id], _ = c.value().(map[string]any)
	}
	for _, cell := range configChildren(cells) {
		id, _ := configGet(cell.value(), "id").(string)
		if m := old[id]; m != nil {
			pairs, _ := m["$m"].([]any)
			m["$m"] = slices.DeleteFunc(pairs, func(p any) bool { key := p.([]any)[0]; return key == "presentation" || key == "span" })
			for _, k := range []string{"span", "presentation"} {
				if v := configGet(cell.value(), k); v != nil {
					configSet(m, k, v)
				}
			}
			cell.pair[cell.index] = m
		}
	}
	ref.pair[ref.index] = cells
	return true
}

func designLayout(in Input, tree any, ref configChild, loc url.Values, version string, keys []string) Built {
	create := len(keys) == 3
	screen := keys[2] == "screens"
	var cells []layoutCell
	var views []string
	if !create {
		for _, c := range configChildren(ref.value()) {
			id, _ := configGet(c.value(), "id").(string)
			item := layoutCell{ID: id, Span: map[string]int{}, Presentation: map[string]string{}}
			for _, span := range configChildren(configGet(c.value(), "span")) {
				item.Span[span.key] = atoiOr(fmt.Sprint(span.value()), 12)
			}
			for _, mode := range configChildren(configGet(c.value(), "presentation")) {
				item.Presentation[mode.key] = fmt.Sprint(mode.value())
			}
			cells = append(cells, item)

		}
	}
	for _, kind := range []string{"list", "kanban", "form", "dashboard", "calendar", "gantt", "grid", "document", "group"} {
		collection := configGet(tree, kind+"s")
		if kind == "group" {
			if !screen {
				continue
			}
			collection = configGet(configGet(configGet(tree, "ui"), "sail"), "groups")
		}
		for _, c := range configChildren(collection) {
			views = append(views, kind+":"+c.key)
		}
	}
	field, sources := LayoutInput(T(in, "Layout"), cells, views)
	inputs := []formInput{field}
	if create {
		inputs = append([]formInput{{Name: "key", Label: T(in, "Key"), Type: "text", Required: true}}, inputs...)
	}
	p := &halyard.Page{Title: T(in, "Design layout")}
	location := viewPath(in.Target, loc, "configure")
	a := halyard.Action{ID: "preview", Kind: halyard.KindSubmit, Label: T(in, "Preview changes"), Scope: halyard.Scope{Level: halyard.LevelPage}, Touches: []string{"layout"}}
	p.Actions = []halyard.Action{admNav("cancel", T(in, "Cancel"), location), pageForm(a, map[string]string{"layout": version}, inputs...)}
	return Built{Page: p, Submit: func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		if s.Preconditions["layout"] != version {
			return admInvalid(s, "layout", T(in, "Reload the configuration and try again.")), nil
		}
		edit, ok := layoutChange(admValue(s, "layout"), sources)
		if create {
			edit.Key = admValue(s, "key")
			if screen {
				edit.Index = 1
			}
		}
		if !ok || create && edit.Key == "" || !edit.apply(ref) {
			return admInvalid(s, "layout", T(in, "Invalid value")), nil
		}
		return checkConfiguration(ctx, in, s, configChange{Version: version, Location: location, Edit: &edit}, []string{edit.Key, edit.Raw}, "data_entry", tree, loc)
	}}
}

func layoutChange(raw string, sources map[string]string) (configEdit, bool) {
	var cells []layoutCell
	if len(raw) > 65536 || json.Unmarshal([]byte(raw), &cells) != nil || len(cells) < 1 || len(cells) > 30 {
		return configEdit{}, false
	}
	seen := map[string]bool{}
	var rows []map[string]any
	for _, c := range cells {
		source, ok := sources[c.ID]
		if !ok || seen[c.ID] {
			return configEdit{}, false
		}
		seen[c.ID] = true
		row := map[string]any{"id": c.ID}
		if len(c.Span) > 0 {
			row["span"] = c.Span
		}
		if len(c.Presentation) > 0 {
			row["presentation"] = c.Presentation
		}
		if group, ok := strings.CutPrefix(source, "group:"); ok {
			row["use"] = group
		} else if source != "" {
			row["view"] = source
		}
		rows = append(rows, row)
	}
	b, _ := json.MarshalIndent(rows, "", "  ")
	return configEdit{Op: "Layout", Raw: string(b)}, true
}

// LayoutInput binds new IDs to server-supplied views. Existing IDs retain their sources.
func LayoutInput(label string, cells []LayoutCell, views []string) (EditorInput, map[string]string) {
	choices := []choice{}
	sources := map[string]string{}
	for _, cell := range cells {
		choices = append(choices, choice{Value: cell.ID, Label: cell.ID})
		sources[cell.ID] = ""
	}
	for _, view := range views {
		id := fmt.Sprintf("area%d", len(choices)+1)
		for n := 1; ; n++ {
			if _, found := sources[id]; !found {
				break
			}
			id = fmt.Sprintf("area%d", len(choices)+1+n)
		}
		sources[id] = view
		choices = append(choices, choice{Value: id, Label: sources[id]})
	}
	if cells == nil {
		cells = []layoutCell{}
	}
	raw, _ := json.Marshal(cells)
	return EditorInput{Name: "layout", Label: label, Type: vocab.InputLayout, Choices: choices, Value: string(raw), Required: true}, sources

}

// LayoutRows checks the submission against the choices from this revision.
func LayoutRows(raw string, sources map[string]string) ([]map[string]any, bool) {
	edit, ok := layoutChange(raw, sources)
	var rows []map[string]any
	if !ok || json.Unmarshal([]byte(edit.Raw), &rows) != nil {
		return nil, false
	}
	return rows, true
}
