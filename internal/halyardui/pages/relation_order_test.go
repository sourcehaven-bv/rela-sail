package pages

import (
	"encoding/json"
	"slices"
	"testing"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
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
