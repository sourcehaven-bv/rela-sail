package pages

import (
	"net/url"
	"testing"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	"github.com/sourcehaven-bv/halyard/go/domain/page"
)

func TestCardDisplay(t *testing.T) {
	schema := groupSchema()
	style := sailconf.BoardStyle{HideCardIDs: true, CardFooter: []string{"comments", "due"}}
	in := Input{Sail: &sailconf.Config{Boards: map[string]sailconf.BoardStyle{"b": style}}}
	b := boardDef{id: "b", listDef: listDef{schema: schema, def: schema.Entities["ticket"], typ: "ticket"}}
	b.board.CardFields = []uiconf.KanbanCardField{{Property: "due"}, {Property: "status"}, {Comments: true}}
	kb := boardBuild{in: in, b: &b}
	row := ticketRow("T-1", "open", false)
	row.Properties["due"] = "2026-03-04"
	row.CommentCount = new(3)
	card := kb.cardContent(&row, newValuesIn(schema, in))
	if card.Key != "" || len(card.Fields) != 3 || card.Fields[0].Field != "status" || card.Fields[1].Field != "comments" || card.Fields[2].Field != "due" || len(card.Looks) < 2 {
		t.Fatalf("%+v", card)
	}
	row.CommentCount = new(0)
	if got := kb.cardContent(&row, newValuesIn(schema, in)); len(got.Fields) != 2 {
		t.Fatalf("%+v", got)
	}
	if footerOrder(b.board.CardFields, []string{"missing"}) != nil {
		t.Fatal("did not fall back")
	}
}

func TestParentAndTaskSections(t *testing.T) {
	api := newFakeAPI()
	api.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		v := testView(testEntity())
		v.Sections[2].Source = "parents"
		create := v1.ViewSectionCreate{Relation: "parent", LinkAs: "from", Targets: []v1.ViewSectionCreateTarget{{EntityType: "ticket", FormID: "new_ticket"}, {EntityType: "concept"}}}
		v.Create = []v1.ViewSectionCreate{create}
		v.Sections = append(v.Sections, v1.ViewSection{SectionID: "children", Heading: "Children", Display: "table", Source: "children", Create: &create,
			Columns: []v1.ViewColumn{{Property: "status"}, {Property: "title"}},
			Rows:    []v1.ViewRow{{EntityID: "T-2", EntityType: "ticket", Cells: []v1.ViewCell{{Values: []string{"done"}}, {Values: []string{"Test it"}}}}}})
		return v, nil
	}
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{Types: map[string]sailconf.TypeStyle{"ticket": {ParentLine: "parents", TaskSections: map[string]sailconf.TaskSection{"children": {Status: "status", Done: []string{"done"}, AddOwnType: true, AddLabel: "Add child"}}}}}
	})
	tg, _ := ParseTarget("/entity/ticket/TKT-1")
	b, err := r.Build(t.Context(), testConfig(), tg)
	if err != nil {
		t.Fatal(err)
	}
	p := b.Page
	if err := page.Validate(p); err != nil {
		t.Fatal(err)
	}
	if ok, code := vocab.CheckLens(p); !ok {
		t.Fatal(code)
	}
	if p.Blocks[1].Label != "Concept one" || p.Blocks[2].ID != entityBlock {
		t.Fatalf("parent order: %+v", p.Blocks[:3])
	}
	if a := actionByID(p, "tab:children:create:ticket:new_ticket"); a == nil || a.Label != "Add child" || actionByID(p, "create:concept:") != nil {
		t.Fatalf("%+v", p.Actions)
	}
	if child := block(p, "r:children:T-2"); child == nil || child.Label != "Test it" || vocab.DecorTone(child.Decor) != vocab.ToneSuccess {
		t.Fatalf("%+v", child)
	}
}

func TestIncomingRelationFieldRights(t *testing.T) {
	for _, allow := range []bool{false, true} {
		api := newFakeAPI()
		api.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
			v := testView(testEntity())
			v.Sections[0].Fields = []v1.SectionField{{Relation: "parent", Label: "Children", Direction: "incoming", Creatable: &allow, Removable: &allow, Targets: []v1.SectionFieldTarget{{ID: "T-2", Title: "Check"}}}}
			return v, nil
		}
		b := entityBuild(t, api, testConfig(), t.Context(), "/entity/ticket/TKT-1")
		if ok, code := vocab.CheckLens(b.Page); !ok {
			t.Fatal(code)
		}
		if (actionByID(b.Page, "link:rel:s0:0") != nil) != allow || (actionByID(b.Page, "unlink") != nil) != allow {
			t.Fatalf("allow=%v", allow)
		}
		if block(b.Page, "rel:s0:0:T-2") == nil {
			t.Fatal("missing incoming peer")
		}
	}
}

func TestQuickEntryPaletteRequiresOfferedForm(t *testing.T) {
	cfg := testConfig()
	cfg.App.QuickEntry = &v1.QuickEntry{Form: "new_ticket"}
	in := Input{Config: cfg}
	side := &v1.SidebarResponse{Create: []v1.SidebarCreate{{Type: "ticket", Form: "other"}}}
	if got := createFromSidebar(t.Context(), in, side); len(got) != 1 {
		t.Fatal(got)
	}
	side.Create[0].Form = "new_ticket"
	got := createFromSidebar(t.Context(), in, side)
	if len(got) != 2 || got[1].Key != "q" || got[1].To != "/quick" {
		t.Fatal(got)
	}
}

func TestListedGroupsAndSelection(t *testing.T) {
	cfg := groupedCfg(map[string]any{"property": "status", "max_rows": 100, "groups": []map[string]any{{"value": "doing"}}})
	rest := "/api/v1/tickets?filter%5Bstatus%5D%5Bin%5D=open%2Cdoing&include=%2A&list_id=t&per_page=100&sort=status%2Ctitle"
	api := &fakeAPI{schema: groupSchema(), gets: map[string]any{rest: listRead{ListResponse: v1.ListResponse{Data: []v1.Entity{ticketRow("T-1", "open", true)}}}}}
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{Lists: map[string]sailconf.ListStyle{"t": {ListedGroupsOnly: true, HideCheckboxes: true, AddLabel: "Add issue"}}}
	})
	target, _ := ParseTarget("/list/t?filter_status=open&filter_status=doing")
	b, err := r.Build(t.Context(), cfg, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.Validate(b.Page); err != nil {
		t.Fatal(err)
	}
	groups := contentMarkup(b.Page)
	if len(groups) != 2 || groups[0].ID != "value:doing" || groups[1].ID != "value:open" {
		t.Fatal(groups)
	}
	if act(b.Page, "delete") != nil || act(b.Page, "new:value:doing").Label != "Add issue" {
		t.Fatal(b.Page.Actions)
	}
}

func TestListReader(t *testing.T) {
	const path = "/api/v1/tickets?field_verdicts=flag&include_content=true&list_id=t&per_page=2&sort=-status"
	row := ticketRow("T-1", "doing", true)
	row.Content = "First\n\nsecond"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{path: v1.ListResponse{Data: []v1.Entity{row}}}}
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{ListLayout: "split", Lists: map[string]sailconf.ListStyle{"t": {Preview: "body", Badges: []string{"status"}}}}
	})
	target, _ := ParseTarget("/list/t?sort=-status")
	b, err := r.Build(t.Context(), listCfg(), target)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.Validate(b.Page); err != nil {
		t.Fatal(err)
	}
	rows := contentBlocks(b.Page)
	if len(rows) != 1 || rows[0].Props["text"] != "First second" || len(rows[0].Decor) == 0 || b.Page.Props["presentation"] == nil {
		t.Fatalf("missing list metadata: %+v", b.Page)
	}
}

func TestEmptyListCreation(t *testing.T) {
	const path = "/api/v1/tickets?field_verdicts=flag&list_id=t&per_page=2&sort=-status"
	r, err := New(&fakeAPI{schema: navSchema(), gets: map[string]any{path: v1.ListResponse{}}})
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{Creation: "inline", Lists: map[string]sailconf.ListStyle{"t": {AfterCreate: "open"}}}
	})
	target, _ := ParseTarget("/list/t?sort=-status")
	b, err := r.Build(t.Context(), listCfg(), target)
	if err != nil {
		t.Fatal(err)
	}
	if b.Page.Props["presentation"] == nil || actionByID(b.Page, "new").To != "/form/new_ticket?after_create=open" {
		t.Fatalf("missing first-record settings %+v", b.Page)
	}
}
