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

// r9API is the fake API with a linkable "affects" section, an attached
// file, a contextual create entry and a pile.
func r9API() *entityFakeAPI {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		e := testEntity()
		e.Attachments = &map[string][]v1.Attachment{"proof": {{ID: "a1", FileName: "scan.pdf", Size: 2048,
			Href: "/api/v1/tickets/TKT-1/_attachments/proof/scan.pdf"}}}
		v := testView(e)
		v.Sections[0].Fields = append(v.Sections[0].Fields, v1.SectionField{Property: "proof", Label: "Proof"})
		v.Sections[2].Source = "affects"
		v.Sections[2].Create = &v1.ViewSectionCreate{Relation: "affects", LinkAs: "to"}
		v.Create = []v1.ViewSectionCreate{{Relation: "affects", LinkAs: "to",
			Targets: []v1.ViewSectionCreateTarget{{EntityType: "concept", Label: "Concept"}}}}
		return v, nil
	}
	f.handlers["GET /api/v1/_sidebar"] = func(url.Values, map[string]any) (any, error) {
		return v1.SidebarResponse{Create: []v1.SidebarCreate{{Type: "concept"}}, PilesAvailable: true, HeaderButtons: v1.SidebarHeaderButtons{AddToPile: true}}, nil
	}
	f.handlers["GET /api/v1/_piles"] = func(url.Values, map[string]any) (any, error) {
		return v1.PileList{Piles: []v1.PileSummary{{ID: "p1", Name: "Read later"}}}, nil
	}
	for _, k := range []string{"POST /api/v1/tickets/TKT-1/relations/affects",
		"DELETE /api/v1/tickets/TKT-1/relations/affects/c1", "DELETE /api/v1/tickets/TKT-1/_attachments/proof/scan.pdf",
		"POST /api/v1/_piles/p1/items", "POST /api/v1/_piles"} {
		f.handlers[k] = func(url.Values, map[string]any) (any, error) { return nil, nil }
	}
	return f
}

func TestEntity_LinkAndUnlink(t *testing.T) {
	f := r9API()
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	row := block(b.Page, "r:affects:c1")
	if row == nil || row.Class != "u:concept" || !slices.Contains(b.Page.Classes["u:concept"].Actions, actUnlink) {
		t.Fatalf("row = %+v", row)
	}
	if actionByID(b.Page, "open:u:concept") == nil {
		t.Error("an unlinkable row lost its open action")
	}
	out := submit(t, ctx, b, halyard.Submit{Action: actUnlink, Subject: "r:affects:c1"})
	if out.Outcome != halyard.Stored || f.last("DELETE", "/api/v1/tickets/TKT-1/relations/affects/c1") == nil {
		t.Errorf("unlink = %+v", out)
	}
	link := formAct(b, "link:tab:affects")
	if link == nil || link.Scope.Level != halyard.LevelMarkup || input(link, "target").Source != "/pick/concept" {
		t.Fatalf("link = %+v", link)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: link.ID, Subject: "tab:affects",
		Values: map[string]any{"target": "concept:c2"}})
	c := f.last("POST", "/api/v1/tickets/TKT-1/relations/affects")
	if out.Outcome != halyard.Stored || c == nil || c.body["id"] != "c2" || c.body["direction"] != nil {
		t.Errorf("link = %+v %+v", out, c)
	}
	if actionByID(b.Page, "link:tab:blocks") != nil {
		t.Error("a section without a known relation offers link")
	}
}

func TestEntity_Attachments(t *testing.T) {
	f := r9API()
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	head := block(b.Page, "files:s0:proof")
	if head == nil || strings.Contains(json0(head.Props), "None") {
		t.Fatalf("files block = %+v", head)
	}
	file := block(b.Page, "file:proof:scan.pdf")
	if file == nil || file.Label != "scan.pdf" {
		t.Fatalf("file block = %+v", file)
	}
	var dl bool
	for _, a := range b.Page.Actions {
		dl = dl || (a.Kind == "halyard-components.download@1" && a.Scope.Target != nil && a.Scope.Target.ID == file.ID && strings.Contains(json0(a.Props), "/download/file/tickets/TKT-1/proof/scan.pdf"))
	}
	if !dl {
		t.Errorf("no download action: %+v", b.Page.Actions)
	}
	id, err := Upload(ctx, "new.txt", "", strings.NewReader("hello"), 5)
	if err != nil {
		t.Fatal(err)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "attach:proof", Subject: head.ID, Values: map[string]any{"file": id}})
	if out.Outcome != halyard.Stored || len(f.files) != 1 || !strings.HasPrefix(f.files[0], "PUT /api/v1/tickets/TKT-1/_attachments/proof file new.txt") {
		t.Errorf("attach = %+v %v", out, f.files)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "attach:proof", Subject: head.ID, Values: map[string]any{"file": id}})
	if out.Outcome != halyard.Refused {
		t.Errorf("reused upload = %+v", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: actDetach, Subject: file.ID})
	if out.Outcome != halyard.Stored || f.last("DELETE", "/api/v1/tickets/TKT-1/_attachments/proof/scan.pdf") == nil {
		t.Errorf("detach = %+v", out)
	}
}

func TestEntity_PileAndCreateMenu(t *testing.T) {
	f := r9API()
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	p := formAct(b, actPile)
	if p == nil || len(input(p, "pile").Choices) != 2 {
		t.Fatalf("pile = %+v", p)
	}
	// The action form page of an action that is not an edit keeps its verb.
	router, _ := New(f)
	pf := actForm(t, ctx, router, testConfig(), actionByID(b.Page, actPile), "")
	if a := formAction(t, pf); a.Label != "Add to pile" || pf.Page.Blocks[0].Type != "halyard.input@1" {
		t.Errorf("pile form = %+v, blocks %+v", a, pf.Page.Blocks)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: actPile, Subject: entityBlock, Values: map[string]any{"pile": "p1"}})
	if c := f.last("POST", "/api/v1/_piles/p1/items"); out.Outcome != halyard.Stored || c == nil {
		t.Errorf("add = %+v", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: actPile, Subject: entityBlock, Values: map[string]any{"pile": newPile}})
	if c := f.last("POST", "/api/v1/_piles"); out.Outcome != halyard.Stored || c == nil || c.body["name"] != "One" {
		t.Errorf("new pile = %+v %+v", out, c)
	}
	cr := taskForm(t, f, testConfig(), ctx, b, "create:concept:")
	if input(formAct(cr, "save"), "p:title") == nil {
		t.Fatalf("create = %+v", cr.Page)
	}
}

func TestForm_DuplicateKeepsRelations(t *testing.T) {
	f := r9API()
	f.handlers["GET /api/v1/tickets/TKT-1/relations"] = func(url.Values, map[string]any) (any, error) {
		return map[string][]relTarget{"affects": {{Type: "concept", ID: "c1", Direction: "outgoing"}}}, nil
	}
	f.handlers["GET /api/v1/concepts/c1"] = func(url.Values, map[string]any) (any, error) {
		return v1.Entity{ID: "c1", Title: "Concept one"}, nil
	}
	ctx := WithPrincipal(context.Background(), "user:ann")
	form := formBuild(t, f, testConfig(), ctx, "/form/new_ticket?copy=TKT-1")
	in := input(formAct(form, "save"), inRel+"affects")
	if in == nil || in.Type != "multichoice" || len(in.Choices) != 1 || in.Choices[0].Label != "Concept one" {
		t.Fatalf("kept input = %+v", in)
	}
	if title := input(formAct(form, "save"), "p:title"); title.Value != "One" {
		t.Errorf("title = %v", title.Value)
	}
}
