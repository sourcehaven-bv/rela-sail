package pages

import (
	"encoding/json"
	"net/url"
	"slices"
	"testing"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

const orderScope = "?scope_page=plan&scope_tab=cards&anchor=T-0"

func orderFixture(t *testing.T) (*v1.Schema, *v1.Config) {
	t.Helper()
	schema := navSchema()
	schema.Relations = map[string]v1.RelationType{"links": {Orderable: &v1.RelationOrderable{Incoming: true, Outgoing: true}}}
	cfg := listCfg()
	if err := json.Unmarshal([]byte(`{"pages":{"plan":{"entity_type":"ticket","tabs":[{"id":"cards","scope":{"relation":"links","direction":"outgoing"}}]}}}`), cfg); err != nil {
		t.Fatal(err)
	}
	return schema, cfg
}

func TestRelationOrderList(t *testing.T) {
	meta := &v1.RelationOrder{Anchor: "T-0", AnchorType: "ticket", Relation: "links", Movable: true, Direction: "incoming", Addresses: map[string]string{"T-1": "T-1@draft", "T-2": "T-2@live"}}
	schema, cfg := orderFixture(t)
	rest := "/api/v1/tickets?anchor=T-0&field_verdicts=flag&list_id=t&per_page=2&scope_page=plan&scope_tab=cards"
	api := &fakeAPI{schema: schema, gets: map[string]any{rest: v1.ListResponse{Meta: v1.ListMeta{RelationOrder: meta}, Data: []v1.Entity{ticketRow("T-1", "open", false), ticketRow("T-2", "open", false)}}}}
	b := build(t, api, cfg, "/list/t"+orderScope)
	out := submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-2", Target: "rows", Values: map[string]any{"before": "T-1"}})
	if out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0] != (write{"PATCH", "/api/v1/tickets/T-0/relations/links/T-2@live", `{"direction":"incoming","position":{"before":"T-1@draft"}}`}) {
		t.Fatal(out, api.writes)
	}
	out = submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-1", Target: "rows", Values: map[string]any{"before": "hidden"}})
	if out.Outcome != halyard.Refused || len(api.writes) != 1 {
		t.Fatal(out, api.writes)
	}
	meta.Movable = false
	if act(build(t, api, cfg, "/list/t"+orderScope).Page, "move") != nil {
		t.Fatal("read-only order has a drop action")
	}
}

func TestRelationOrderBoard(t *testing.T) {
	meta := &v1.RelationOrder{Anchor: "T-0", AnchorType: "ticket", Relation: "links", Movable: true}
	schema, cfg := orderFixture(t)
	rest := "/api/v1/tickets?anchor=T-0&field_verdicts=status&group_by=status&kanban_id=b&per_group=25&scope_page=plan&scope_tab=cards"
	api := &fakeAPI{schema: schema, gets: map[string]any{rest: v1.ListResponse{Meta: v1.ListMeta{Groups: []v1.ListGroup{
		{Key: map[string]*string{"status": new("open")}, IDs: []string{"T-2", "T-1"}, Total: 2},
		{Key: map[string]*string{"status": new("done")}, IDs: []string{"T-3"}, Total: 1},
	}}, Data: []v1.Entity{ticketRow("T-1", "open", false), ticketRow("T-2", "open", false), ticketRow("T-3", "done", false)}}}}
	api.gets["/api/v1/tickets?anchor=T-0&kanban_id=b&per_page=100&scope_page=plan&scope_tab=cards"] = v1.ListResponse{Meta: v1.ListMeta{RelationOrder: meta}, Data: []v1.Entity{{ID: "T-1"}, {ID: "T-2"}, {ID: "T-3"}}}
	if err := json.Unmarshal([]byte(`{"kanbans":{"b":{"entity":"ticket","column_property":"status","card":{"title":"title"}}}}`), cfg); err != nil {
		t.Fatal(err)
	}
	b := build(t, api, cfg, "/kanban/b"+orderScope)
	out := submitOn(t, b, halyard.Submit{Action: cardLater, Subject: "T-1"})
	if out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0] != (write{"PATCH", "/api/v1/tickets/T-0/relations/links/T-1", `{"position":{"after":"T-2"}}`}) {
		t.Fatal(out, api.writes)
	}
	if cls := b.Page.Classes[viewBlock(b.Page, "T-3").Class]; slices.Contains(cls.Actions, cardEarlier) || slices.Contains(cls.Actions, cardLater) {
		t.Fatal("a lone card should have no reorder actions")
	}
	if act(b.Page, "move") == nil {
		t.Fatal("lane move missing")
	}
	drop := func(id, lane, before string) *halyard.Outcome {
		return submitOn(t, b, halyard.Submit{Action: "move", Subject: id, Target: lane, Values: map[string]any{"before": before}, Preconditions: map[string]string{"status": "s-" + id}})
	}
	api.writes = nil
	if out := drop("T-2", "lane:open", "T-1"); out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0].body != `{"position":{"before":"T-1"}}` {
		t.Fatal(out, api.writes)
	}
	api.writes = nil
	if out := drop("T-3", "lane:open", "T-3"); out.Outcome != halyard.Refused || len(api.writes) != 0 {
		t.Fatal(out, api.writes)
	}
	if out := drop("T-3", "lane:open", ""); out.Outcome != halyard.Stored || len(api.writes) != 2 || api.writes[0].path != "/api/v1/tickets/T-3" || api.writes[1].body != `{"position":{"after":"T-2"}}` {
		t.Fatal(out, api.writes)
	}
	api.fail = map[string]*source.APIError{"PATCH /api/v1/tickets/T-0/relations/links/T-3": {Status: 403}}
	if out := drop("T-3", "lane:open", "T-2"); out.Outcome != halyard.Stored || len(out.Warnings) != 1 || out.Warnings[0].Code != "order_failed" {
		t.Fatal(out)
	}
	meta.Movable = false
	if act(build(t, api, cfg, "/kanban/b"+orderScope).Page, cardEarlier) != nil {
		t.Fatal("read-only order has reorder actions")
	}
}

func TestOrderedTabHonorsExplicitSort(t *testing.T) {
	schema, cfg := orderFixture(t)
	path := "/api/v1/tickets?anchor=T-0&field_verdicts=flag&list_id=t&per_page=2&scope_page=plan&scope_tab=cards&sort=-status"
	api := &fakeAPI{schema: schema, gets: map[string]any{path: v1.ListResponse{Data: []v1.Entity{ticketRow("T-1", "open", false)}}}}
	if act(build(t, api, cfg, "/list/t"+orderScope+"&sort=-status").Page, "move") != nil {
		t.Fatal("sorted rows cannot move")
	}
}

func TestRelationOrderWall(t *testing.T) {
	schema, cfg := orderFixture(t)
	if err := json.Unmarshal([]byte(`{"kanbans":{"b":{"entity":"ticket","layout":"wall","card":{"title":"title"}}}}`), cfg); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/tickets?anchor=T-0&kanban_id=b&per_page=100&scope_page=plan&scope_tab=cards"
	meta := &v1.RelationOrder{Anchor: "T-0", AnchorType: "ticket", Relation: "links", Movable: true}
	api := &fakeAPI{schema: schema, gets: map[string]any{path: v1.ListResponse{Meta: v1.ListMeta{RelationOrder: meta}, Data: []v1.Entity{ticketRow("T-1", "open", false), ticketRow("T-2", "open", false)}}}}
	b := build(t, api, cfg, "/kanban/b"+orderScope)
	out := submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-2", Target: "lane:__wall__", Values: map[string]any{"before": "T-1"}})
	if out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0].body != `{"position":{"before":"T-1"}}` {
		t.Fatal(out, api.writes)
	}
}

func TestMoveAcrossPageRechecksParent(t *testing.T) {
	schema, cfg := orderFixture(t)
	m := v1.RelationOrder{Anchor: "T-0", AnchorType: "ticket", Relation: "links", Movable: true, Direction: "outgoing", Addresses: map[string]string{"T-1": "T-1@draft"}}
	next := m
	next.Addresses = map[string]string{"T-4": "T-4@live"}
	const base = "/api/v1/tickets?anchor=T-0&field_verdicts=flag&list_id=t&"
	const end = "per_page=2&scope_page=plan&scope_tab=cards"
	api := &fakeAPI{schema: schema, gets: map[string]any{
		base + end:             v1.ListResponse{Meta: v1.ListMeta{RelationOrder: &m, Page: 1, HasMore: true}, Data: []v1.Entity{ticketRow("T-1", "open", false)}},
		base + "page=2&" + end: v1.ListResponse{Meta: v1.ListMeta{RelationOrder: &next, Page: 2}, Data: []v1.Entity{ticketRow("T-3", "open", false), ticketRow("T-4", "open", false)}},
	}}
	b := build(t, api, cfg, "/list/t"+orderScope)
	move := func(token string) *halyard.Outcome {
		return submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-1", Target: "rows", Values: map[string]any{"position": token}})
	}
	if out := move("next"); out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0] != (write{"PATCH", "/api/v1/tickets/T-0/relations/links/T-1@draft", `{"position":{"after":"T-4@live"}}`}) {
		t.Fatal(out, api.writes)
	}
	next.Anchor = "T-9"
	if move("next").Outcome != halyard.Refused || move("prev").Outcome != halyard.Refused || len(api.writes) != 1 {
		t.Fatal(api.writes)
	}
}

func TestOrderedDetailSection(t *testing.T) {
	f := newFakeAPI()
	meta := &v1.RelationOrder{Anchor: "TKT-1", AnchorType: "ticket", Relation: "affects", Movable: true, Addresses: map[string]string{"c2": "c2@draft"}}
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		v := testView(testEntity())
		v.Sections[2] = v1.ViewSection{SectionID: "affects", Display: "table", Heading: "Affected", RelationOrder: meta, Rows: []v1.ViewRow{{EntityID: "c1", EntityType: "concept"}, {EntityID: "c2", EntityType: "concept"}}}
		return v, nil
	}
	const move = "PATCH /api/v1/tickets/TKT-1/relations/affects/c2@draft"
	f.handlers[move] = func(url.Values, map[string]any) (any, error) { return nil, nil }
	open := func() Built { return entityBuild(t, f, testConfig(), t.Context(), "/entity/ticket/TKT-1") }
	b := open()
	out := submit(t, t.Context(), b, halyard.Submit{Action: cardEarlier, Subject: "r:affects:c2"})
	if out.Outcome != halyard.Stored || json0(f.last("PATCH", "/api/v1/tickets/TKT-1/relations").body) != `{"position":{"before":"c1"}}` {
		t.Fatal(out)
	}
	drop := halyard.Submit{Action: sectionDrop + ":tab:affects", Subject: "r:affects:c2", Target: "tab:affects", Values: map[string]any{"before": "r:affects:c1"}}
	if out := submit(t, t.Context(), b, drop); out.Outcome != halyard.Stored {
		t.Fatal(out)
	}
	drop.Values["before"] = "r:unrelated:c1"
	if out := submit(t, t.Context(), b, drop); out.Outcome == halyard.Stored {
		t.Fatal("cross-section move accepted")
	}
	meta.Movable = false
	if actionByID(open().Page, cardEarlier) != nil {
		t.Fatal("reader offered a move")
	}
}
