package pages

import (
	"cmp"
	"context"
	"maps"
	"slices"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"
)

// actRequest is what the action form page acts on: the submit it stands
// for, without values.
type actRequest struct {
	origin Target
	s      halyard.Submit
	// held are values the submit that asked for input already had, kept
	// for the user, such as the passage of a quote (core 6.4).
	held map[string]any
}

// parseAct reads the query of the action form page (see [actPath]).
func parseAct(ctx context.Context, in Input) (actRequest, error) {
	q := in.Target.Query
	on := q.Get("on")
	origin, err := ParseTarget(on)
	if err != nil || q.Get("a") == "" || len(origin.Segs) > 0 && origin.Segs[0] == actRoute {
		return actRequest{}, server.ErrNotFound
	}
	s := halyard.Submit{Path: on, Action: q.Get("a"), Subject: q.Get("s"), Field: q.Get("f"), Target: q.Get("t")}
	if k := q.Get("k"); k != "" {
		subjects, ok := bulkSubjects.get(principalOf(ctx), k)
		if !ok {
			return actRequest{}, server.ErrNotFound
		}
		s.Subjects = slices.Clone(subjects)
	}
	var held map[string]any
	if k := q.Get("qk"); k != "" {
		v, ok := quoteStash.get(principalOf(ctx), k)
		if !ok {
			return actRequest{}, server.ErrNotFound
		}
		held = v
	}
	return actRequest{origin: origin, s: s, held: held}, nil
}

// resolve builds the page the action is on, with its actions as declared,
// and finds the action there as a submit would (core 7.1): the same scope,
// subject, class and drop target checks. It also returns the action's
// declared form.
func (r actRequest) resolve(ctx context.Context, in Input) (Built, *halyard.Action, *actionForm, error) {
	ob, err := in.router.buildRaw(ctx, in.Config, r.origin)
	if err != nil {
		return Built{}, nil, nil, err
	}
	if ob.Page == nil {
		return Built{}, nil, nil, server.ErrNotFound
	}
	s := r.s
	if s.Subject == "" {
		s.Subject = ob.Page.Subject
	}
	a, refusal := server.Check(ob.Page, &s)
	if refusal != nil {
		return Built{}, nil, nil, server.ErrNotFound
	}
	f, ok := actionFormOf(a)
	if !ok || len(f.inputs) == 0 {
		return Built{}, nil, nil, server.ErrNotFound
	}
	return ob, a, f, nil
}

// actFormID is the form of the action form page.
const actFormID = "form"

// buildActForm builds the action form page: the form an action of another
// page needs, opened as a task (core 6.5) by an open action or by a
// needs_input refusal (core 7.2). Its submit performs the action on that
// page with the values, and dismisses the task once stored.
func buildActForm(ctx context.Context, in Input) (Built, error) {
	req, err := parseAct(ctx, in)
	if err != nil {
		return Built{}, err
	}
	ob, a, f, err := req.resolve(ctx, in)
	if err != nil {
		return Built{}, err
	}
	subject := subjectBlock(ob.Page, cmp.Or(req.s.Subject, ob.Page.Subject))
	inputs := slices.Clone(f.inputs)
	var v map[string]string
	var lead []halyard.Block
	if subject != nil {
		for i := range inputs {
			if cur, ok := subject.Props[inputs[i].FromProp].(string); ok && inputs[i].FromProp != "" && inputs[i].Value == nil {
				inputs[i].Value = cur
			}
		}
		for i := range inputs {
			if v, ok := req.held[inputs[i].Name]; ok && inputs[i].Value == nil {
				inputs[i].Value = v
			}
		}
		if req.s.Field != "" && len(inputs) == 1 && inputs[0].Value == nil {
			if cur, ok := fieldValue(subject.Props, req.s.Field); ok {
				inputs[0].Value = cur
			}
		}
		for _, field := range a.Touches {
			if tok, ok := subject.V[field]; ok {
				if v == nil {
					v = map[string]string{}
				}
				v[field] = tok
			}
		}
	}
	// The introduction carries the action's help; without it, it would
	// only repeat the title.
	if a.Help != "" {
		head := a.Label
		if subject != nil {
			head = subject.Label
		}
		lead = append(lead, introBlock(head, a.Help))
	}
	blocks, markup := formBlocks(actFormID, a.Label, v, lead, inputs)
	label := a.Label
	if f.edit {
		label = T(ctx, "Save")
	}
	submit := halyard.Action{ID: a.ID, Kind: halyard.KindSubmit, Label: label, Weight: "main", Key: "Enter",
		Form:    actFormID,
		Scope:   halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: actFormID}},
		Touches: a.Touches, Confirm: a.Confirm}
	if a.Weight == "danger" {
		submit.Weight = "danger"
	}
	p := &halyard.Page{Title: a.Label, Blocks: blocks, Markup: markup, Actions: []halyard.Action{submit}}
	perform := func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		ob, a, _, err := req.resolve(ctx, in)
		if err != nil {
			return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
				Detail: T(ctx, "This action is not available.")}), nil
		}
		if ob.Submit == nil {
			return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
				Detail: T(ctx, "This action is not available.")}), nil
		}
		s2 := req.s
		if s2.Subject == "" && len(s2.Subjects) == 0 {
			s2.Subject = ob.Page.Subject
		}
		s2.Values, s2.Preconditions = s.Values, s.Preconditions
		if s2.Values == nil {
			s2.Values = map[string]any{}
		}
		if req.held != nil && s2.Values["quote"] == req.held["quote"] {
			// The text around the passage tells repeats apart; it holds only
			// while the user keeps the passage as selected.
			s2.Values = maps.Clone(s2.Values)
			for _, k := range []string{"prefix", "suffix"} {
				if _, sent := s2.Values[k]; !sent {
					s2.Values[k] = req.held[k]
				}
			}
		}
		o, err := ob.Submit(ctx, a, &s2)
		if err != nil || o == nil {
			return o, err
		}
		o.Frame = nil
		formSubjects(o, s2.Subject, s.Subject)
		if o.Outcome == halyard.Stored {
			o.Dismiss = true
		}
		return o, nil
	}
	return Built{Page: p, Submit: perform}, nil
}

// subjectBlock is block id of p; nil for none.
func subjectBlock(p *halyard.Page, id string) *halyard.Block {
	if id == "" {
		return nil
	}
	for i := range p.Blocks {
		if p.Blocks[i].ID == id {
			return &p.Blocks[i]
		}
	}
	return nil
}

// introBlock is the block that opens an action form: what it acts on and
// the action's help.
func introBlock(label, text string) halyard.Block {
	p := entryPage("", "intro", label, text, nil)
	return p.Blocks[0]
}

// fieldValue is the value of field in a block's field lists: its raw
// value, else its display value.
func fieldValue(props map[string]any, field string) (string, bool) {
	for _, v := range props {
		list, ok := v.([]any)
		if !ok {
			continue
		}
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok || m["field"] != field {
				continue
			}
			if raw, _ := m["raw"].(string); raw != "" {
				return raw, true
			}
			if val, _ := m["value"].(string); val != "" {
				return val, true
			}
			return "", false
		}
	}
	return "", false
}
