package pages

import (
	"context"
	"net/http"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

// Board quick add and add column (vocabulary 5.1). A lane's quick add is a
// page form with one text input whose submit names the lane in
// props.lane; the add-column control is the same form with props.lane
// empty.

// Action ids of the board forms.
const (
	actLaneAdd = "add:"
	actAddCol  = "addcol"
)

// laneForms adds the quick add form of each lane on p, in lane order.
func (kb *boardBuild) laneForms(p *halyard.Page) {
	n := 0
	for _, m := range p.Markup {
		if _, ok := kb.sub.lanes[m.ID]; !ok {
			continue
		}
		n++
		label := Tf(kb.in, "Add a card to %s", m.Label)
		if m.Parent != "" {
			if sw := markupLabel(p, m.Parent); sw != "" {
				label = Tf(kb.in, "Add a card to %s, %s", m.Label, sw)
			}
		}
		a := pageForm(halyard.Action{ID: actLaneAdd + m.ID, Label: T(kb.in, "Add card"), Kind: halyard.KindSubmit,
			Weight: "main", Scope: halyard.Scope{Level: halyard.LevelPage}, Props: map[string]any{"lane": m.ID}}, nil,
			formInput{Name: "title", Label: T(kb.in, "Add a card…"), Type: "text", Required: true})
		p.Actions = append(p.Actions, namedForm(a, label))
	}
}

func markupLabel(p *halyard.Page, id string) string {
	for _, m := range p.Markup {
		if m.ID == id {
			return m.Label
		}
	}
	return ""
}

// addColumnForm adds the add-column form for a user who may configure:
// only on a board grouped by a property (rela adds the value to its enum).
func (kb *boardBuild) addColumnForm(p *halyard.Page) {
	b := kb.b
	if !b.board.AddColumn || b.col == "" || b.rel != "" {
		return
	}
	me, err := getJSON[meResponse](kb.ctx, kb.in.API, "/api/v1/_me")
	if err != nil || !me.CanConfigure {
		return
	}
	a := pageForm(halyard.Action{ID: actAddCol, Label: T(kb.in, "Add column"), Kind: halyard.KindSubmit,
		Weight: "main", Scope: halyard.Scope{Level: halyard.LevelPage}, Props: map[string]any{"lane": ""}}, nil,
		formInput{Name: "name", Label: T(kb.in, "Column name…"), Type: "text", Required: true})
	p.Actions = append(p.Actions, namedForm(a, T(kb.in, "Name of the new column")))
}

// configurePath is rela's Configure API.
const configurePath = "/api/v1/_configure"

// configResult is the answer to a Configure save.
type configResult struct {
	Saved    bool `json:"saved"`
	Problems []struct {
		Message string `json:"message"`
	} `json:"problems"`
}

// addColumn adds a column named by the submit to the board, as the SPA's
// addEnumColumn: the value goes into the column property's enum, with the
// name as its label, and into the board's columns when the board lists
// them. rela checks config:edit again on the save and refuses a draft
// made on an older version (409).
func (bs *boardSubmit) addColumn(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	l := langOf(ctx)
	name, _ := s.Values["name"].(string)
	name = strings.TrimSpace(name)
	value := machineName(name)
	bad := func(detail string) *halyard.Outcome {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/name", Subject: s.Subject, Detail: detail})
	}
	if value == "" {
		return bad(T(l, "A column name needs a letter or digit.")), nil
	}
	var snap map[string]any
	if err := bs.api.Do(ctx, http.MethodGet, configurePath, nil, &snap); err != nil {
		return WriteOutcome(l, s.Subject, err)
	}
	draft, exists, ok := addEnumColumn(snap, bs.b.typ, bs.b.col, bs.b.id, name, value)
	if !ok {
		return bad(T(l, "This board cannot get a column here.")), nil
	}
	if exists != "" {
		return bad(Tf(l, "The column %s exists already.", exists)), nil
	}
	var res configResult
	if err := bs.api.Do(ctx, http.MethodPost, configurePath+"/save", draft, &res); err != nil {
		return WriteOutcome(l, s.Subject, err)
	}
	if !res.Saved {
		detail := T(l, "The column was not added.")
		if len(res.Problems) > 0 && res.Problems[0].Message != "" {
			detail = res.Problems[0].Message
		}
		return bad(detail), nil
	}
	return &halyard.Outcome{Outcome: halyard.Stored, Frame: &halyard.Frame{Reload: true}}, nil
}

// addEnumColumn is the draft that adds column value, labelled name, to
// property prop of entity type typ and to the columns of board id, from
// Configure snapshot snap. exists is the label of the column that has the
// value or name already. ok is false when prop is no inline enum.
func addEnumColumn(snap map[string]any, typ, prop, id, name, value string) (draft map[string]any, exists string, ok bool) {
	schema := deepCopy(snap["schema"])
	dataEntry := deepCopy(snap["data_entry"])
	p, _ := mapPath(schema, "entities", typ, "properties", prop)
	if p == nil || p["type"] != "enum" {
		return nil, "", false
	}
	labels, _ := p["labels"].(map[string]any)
	var values []option
	for _, v := range anyStrings(p["values"]) {
		lab, _ := labels[v].(string)
		values = append(values, option{value: v, label: cmpOr(lab, v)})
	}
	board, _ := mapPath(dataEntry, "kanbans", id)
	_, listed := board["columns"]
	var columns []option
	if listed {
		list, _ := board["columns"].([]any)
		for _, c := range list {
			m, _ := c.(map[string]any)
			v, _ := m["value"].(string)
			lab, _ := m["label"].(string)
			columns = append(columns, option{value: v, label: lab})
		}
		if o, found := matchOption(columns, value, name); found {
			return nil, cmpOr(o.label, o.value), true
		}
	} else if o, found := matchOption(values, value, name); found {
		return nil, cmpOr(o.label, o.value), true
	}
	draft = map[string]any{"base_version": snap["version"]}
	col, known := matchOption(values, value, name)
	if !known {
		col = option{value: value, label: name}
		list, _ := p["values"].([]any)
		p["values"] = append(list, value)
		if name != value {
			if labels == nil {
				labels = map[string]any{}
				p["labels"] = labels
			}
			labels[value] = name
		}
		draft["schema"] = schema
	}
	if listed {
		list, _ := board["columns"].([]any)
		board["columns"] = append(list, map[string]any{"value": col.value, "label": col.label})
		draft["data_entry"] = dataEntry
	}
	return draft, "", true
}

type option struct{ value, label string }

func matchOption(opts []option, value, name string) (option, bool) {
	folded := strings.ToLower(name)
	for _, o := range opts {
		if o.value == value || strings.ToLower(o.label) == folded {
			return o, true
		}
	}
	return option{}, false
}

// machineName is the value of a column name, as the SPA's machineName:
// lower case, accents dropped, runs of other characters as one "_".
func machineName(label string) string {
	var b strings.Builder
	sep := false
	for _, r := range norm.NFKD.String(strings.ToLower(strings.TrimSpace(label))) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			if sep && b.Len() > 0 {
				b.WriteByte('_')
			}
			sep = false
			b.WriteRune(r)
		default:
			sep = true
		}
	}
	return b.String()
}

// mapPath walks the maps of v along keys.
func mapPath(v any, keys ...string) (map[string]any, bool) {
	for _, k := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		v = m[k]
	}
	m, ok := v.(map[string]any)
	return m, ok
}

func anyStrings(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// deepCopy copies the maps and lists of a decoded JSON value.
func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = deepCopy(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = deepCopy(x)
		}
		return out
	}
	return v
}
