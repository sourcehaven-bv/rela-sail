package pages

import (
	"context"
	"maps"
	"slices"
	"strconv"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// The rows editor: a `rows` property (a small table stored on the item)
// as one record@1 per row, with an inline edit per column (vocabulary
// props.edit), a remove action per row and an add form. Each write sends
// the whole list with the property's version token, so a change by
// someone else meanwhile is refused as stale.

const (
	actRowSet = "rowset:" // + property + ":" + column
	actRowDel = "rowdel:" // + property
	actRowAdd = "rowadd:" // + property
)

// rowRef is the property and index of a row block.
type rowRef struct {
	prop  string
	index int
}

// rowColumns are the columns of a rows property in name order.
func rowColumns(def *v1.RowsDef) []string {
	return slices.Sorted(maps.Keys(def.Fields))
}

// rowsValue is the stored rows of prop: a list of objects.
func (ec *entityCtx) rowsValue(prop string) []map[string]any {
	list, _ := ec.e.Properties[prop].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		m, _ := r.(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		out = append(out, m)
	}
	return out
}

// rowsBlocks are the blocks of rows property f in section i, and its
// actions on the page.
func (ec *entityCtx) rowsBlocks(pb *pageBuild, i int, f v1.SectionField) []halyard.Block {
	prop := ec.def.Properties[f.Property]
	def := prop.Rows
	cols := rowColumns(def)
	label := cmpOr(f.Label, propLabel(prop, f.Property))
	rows := ec.rowsValue(f.Property)
	editable := f.Render != "display" && ec.editable(f.Property)
	cls := "rows:" + f.Property
	base := "rows:" + ec.sectionKey(i) + ":" + f.Property + ":"
	tok := ec.versions()[f.Property]
	var edit []string
	if editable {
		for _, c := range cols {
			if in, ok := fieldInput(ec.in.Lang, ec.schema, c, def.Fields[c], "", nil, nil, nil); ok && !in.Readonly {
				edit = append(edit, c)
			}
		}
	}
	if ec.rowRefs == nil {
		ec.rowRefs = map[string]rowRef{}
	}
	var out []halyard.Block
	for n, r := range rows {
		row := rec{Key: strconv.Itoa(n + 1), Fields: []baseline.Field{}}
		for _, c := range cols {
			row.Fields = append(row.Fields, cellField(ec.in.Lang, ec.schema, c, def.Fields[c], r[c]))
		}
		id := base + strconv.Itoa(n)
		ec.rowRefs[id] = rowRef{prop: f.Property, index: n}
		b := row.block(id, Tf(ec.in, "%s, row %d", label, n+1))
		if editable {
			b.Class = cls
			if tok != "" {
				b.V = map[string]string{f.Property: tok}
			}
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		out = append(out, emptyBlock(ec.in.Lang, base+"none", Tf(ec.in, "%s: none", label)))
	}
	if !editable {
		return out
	}
	pb.page.Classes[cls] = halyard.Class{Edit: edit, Actions: []string{actRowDel + f.Property}}
	target := &halyard.Target{Selector: map[string]string{"class": cls}}
	for _, c := range edit {
		in, _ := fieldInput(ec.in.Lang, ec.schema, c, def.Fields[c], "", nil, nil, nil)
		e := vocab.Edit{Input: in.Type, Choices: in.Choices, Min: numberHint(in.Min), Max: numberHint(in.Max), Step: numberHint(in.Step)}
		pb.page.Actions = append(pb.page.Actions, inlineForm(halyard.Action{ID: actRowSet + f.Property + ":" + c,
			Label: Tf(ec.in, "Set %s", in.Label), Kind: halyard.KindSubmit, Optimistic: "set",
			Scope:   halyard.Scope{Level: halyard.LevelField, Field: c, Target: target},
			Touches: []string{f.Property}}, e, in))
	}
	pb.page.Actions = append(pb.page.Actions, halyard.Action{ID: actRowDel + f.Property, Label: T(ec.in, "Remove row"),
		Kind: halyard.KindSubmit, Weight: "danger", Touches: []string{f.Property},
		Scope: halyard.Scope{Level: halyard.LevelBlock, Target: target}})
	if def.Max == 0 || len(rows) < def.Max {
		var inputs []formInput
		for _, c := range edit {
			in, _ := fieldInput(ec.in.Lang, ec.schema, c, def.Fields[c], "", nil, nil, nil)
			in.Name = c
			inputs = append(inputs, in)
		}
		add := withForm(halyard.Action{ID: actRowAdd + f.Property, Label: Tf(ec.in, "Add a row to %s", label),
			Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelPage}}, inputs...)
		pb.page.Actions = append(pb.page.Actions, add)
	}
	return out
}

// cellField is the field of column name of a row, with raw for a number
// or a date.
func cellField(l Lang, schema *v1.Schema, name string, col v1.PropertyDef, val any) baseline.Field {
	f := baseline.Field{Field: name, Label: propLabel(col, name)}
	switch t := val.(type) {
	case nil:
	case bool:
		f.Value = T(l, "No")
		if t {
			f.Value = T(l, "Yes")
		}
	case float64:
		f.Value = strconv.FormatFloat(t, 'f', -1, 64)
		f.Kind, f.Raw = baseline.FieldKindNumber, f.Value
	case string:
		f.Value = t
		if len(propValues(schema, col)) > 0 {
			f.Value = valueLabel(schema, col, t)
		}
		if isDateType(col.Type) {
			t = calendarValue(col.Type, t)
			f = withRaw(l, baseline.Field{Field: name, Label: f.Label, Value: shownDate(l, t)}, col.Type, []string{t})
		}
	default:
		f.Value = strProp(val)
	}
	return f
}

// rowsSubmit performs the rows editor's actions on rows property prop:
// set one cell, remove a row, or add one.
func (es *entitySubmit) rowsSubmit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	ec := es.ec
	l := langOf(ctx)
	unknown := Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
		Detail: T(l, "This action is not available.")})
	var prop string
	switch {
	case a.Scope.Level == halyard.LevelField:
		ref, ok := ec.rowRefs[s.Subject]
		if !ok || a.ID != actRowSet+ref.prop+":"+a.Scope.Field {
			return unknown, nil
		}
		prop = ref.prop
	case a.Scope.Level == halyard.LevelBlock:
		ref, ok := ec.rowRefs[s.Subject]
		if !ok || a.ID != actRowDel+ref.prop {
			return unknown, nil
		}
		prop = ref.prop
	default:
		prop = a.ID[len(actRowAdd):]
	}
	pdef := ec.def.Properties[prop]
	if pdef.Rows == nil || !ec.editable(prop) {
		return unknown, nil
	}
	pre, refusal := tokensOf(l, []string{prop}, ec.versions(), s)
	if refusal != nil {
		return refusal, nil
	}
	rows := ec.rowsValue(prop)
	switch {
	case a.Scope.Level == halyard.LevelField:
		col := a.Scope.Field
		raw, sent := s.Values["value"]
		if !sent {
			return Refused(halyard.Problem{Code: halyard.CodeNeedsInput, Subject: s.Subject,
				Detail: T(l, "This action needs more input.")}), nil
		}
		ref := ec.rowRefs[s.Subject]
		v, err := cellValue(ec.schema, pdef.Rows.Fields[col], raw, rows[ref.index][col])
		if err != nil {
			return errBadValue(l, s.Subject, "value", err), nil
		}
		rows[ref.index] = maps.Clone(rows[ref.index])
		if v == nil {
			delete(rows[ref.index], col)
		} else {
			rows[ref.index][col] = v
		}
	case a.Scope.Level == halyard.LevelBlock:
		rows = slices.Delete(rows, ec.rowRefs[s.Subject].index, ec.rowRefs[s.Subject].index+1)
	default:
		if pdef.Rows.Max > 0 && len(rows) >= pdef.Rows.Max {
			return Refused(halyard.Problem{Code: halyard.CodeInvalid, Subject: s.Subject,
				Detail: Tf(l, "At most %d rows.", pdef.Rows.Max)}), nil
		}
		row := map[string]any{}
		for _, c := range rowColumns(pdef.Rows) {
			raw, sent := s.Values[c]
			if !sent {
				continue
			}
			v, err := cellValue(ec.schema, pdef.Rows.Fields[c], raw, nil)
			if err != nil {
				return errBadValue(l, s.Subject, c, err), nil
			}
			if v != nil {
				row[c] = v
			}
		}
		rows = append(rows, row)
	}
	list := make([]any, len(rows))
	for n, r := range rows {
		list[n] = r
	}
	p := entityPatch{Properties: map[string]any{prop: list}}
	if t, ok := pre[prop]; ok {
		p.Preconditions = &v1.Preconditions{Properties: map[string]string{prop: t}}
	}
	out, err := patchEntity(ctx, ec.in.API, ec.plural, ec.writeAddr(), p)
	if err != nil {
		return WriteOutcome(l, s.Subject, err)
	}
	return Stored(s.Subject, out.Warnings), nil
}

// cellValue is the stored value of a cell of column col from raw; nil
// clears the cell.
func cellValue(schema *v1.Schema, col v1.PropertyDef, raw, prev any) (any, error) {
	if raw == nil || raw == "" {
		if col.Required {
			return nil, errEmpty
		}
		return nil, nil
	}
	return wireValueWas(kindOf(schema, col, ""), col, raw, prev)
}
