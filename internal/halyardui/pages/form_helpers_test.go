package pages

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// inputsOf are the inputs a asks for on p: its declared form on a page
// built without the router, else the input blocks of the form it is
// scoped to on a page the router built. Values read back as strings, or
// a list of strings for multichoice.
func inputsOf(p *halyard.Page, a *halyard.Action) []formInput {
	if in := formInputs(a); in != nil {
		return in
	}
	if a == nil || a.Scope.Level != halyard.LevelMarkup || a.Scope.Target == nil {
		return nil
	}
	r, err := action.NewResolver(p)
	if err != nil {
		return nil
	}
	fis, ok := r.Form(a.Scope.Target.ID)
	if !ok {
		return nil
	}
	out := make([]formInput, len(fis))
	for i, fi := range fis {
		in := fi.In
		out[i] = formInput{Name: in.Name, Label: fi.Block.Label, Type: in.Input, Required: in.Required,
			Readonly: in.Readonly, Value: in.Value, Choices: in.Choices, Help: in.Help, Source: in.Source,
			Format: in.Format, Pattern: in.Pattern, MinLength: int(in.MinLength), MaxLength: int(in.MaxLength)}
		if in.Input == action.InputMultichoice {
			out[i].Value = in.Values
		}
	}
	return out
}

// declared are the inputs action id of b declared, before the router
// placed its form; nil for none.
func declared(b Built, id string) []formInput {
	if d, ok := b.declared[id]; ok {
		return formInputs(&d)
	}
	if a := actionByID(b.Page, id); a != nil {
		return formInputs(a)
	}
	return nil
}

// formAct is action id of b with the form it declared, before the router
// placed it; nil for no such action.
func formAct(b Built, id string) *halyard.Action {
	a := actionByID(b.Page, id)
	if a == nil {
		return nil
	}
	if d, ok := b.declared[id]; ok {
		return &d
	}
	return a
}

// isQueryForm reports whether a is a query form on p (core 6.5.1).
func isQueryForm(p *halyard.Page, a *halyard.Action) bool {
	if a == nil || a.Kind != halyard.KindOpen {
		return false
	}
	if formInputs(a) != nil {
		return true
	}
	r, err := action.NewResolver(p)
	return err == nil && action.IsQueryForm(a) && slices.ContainsFunc(r.FormActions(a.Form),
		func(f *halyard.Action) bool { return f.ID == a.ID })
}

// actForm builds the action form page an open action a opens, with {id}
// filled by subject, through router.
func actForm(t *testing.T, ctx context.Context, router *Router, cfg *v1.Config, a *halyard.Action, subject string) Built {
	t.Helper()
	if a == nil || a.Kind != halyard.KindOpen || !strings.Contains(a.To, "/"+actRoute+"?") {
		t.Fatalf("action = %+v, want an open action to the action form page", a)
	}
	tg, err := ParseTarget(strings.ReplaceAll(a.To, "{id}", url.QueryEscape(subject)))
	if err != nil {
		t.Fatal(err)
	}
	b, err := router.Build(ctx, cfg, tg)
	if err != nil {
		t.Fatalf("action form %s: %v", a.To, err)
	}
	return b
}

// formAction is the submit action of a built action form page.
func formAction(t *testing.T, b Built) *halyard.Action {
	t.Helper()
	for i := range b.Page.Actions {
		if a := &b.Page.Actions[i]; a.Kind == halyard.KindSubmit && a.Scope.Level == halyard.LevelMarkup {
			return a
		}
	}
	t.Fatalf("form page actions = %+v, want a form submit", b.Page.Actions)
	return nil
}

// inputNames are the names of inputs.
func inputNames(inputs []formInput) []string {
	out := make([]string, len(inputs))
	for i, in := range inputs {
		out[i] = in.Name
	}
	return out
}

// submitBuilt performs s on b as [Submit] does. An action whose form the
// router moved to the action form page is performed as declared, as that
// page does.
func submitBuilt(ctx context.Context, b Built, s *halyard.Submit) (*halyard.Outcome, error) {
	if d, ok := b.declared[s.Action]; ok && d.Kind == halyard.KindSubmit {
		if a := actionByID(b.Page, s.Action); a != nil && a.Kind == halyard.KindOpen {
			return b.Submit(ctx, &d, s)
		}
	}
	return Submit(ctx, b, s)
}

// taskForm builds the form page open action id of b opens as a task.
func taskForm(t *testing.T, f *entityFakeAPI, cfg *v1.Config, ctx context.Context, b Built, id string) Built {
	t.Helper()
	a := actionByID(b.Page, id)
	if a == nil || a.Kind != halyard.KindOpen || a.Intent != "task" {
		t.Fatalf("action %s = %+v, want an open action as a task", id, a)
	}
	return formBuild(t, f, cfg, ctx, a.To)
}

// pageForms are the ids of p's page forms (root form markup) and of the
// blocks and markup inside them.
func pageForms(p *halyard.Page) (blocks, markup map[string]bool) {
	blocks, markup = map[string]bool{}, map[string]bool{}
	pos := map[string]int{}
	for i, b := range p.Blocks {
		pos[b.ID] = i
	}
	for _, m := range p.Markup {
		if m.Kind != baseline.TypeFormV1 || m.Parent != "" {
			continue
		}
		markup[m.ID] = true
		if m.Start != "" {
			for i := pos[m.Start]; i <= pos[m.End] && i < len(p.Blocks); i++ {
				blocks[p.Blocks[i].ID] = true
			}
		}
	}
	for _, m := range p.Markup {
		if markup[m.Parent] {
			markup[m.ID] = true
		}
	}
	return blocks, markup
}

// contentBlocks are p's blocks outside its page forms.
func contentBlocks(p *halyard.Page) []halyard.Block {
	in, _ := pageForms(p)
	out := []halyard.Block{}
	for _, b := range p.Blocks {
		if !in[b.ID] {
			out = append(out, b)
		}
	}
	return out
}

// contentMarkup are p's markup outside its page forms.
func contentMarkup(p *halyard.Page) []halyard.Markup {
	_, in := pageForms(p)
	out := []halyard.Markup{}
	for _, m := range p.Markup {
		if !in[m.ID] {
			out = append(out, m)
		}
	}
	return out
}
