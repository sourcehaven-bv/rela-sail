package pages

import (
	"context"
	"net/url"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// TestSpaceScopedFormPaths checks that the choice sources of the inputs on
// an entity page in a space keep the space: the client asks the page
// endpoint for them, and /pick outside the space is not found there.
func TestSpaceScopedFormPaths(t *testing.T) {
	f := r9API()
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := entityBuild(t, f, testConfig(), ctx, "/s/team/entity/ticket/TKT-1")
	if link := formAct(b, "link:tab:affects"); link == nil || input(link, "target").Source != "/s/team/pick/concept" {
		t.Fatalf("link = %+v", link)
	}
	n := 0
	edit := taskForm(t, f, testConfig(), ctx, b, "edit")
	for _, a := range []*halyard.Action{formAct(b, "link:tab:affects"), formAct(edit, "save")} {
		for _, in := range formInputs(a) {
			if in.Source == "" {
				continue
			}
			n++
			if !strings.HasPrefix(in.Source, "/s/team/pick/") {
				t.Errorf("action %s input %s: source %q leaves the space", a.ID, in.Name, in.Source)
			}
		}
	}
	if n < 2 {
		t.Errorf("only %d choice sources; the forms lost their relation inputs", n)
	}
	// The source is a page of the same space.
	tg, err := ParseTarget(input(formAct(b, "link:tab:affects"), "target").Source)
	if err != nil || tg.Space != "team" || tg.Segs[0] != "pick" {
		t.Errorf("source target = %+v, %v", tg, err)
	}
}

// TestCreateOutcomeFromEntityPage checks where a create from an entity page
// goes: a duplicate opens the copy in the same space, a create from the
// Create menu stays and selects the new row, naming it.
func TestCreateOutcomeFromEntityPage(t *testing.T) {
	f := r9API()
	f.handlers["POST /api/v1/tickets"] = func(url.Values, map[string]any) (any, error) {
		return v1.Entity{ID: "TKT-9", EntityLinks: v1.EntityLinks{Self: "/api/v1/tickets/TKT-9@draft"}}, nil
	}
	f.handlers["POST /api/v1/concepts"] = func(url.Values, map[string]any) (any, error) { return v1.Entity{ID: "c9"}, nil }
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := entityBuild(t, f, testConfig(), ctx, "/s/team/entity/ticket/TKT-1")

	dup := taskForm(t, f, testConfig(), ctx, b, "duplicate")
	out := submit(t, ctx, dup, halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{"p:title": "Copy"}})
	if out.Outcome != halyard.Stored || !out.Dismiss || out.To != "/s/team/entity/ticket/TKT-9@draft" ||
		out.Intent != "replace" || out.Focus != "" || out.Choice != nil {
		t.Fatalf("duplicate = %+v", out)
	}
	if len(out.Warnings) != 1 || out.Warnings[0].Detail != "Created TKT-9." {
		t.Errorf("duplicate notice = %+v", out.Warnings)
	}

	var create string
	for _, a := range b.Page.Actions {
		if strings.HasPrefix(a.ID, "create:concept") {
			create = a.ID
		}
	}
	if create == "" {
		t.Fatal("no Create menu entry")
	}
	cr := taskForm(t, f, testConfig(), ctx, b, create)
	out = submit(t, ctx, cr, halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{"p:title": "New"}})
	if out.Outcome != halyard.Stored || !out.Dismiss || out.To != "" || out.Focus != "c9" || len(out.Warnings) != 1 {
		t.Errorf("create menu = %+v", out)
	}
}

// TestCreateOutcomeFromList keeps a list's create in place: it selects the
// new row and says nothing more.
func TestCreateOutcomeFromList(t *testing.T) {
	f := newFakeAPI()
	f.handlers["POST /api/v1/tickets"] = func(url.Values, map[string]any) (any, error) { return v1.Entity{ID: "TKT-9"}, nil }
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := formBuild(t, f, testConfig(), ctx, "/s/team/form/new_ticket")
	out := submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{"p:title": "New"}})
	if out.Outcome != halyard.Stored || out.To != "" || out.Focus != "TKT-9" || len(out.Warnings) != 0 {
		t.Errorf("create = %+v", out)
	}
}

// TestChangeOpsInDutch checks that every audit op the Changes section names
// has Dutch text.
func TestChangeOpsInDutch(t *testing.T) {
	for op, en := range changeOps {
		if _, ok := nl[en]; !ok {
			t.Errorf("%s: no Dutch text for %q", op, en)
		}
	}
	nlCtx := WithLang(context.Background(), LangNL)
	if got := changeOp(nlCtx, "update-entity"); got != "Gewijzigd" {
		t.Errorf("update-entity = %q", got)
	}
}
