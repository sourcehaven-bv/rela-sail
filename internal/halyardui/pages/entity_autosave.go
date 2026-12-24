package pages

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// Autosave forms (core 6.5.4). The detail page shows each properties
// section's editable fields as live inputs of one halyard.form@1, as the
// SPA's inline property values do. The form has one autosave submit: the
// client sends each change the user keeps, with only that input and its
// version token. Relations and long text use separate blocks. Lists of lines and
// read-only or computed fields stay display lines.

// saveAction is the id prefix of a section's autosave action.
const saveAction = "save:"

// autoForm is the autosave form of one properties section.
type autoForm struct {
	id     string
	fields map[string]fieldRef
}

// autosaveKind reports whether a property of kind k is a live input.
func autosaveKind(k propKind) bool {
	switch k {
	case kindText, kindNumber, kindDate, kindDateTime, kindChoice, kindMultiChoice, kindBoolean:
		return true
	}
	return false
}

// autoInput reports whether section field f is a live input of the form:
// a writable, readable property of an autosave kind.
func (ec *entityCtx) autoInput(f v1.SectionField) (fieldRef, bool) {
	if f.Property == "" || f.Inaccessible || f.Relation != "" || f.Render == "display" || !ec.editable(f.Property) {
		return fieldRef{}, false
	}
	prop, ok := ec.def.Properties[f.Property]
	if !ok {
		return fieldRef{}, false
	}
	k := kindOf(ec.schema, prop, f.Widget)
	if !autosaveKind(k) {
		return fieldRef{}, false
	}
	return fieldRef{prop: prop, kind: k}, true
}

// fieldInputOf is the input of property name with its current value, the
// transitions rela allows from it and the values rela refuses.
func (ec *entityCtx) fieldInputOf(name string, prop v1.PropertyDef, widget string) (formInput, bool) {
	var opts map[string]bool
	if ec.e.FieldAffordances != nil {
		opts = (*ec.e.FieldAffordances)[name].Options
	}
	var tr []v1.Transition
	if ec.e.Transitions != nil {
		if t, ok := (*ec.e.Transitions)[name]; ok {
			tr = t
			if tr == nil {
				tr = []v1.Transition{}
			}
		}
	}
	in, ok := fieldInput(ec.in.Lang, ec.schema, name, prop, widget, ec.e.Properties[name], tr, opts)
	return withChoiceColors(in, newValuesIn(ec.schema, ec.in), ec.typ, name), ok
}

// sectionForm is the autosave form of properties section i over inputs,
// with the version tokens of their fields, and its action. It returns no
// blocks for no inputs.
func (ec *entityCtx) sectionForm(pb *pageBuild, i int, label string, refs map[string]fieldRef,
	inputs []formInput) ([]halyard.Block, []halyard.Markup) {

	if len(inputs) == 0 {
		return nil, nil
	}
	key := ec.sectionKey(i)
	// The id differs from the form id of any action ("form:<action>").
	id := "form:props:" + key
	v := map[string]string{}
	names := make([]string, 0, len(inputs))
	for _, in := range inputs {
		names = append(names, in.Name)
		if t := ec.versions()[in.Name]; t != "" {
			v[in.Name] = t
		}
	}
	if len(v) == 0 {
		v = nil
	}
	blocks, markup := formBlocks(id, label, v, nil, inputs)
	pb.page.Actions = append(pb.page.Actions, halyard.Action{
		ID: saveAction + key, Label: T(ec.in, "Save"), Kind: halyard.KindSubmit, Commit: action.CommitChange,
		Touches: names, Form: id, Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: id}},
	})
	if pb.autos == nil {
		pb.autos = map[string]autoForm{}
	}
	pb.autos[saveAction+key] = autoForm{id: id, fields: refs}
	return blocks, markup
}

// saveSection writes the inputs a change of autosave form af sends: one,
// or all of them from a client that does not know autosave. It writes only
// the inputs sent and never reads an absent one as cleared. Each field is
// checked against the build: an input of the form, writable, with a value
// that fits; clearing a required field is refused.
func (es *entitySubmit) saveSection(ctx context.Context, af autoForm, s *halyard.Submit) (*halyard.Outcome, error) {
	ec := es.ec
	l := langOf(ctx)
	if len(s.Values) == 0 {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Subject: s.Subject,
			Detail: T(l, "The change has no value.")}), nil
	}
	names := slices.Sorted(maps.Keys(s.Values))
	p := entityPatch{Properties: map[string]any{}}
	for _, name := range names {
		f, ok := af.fields[name]
		if !ok || !ec.editable(name) {
			return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: valuePath(name), Subject: s.Subject,
				Detail: T(l, "This form has no such input.")}), nil
		}
		val, err := wireValueWas(f.kind, f.prop, s.Values[name], ec.e.Properties[name])
		switch {
		case errors.Is(err, errEmpty) && f.prop.Required:
			return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: valuePath(name), Subject: s.Subject,
				Detail: T(l, "A value is required.")}), nil
		case errors.Is(err, errEmpty):
			p.Unset = append(p.Unset, name)
		case err != nil:
			return errBadValue(l, s.Subject, valueName(name), err), nil
		default:
			p.Properties[name] = val
		}
	}
	pre, refusal := tokensOf(l, names, ec.versions(), s)
	if refusal != nil {
		return refusal, nil
	}
	p.Preconditions = &v1.Preconditions{Properties: pre}
	out, err := patchEntity(ctx, ec.in.API, ec.plural, ec.writeAddr(), p)
	if err != nil {
		return WriteOutcome(l, s.Subject, err)
	}
	return Stored(s.Subject, out.Warnings), nil
}

// valueName is input name escaped as a JSON Pointer token.
func valueName(name string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
}

// valuePath is the problem path of input name (core 7.1).
func valuePath(name string) string { return "/values/" + valueName(name) }
