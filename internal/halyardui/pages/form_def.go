package pages

import (
	"maps"
	"slices"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// formDef is a form as the pages use it: a configured form, or one
// generated from the metamodel for a type without one.
type formDef struct {
	// id is the configured form id, "" for a generated form.
	id          string
	typ         string
	title       string
	description string
	body        bool
	edit        bool
	steps       []formStep
	// renews marks a create form whose save opens a fresh form itself
	// (quick entry): it offers no "Create and add another".
	renews bool
}

// formStep is one screen of a form. A form without steps has one.
type formStep struct {
	title, description string
	fields             []formField
	relations          []formRelation
}

type formField struct {
	property, label, help, widget, def string
	required                           *bool
	hidden                             bool
	transitions                        map[string][]string
	// keep carries the value into the next create of "Create and add
	// another" (keep_on_add_another).
	keep bool
}

type formRelation struct {
	relation, direction, targetType, label string
	required                               bool
	// keep carries the targets into the next create of "Create and add
	// another" (keep_on_add_another).
	keep bool
}

// configForm converts configured form id of cfg; ok is false when there is
// none.
func configForm(cfg *v1.Config, id string) (formDef, bool) {
	if cfg == nil {
		return formDef{}, false
	}
	f, ok := cfg.Forms[id]
	if !ok {
		return formDef{}, false
	}
	d := formDef{id: id, typ: f.EntityType, title: f.Title, description: f.Description,
		body: f.Body == nil || *f.Body, edit: f.Mode == "edit"}
	conv := func(title, desc string, fields []formField, rels []formRelation) formStep {
		return formStep{title: title, description: desc, fields: fields, relations: rels}
	}
	fieldsOf := func(n int, get func(i int) formField) []formField {
		out := make([]formField, n)
		for i := range out {
			out[i] = get(i)
		}
		return out
	}
	top := conv("", "",
		fieldsOf(len(f.Fields), func(i int) formField {
			x := f.Fields[i]
			return formField{property: x.Property, label: x.Label, help: x.Help, widget: x.Widget, def: x.Default,
				required: x.Required, hidden: x.Hidden, transitions: x.Transitions, keep: x.KeepOnAddAnother}
		}), nil)
	for _, r := range f.Relations {
		top.relations = append(top.relations, formRelation{relation: r.Relation, direction: string(r.Direction),
			targetType: r.TargetType, label: r.Label, required: r.Required, keep: r.KeepOnAddAnother})
	}
	if len(f.Steps) == 0 {
		d.steps = []formStep{top}
		return d, true
	}
	for _, st := range f.Steps {
		s := conv(st.Title, st.Description,
			fieldsOf(len(st.Fields), func(i int) formField {
				x := st.Fields[i]
				return formField{property: x.Property, label: x.Label, help: x.Help, widget: x.Widget, def: x.Default,
					required: x.Required, hidden: x.Hidden, transitions: x.Transitions, keep: x.KeepOnAddAnother}
			}), nil)
		for _, r := range st.Relations {
			s.relations = append(s.relations, formRelation{relation: r.Relation, direction: string(r.Direction),
				targetType: r.TargetType, label: r.Label, required: r.Required, keep: r.KeepOnAddAnother})
		}
		d.steps = append(d.steps, s)
	}
	if len(top.fields) > 0 || len(top.relations) > 0 {
		d.steps[0].fields = append(top.fields, d.steps[0].fields...)
		d.steps[0].relations = append(top.relations, d.steps[0].relations...)
	}
	return d, true
}

// generatedForm is the form of every settable property of typ, the
// primary first, with the body.
func generatedForm(l Lang, schema *v1.Schema, typ string, edit bool) formDef {
	def := schema.Entities[typ]
	verb := "New %s"
	if edit {
		verb = "Edit %s"
	}
	d := formDef{typ: typ, title: Tf(l, verb, labelOfType(schema, typ)), body: true, edit: edit}
	var st formStep
	if def.Primary != "" {
		st.fields = append(st.fields, formField{property: def.Primary})
	}
	for _, name := range slices.Sorted(maps.Keys(def.Properties)) {
		if name == def.Primary || def.Properties[name].System != "" {
			continue
		}
		st.fields = append(st.fields, formField{property: name})
	}
	d.steps = []formStep{st}
	return d
}
