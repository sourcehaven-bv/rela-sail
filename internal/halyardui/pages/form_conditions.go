package pages

import (
	"context"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

// Only expose parsed conditions whose operands are actually on this form.
type draftRules struct {
	Prefix string            `json:"prefix"`
	Kinds  map[string]string `json:"kinds"`
	Rules  []draftRule       `json:"rules"`
}
type draftRule struct {
	Name     string           `json:"name"`
	Visible  *uiconf.FormExpr `json:"visible,omitempty"`
	Required *uiconf.FormExpr `json:"required,omitempty"`
	Always   bool             `json:"always,omitempty"`
	Confirm  string           `json:"confirm,omitempty"`
	field    formField
}

func bothConditions(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return "(" + a + ") and (" + b + ")"
}

func (fc *formCtx) prepareConditions() {
	d := draftRules{Prefix: inProp, Kinds: map[string]string{}}
	fields := map[string]formField{}
	for _, st := range fc.d.steps {
		for _, f := range st.fields {
			fields[inProp+f.property] = f
			fields[inFile+f.property] = f
		}
		for _, r := range st.relations {
			key := fc.wireKey(r)
			for _, prefix := range []string{inRel, inRelAdd} {
				fields[prefix+key] = formField{visible: r.visible}
			}
		}
	}
	for _, in := range fc.inputs {
		if p, ok := strings.CutPrefix(in.Name, inProp); ok {
			d.Kinds[p] = string(fc.def.Properties[p].Type)
		}
	}
	compile := func(s string) *uiconf.FormExpr {
		if s == "" {
			return nil
		}
		e, err := uiconf.ParseFormExpr(s, d.Kinds)
		if err != nil {
			return nil
		}
		return &e
	}
	var prompts []formInput
	for i := range fc.inputs {
		in := &fc.inputs[i]
		f := fields[in.Name]
		rule := draftRule{Name: in.Name, Visible: compile(f.visible), Required: compile(f.requiredWhen), Always: in.Required, field: f}
		if rule.Visible == nil && rule.Required == nil {
			continue
		}
		if !in.Readonly {
			in.Required = false
		}
		if _, ok := fc.props[f.property]; ok && fc.e != nil && rule.Visible != nil && valueString(fc.e.Properties[f.property]) != "" && f.clear == "confirm" {
			rule.Confirm = "clear:" + f.property
			prompts = append(prompts, formInput{Name: rule.Confirm, Label: Tf(fc.in, "Clear %s if hidden", in.Label), Type: "boolean", Value: false})
		}
		d.Rules = append(d.Rules, rule)
	}
	fc.inputs = append(fc.inputs, prompts...)
	fc.conditions = d
}

// Evaluate the same snapshot for every field before discarding hidden edits.
// Never take a clear instruction or expression from the submitted values.
func (fc *formCtx) applyConditions(ctx context.Context, subject string, values map[string]any) ([]string, *halyard.Outcome) {
	d := fc.conditions
	if len(d.Rules) == 0 {
		return nil, nil
	}
	draft := map[string]string{}
	effective := map[string]any{}
	for _, in := range fc.inputs {
		v, ok := values[in.Name]
		if !ok || in.Readonly {
			v = in.Value
		}
		effective[in.Name] = v
		if p, ok := strings.CutPrefix(in.Name, inProp); ok && v != nil {
			draft[p] = valueString(v)
		}
	}
	eval := func(s string, fallback bool) bool {
		if s == "" {
			return fallback
		}
		yes, err := uiconf.FormCondition(ctx, s, d.Kinds, draft)
		if err != nil {
			return fallback
		}
		return yes
	}
	invalid := func(name, detail string) *halyard.Outcome {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Subject: subject, Path: "/values/" + name, Detail: detail})
	}
	var unset []string
	for _, r := range d.Rules {
		f := r.field
		if r.Visible != nil && !eval(f.visible, true) {
			delete(values, r.Name)
			if _, ok := fc.props[f.property]; !ok || fc.e == nil || valueString(fc.e.Properties[f.property]) == "" {
				continue
			}
			if r.Confirm != "" && values[r.Confirm] != true {
				return nil, invalid(r.Confirm, T(ctx, "Confirm clearing the hidden value."))
			}
			if f.clear == "yes" || r.Confirm != "" {
				unset = append(unset, f.property)
			}
			continue
		}
		if (r.Always || r.Required != nil && eval(f.requiredWhen, false)) && strings.TrimSpace(valueString(effective[r.Name])) == "" {
			return nil, invalid(r.Name, T(ctx, "This field is required."))
		}
	}
	return unset, nil
}

// EditorVisibility gives an EditorForm the same conditional presentation
// as record forms. The submit handler still checks the chosen placement.
func EditorVisibility(p *halyard.Page, choice string, expressions map[string]string) {
	rules := draftRules{Kinds: map[string]string{choice: "string"}}
	for _, b := range p.Blocks {
		name, _ := b.Props["name"].(string)
		if expr, ok := expressions[name]; ok {
			if cond, err := uiconf.ParseFormExpr(expr, rules.Kinds); err == nil {
				rules.Rules = append(rules.Rules, draftRule{Name: name, Visible: &cond})
			}
		}
	}
	for i, a := range p.Actions {
		if a.ID == "save" && len(rules.Rules) > 0 {
			if a.Props == nil {
				p.Actions[i].Props = halyard.Props{}
			}
			p.Actions[i].Props["halyard-components.conditions"] = rules
		}
	}
}
