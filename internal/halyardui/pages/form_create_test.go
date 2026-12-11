package pages

import (
	"context"
	"net/url"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// TestForm_CreateFromRelation pins core 6.5.2 on rela's forms: a relation
// input offers a create entry per target type rela's sidebar lets the user
// create inline, the create form prefills its title from q, and its stored
// outcome names the new item as the choice.
func TestForm_CreateFromRelation(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_sidebar"] = func(url.Values, map[string]any) (any, error) {
		return v1.SidebarResponse{InlineCreate: map[string]string{"ticket": "new_ticket"}}, nil
	}
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := formBuild(t, f, testConfig(), ctx, "/form/new_ticket?q=Login+fails")
	save := formAct(b, "save")
	parent := input(save, "r:parent")
	if parent == nil || len(parent.Create) != 1 || parent.Create[0].Label != "New ticket" ||
		parent.Create[0].To != "/form/new_ticket" {

		t.Fatalf("single relation create = %+v", parent)
	}
	if in := input(save, "r+:affects"); in == nil || len(in.Create) != 0 {
		t.Errorf("create offered for a type without inline create: %+v", in)
	}
	if in := input(save, "p:title"); in == nil || in.Value != "Login fails" {
		t.Errorf("title from q = %+v", in)
	}
	f.handlers["POST /api/v1/tickets"] = func(q url.Values, _ map[string]any) (any, error) {
		return v1.Entity{ID: "TKT-9", Title: "Login fails"}, nil
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"),
		Values: map[string]any{"p:title": "Login fails"}})
	if out.Outcome != halyard.Stored || out.Choice == nil || out.Choice.Value != "ticket:TKT-9" ||
		out.Choice.Label != "Login fails" {

		t.Errorf("create outcome = %+v, want the new ticket as the choice", out)
	}
}

// TestForm_NoSidebarNoCreate pins that a relation input offers no create
// entry when rela's sidebar cannot be read.
func TestForm_NoSidebarNoCreate(t *testing.T) {
	b := formBuild(t, newFakeAPI(), testConfig(), context.Background(), "/form/new_ticket")
	if in := input(formAct(b, "save"), "r:parent"); in == nil || len(in.Create) != 0 {
		t.Errorf("relation input = %+v", in)
	}
}
