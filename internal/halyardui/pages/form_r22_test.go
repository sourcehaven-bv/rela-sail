package pages

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// keepConfig is the test config with new_ticket's points field and affects
// relation marked keep_on_add_another.
func keepConfig() *v1.Config {
	cfg := testConfig()
	nf := cfg.Forms["new_ticket"]
	nf.Fields[2].KeepOnAddAnother = true
	nf.Relations[0].KeepOnAddAnother = true
	cfg.Forms["new_ticket"] = nf
	return cfg
}

// TestForm_CreateAnother pins "Create and add another": a second action of
// the create form that stores the item, then opens a fresh form in place
// of this one with the context of the query and the kept values.
func TestForm_CreateAnother(t *testing.T) {
	f := newFakeAPI()
	var created map[string]any
	var warnings []v1.Warning
	f.handlers["POST /api/v1/tickets"] = func(q url.Values, body map[string]any) (any, error) {
		if q.Get("dry_run") == "" {
			created = body
			return v1.Entity{ID: "TKT-9", Warnings: warnings}, nil
		}
		return v1.Entity{ID: "TKT-9"}, nil
	}
	ctx := WithLang(WithPrincipal(context.Background(), "user:ann"), LangNL)
	path := "/form/new_ticket?set_title=Hi"
	b := formBuild(t, f, keepConfig(), ctx, path)
	a := actionByID(b.Page, saveAnother)
	if a == nil || a.Kind != halyard.KindSubmit || a.Label != "Aanmaken en nog een toevoegen" || a.Weight != "" ||
		a.Scope.Level != halyard.LevelMarkup || a.Scope.Target.ID != formID("save") {

		t.Fatalf("create another = %+v", a)
	}
	// It is an action of the same form, after the main one.
	if i, j := slices.IndexFunc(b.Page.Actions, func(x halyard.Action) bool { return x.ID == "save" }),
		slices.IndexFunc(b.Page.Actions, func(x halyard.Action) bool { return x.ID == saveAnother }); i < 0 || j < i {
		t.Errorf("action order = %d, %d", i, j)
	}
	if names := inputNames(inputsOf(b.Page, a)); !slices.Contains(names, "p:title") || !slices.Contains(names, "r+:affects") {
		t.Errorf("create another inputs = %v", names)
	}
	values := map[string]any{"p:title": "One", "p:points": 5.0, "r+:affects": "concept:c1", "r:parent": "ticket:TKT-0"}
	out := submit(t, ctx, b, halyard.Submit{Action: saveAnother, Subject: formID("save"), Values: values})
	if out.Outcome != halyard.Stored || out.Dismiss || out.Focus != "" || out.Intent != "replace" ||
		json0(created["properties"]) != `{"points":5,"status":"open","title":"One"}` {

		t.Fatalf("create another = %+v %v", out, created)
	}
	if len(out.Warnings) != 0 {
		t.Errorf("notice = %+v", out.Warnings)
	}
	to, err := ParseTarget(out.To)
	if err != nil || formPath(to) != "/form/new_ticket" || to.Query.Get("set_title") != "Hi" ||
		!slices.Equal(to.Query[relPrefillKey], []string{"affects|out|concept:c1"}) || to.Query.Get(keepKey) == "" {

		t.Fatalf("next form = %q", out.To)
	}
	// The fresh form has the kept values and the query's context; the
	// rest starts over.
	next := formAct(formBuild(t, f, keepConfig(), ctx, out.To), "save")
	if in := input(next, "p:points"); in == nil || in.Value != 5.0 {
		t.Errorf("kept points = %+v", in)
	}
	if in := input(next, "p:title"); in == nil || in.Value != "Hi" {
		t.Errorf("title = %+v, want the query's preset", in)
	}
	if in := input(next, "r:affects"); in == nil || len(in.Choices) != 1 || in.Choices[0].Value != "concept:c1" {
		t.Errorf("kept relation = %+v", in)
	}
	if in := input(next, "r:parent"); in == nil || in.Value != nil {
		t.Errorf("parent = %+v, want not kept", in)
	}
	// The kept values belong to the user who saved them.
	eve := WithPrincipal(context.Background(), "user:eve")
	if in := input(formAct(formBuild(t, f, keepConfig(), eve, out.To), "save"), "p:points"); in.Value != nil {
		t.Errorf("another user's form = %+v", in.Value)
	}
	// Without kept fields the next form has no keep token, and a query
	// link is not added twice. Keep warnings supplied by rela.
	warnings = []v1.Warning{{Code: "info", Detail: "Review the imported fields."}}
	b = formBuild(t, f, testConfig(), ctx, "/form/new_ticket?rel=affects|out|concept:c1")
	out = submit(t, ctx, b, halyard.Submit{Action: saveAnother, Subject: formID("save"), Values: values})
	if to, _ := ParseTarget(out.To); out.Outcome != halyard.Stored || to.Query.Has(keepKey) ||
		len(to.Query[relPrefillKey]) != 1 || len(out.Warnings) != 1 || out.Warnings[0].Detail != warnings[0].Detail {

		t.Errorf("create another without kept fields = %+v", out)
	}
	// A refused create stays on the form.
	values["r:parent"] = "concept:c1"
	if out := submit(t, ctx, b, halyard.Submit{Action: saveAnother, Subject: formID("save"), Values: values}); out.Outcome != halyard.Refused || out.To != "" {
		t.Errorf("refused create another = %+v", out)
	}
}

// TestForm_CreateAnotherNotOffered pins that edit forms, duplicates and
// quick entry, whose save already opens the next form, have no "Create and
// add another", and that the action is refused there.
func TestForm_CreateAnotherNotOffered(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/tickets/TKT-1/relations"] = func(url.Values, map[string]any) (any, error) {
		return map[string][]relTarget{}, nil
	}
	ctx := context.Background()
	cfg := testConfig()
	cfg.App.QuickEntry = &v1.QuickEntry{Form: "new_ticket"}
	for _, path := range []string{"/form/edit_ticket/TKT-1", "/new/ticket?copy=TKT-1", "/quick"} {
		b := formBuild(t, f, cfg, ctx, path)
		if actionByID(b.Page, saveAnother) != nil {
			t.Errorf("%s offers create another", path)
		}
		out, err := b.Submit(ctx, &halyard.Action{ID: saveAnother}, &halyard.Submit{Action: saveAnother, Subject: formID("save"),
			Values: map[string]any{"p:title": "X"}})
		if err != nil || out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeUnknownAction {
			t.Errorf("%s: create another = %+v, %v", path, out, err)
		}
	}
}

// templateAPI is the fake API with a default template and a named one.
func templateAPI() *entityFakeAPI {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_templates/ticket"] = func(url.Values, map[string]any) (any, error) {
		return []template{
			{Name: "bug_report", Content: "## Steps", Properties: map[string]any{"points": 3.0}},
			{Name: "", Content: "Default body", Properties: map[string]any{"points": 1.0}},
		}, nil
	}
	return f
}

// TestForm_Templates pins the template choice of a create form, as the
// SPA's template select: a query form that reopens the form with the
// template and the query's context, and the default template when none is
// chosen.
func TestForm_Templates(t *testing.T) {
	f := templateAPI()
	ctx := WithLang(context.Background(), LangNL)
	b := formBuild(t, f, testConfig(), ctx, "/form/new_ticket")
	save := formAct(b, "save")
	if in := input(save, inContent); in.Value != "Default body" {
		t.Errorf("default template body = %+v", in.Value)
	}
	if in := input(save, "p:points"); in.Value != 1.0 {
		t.Errorf("default template points = %+v", in.Value)
	}
	a := actionByID(b.Page, "template")
	if a == nil || !isQueryForm(b.Page, a) || a.Label != "Sjabloon gebruiken" || a.Intent != "replace" || a.To != "/form/new_ticket" {
		t.Fatalf("template choice = %+v", a)
	}
	ins := inputsOf(b.Page, a)
	if len(ins) != 1 || ins[0].Name != "template" || ins[0].Type != "choice" || ins[0].Label != "Sjabloon" || ins[0].Value != "" {
		t.Fatalf("template input = %+v", ins)
	}
	var labels []string
	for _, c := range ins[0].Choices {
		labels = append(labels, c.Value+"="+c.Label)
	}
	if !slices.Equal(labels, []string{"bug_report=Bug Report", "=Standaard"}) {
		t.Errorf("template choices = %v", labels)
	}
	// A chosen template: the query keeps the context, not the template
	// itself or the values kept by "Create and add another".
	c := formBuild(t, f, testConfig(), ctx, "/form/new_ticket?template=bug_report&set_title=Hi&keep=k1")
	if in := input(formAct(c, "save"), inContent); in.Value != "## Steps" {
		t.Errorf("chosen template body = %+v", in.Value)
	}
	ca := actionByID(c.Page, "template")
	if ca == nil || ca.To != "/form/new_ticket?set_title=Hi" || inputsOf(c.Page, ca)[0].Value != "bug_report" {
		t.Errorf("chosen template choice = %+v", ca)
	}
	// An unknown template applies none.
	u := formBuild(t, f, testConfig(), ctx, "/form/new_ticket?template=nope")
	if in := input(formAct(u, "save"), inContent); in.Value != "" {
		t.Errorf("unknown template body = %+v", in.Value)
	}
	if in := inputsOf(u.Page, actionByID(u.Page, "template")); in[0].Value != "" {
		t.Errorf("unknown template choice = %+v", in[0].Value)
	}
	// One template, an edit form and a duplicate offer no choice; a
	// duplicate's values win over the default template.
	one := newFakeAPI()
	one.handlers["GET /api/v1/_templates/ticket"] = func(url.Values, map[string]any) (any, error) {
		return []template{{Name: "only", Content: "Only"}}, nil
	}
	if p := formBuild(t, one, testConfig(), ctx, "/form/new_ticket").Page; actionByID(p, "template") != nil {
		t.Errorf("one template offers a choice")
	}
	if p := formBuild(t, f, testConfig(), ctx, "/form/edit_ticket/TKT-1").Page; actionByID(p, "template") != nil {
		t.Errorf("edit form offers a template choice")
	}
	d := formBuild(t, f, testConfig(), ctx, "/new/ticket?copy=TKT-1")
	if actionByID(d.Page, "template") != nil {
		t.Errorf("duplicate offers a template choice")
	}
	if in := input(formAct(d, "save"), "p:title"); in.Value != "One" {
		t.Errorf("duplicate title = %+v", in.Value)
	}
	if in := input(formAct(d, "save"), inContent); in.Value == "Default body" {
		t.Errorf("duplicate body = %+v, want the source's", in.Value)
	}
}

// TestForm_TemplateBodyWithoutBodyInput pins that a create form without the
// body input still saves the template's body, as the SPA does.
func TestForm_TemplateBodyWithoutBodyInput(t *testing.T) {
	f := templateAPI()
	var created map[string]any
	f.handlers["POST /api/v1/tickets"] = func(q url.Values, body map[string]any) (any, error) {
		if q.Get("dry_run") == "" {
			created = body
		}
		return v1.Entity{ID: "TKT-9"}, nil
	}
	ctx := context.Background()
	b := formBuild(t, f, testConfig(), ctx, "/form/wizard")
	if input(formAct(b, "save"), inContent) != nil {
		t.Fatalf("wizard has a body input")
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{"p:title": "W"}})
	if out.Outcome != halyard.Stored || created["content"] != "Default body" {
		t.Errorf("create = %+v %v", out, created)
	}
}

// TestForm_WizardStepText pins that each wizard step is a section headed by
// its title that opens with the step's description, and that the page's
// introduction holds only the form's description.
func TestForm_WizardStepText(t *testing.T) {
	cfg := testConfig()
	w := cfg.Forms["wizard"]
	w.Description = "Two steps."
	w.Steps[0].Description = "Name it."
	cfg.Forms["wizard"] = w
	p := formBuild(t, newFakeAPI(), cfg, context.Background(), "/form/wizard").Page
	var steps []string
	for _, m := range p.Markup {
		if m.Parent == formID("save") {
			steps = append(steps, m.Label+":"+m.Start)
		}
	}
	text := formID("save") + ":step:1:text"
	if !slices.Equal(steps, []string{"One:" + text, "Two:form:save:p:points"}) {
		t.Fatalf("wizard steps = %v", steps)
	}
	if b := block(p, text); b == nil || b.Props["text"] != "Name it." {
		t.Errorf("step text = %+v", b)
	}
	if b := block(p, formBlock); b == nil || !strings.Contains(b.Props["text"].(string), "Two steps.") ||
		strings.Contains(b.Props["text"].(string), "Name it.") {

		t.Errorf("introduction = %+v", b)
	}
}
