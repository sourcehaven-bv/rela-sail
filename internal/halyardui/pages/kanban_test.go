package pages

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// TestKanbanColumnSummary pins that a lane shows rela's summaries of its
// group as the SPA's column summary lines, and that the live path leaves
// out `summary`, which rela's live paths do not take.
func TestKanbanColumnSummary(t *testing.T) {
	rest := "/api/v1/tickets?field_verdicts=status&group_by=status&kanban_id=b&per_group=25&summary=count%2Csum%3Apoints"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{rest: v1.ListResponse{
		Data: []v1.Entity{ticketRow("T-1", "open", false)},
		Meta: v1.ListMeta{Groups: []v1.ListGroup{{Key: map[string]*string{"status": new("open")}, Total: 4, IDs: []string{"T-1"},
			Summaries: []v1.GroupSummary{{Function: "count", Value: "4"}, {Function: "sum", Property: "points", Value: "12", Partial: true}}}}},
	}}}
	cfg := boardCfg(false)
	k := cfg.Kanbans["b"]
	_ = json.Unmarshal([]byte(`[{"function":"count"},{"function":"sum","property":"points","label":"Points"}]`), &k.ColumnSummary)
	cfg.Kanbans["b"] = k
	b := build(t, api, cfg, "/kanban/b")
	lane := dec(t, contentMarkup(b.Page)[0].Props, vocab.DecodeGroupV1)
	if lane.Summary != "Count: 4\nPoints: 12 (partial)" {
		t.Errorf("summary = %q", lane.Summary)
	}
	if b.Live[0].Path != "/api/v1/tickets?field_verdicts=status&group_by=status&kanban_id=b&per_group=25" {
		t.Errorf("live = %s", b.Live[0].Path)
	}
}

// TestKanbanColumnsFrom pins a `columns_from` board: its lanes are the
// targets rela serves, ordered by `order_by`, an Other lane holds the cards
// without a target, and a move writes the relation.
func TestKanbanColumnsFrom(t *testing.T) {
	schema := navSchema()
	schema.Entities["sprint"] = v1.EntityType{Plural: "sprints", Properties: map[string]v1.PropertyDef{"rank": {Type: "integer"}}}
	schema.Relations = map[string]v1.RelationType{"in_sprint": {From: []string{"ticket"}, To: []string{"sprint"}}}
	rest := "/api/v1/tickets?group_by=in_sprint&kanban_id=r&per_group=25"
	api := &fakeAPI{schema: schema, gets: map[string]any{
		rest: v1.ListResponse{
			Data: []v1.Entity{ticketRow("T-1", "open", false), ticketRow("T-2", "open", false)},
			Meta: v1.ListMeta{Groups: []v1.ListGroup{
				{Key: map[string]*string{"in_sprint": new("S2")}, Total: 1, IDs: []string{"T-1"}},
				{Key: map[string]*string{"in_sprint": nil}, Total: 1, IDs: []string{"T-2"}},
			}},
		},
		"/api/v1/sprints?page=1&per_page=100": v1.ListResponse{Data: []v1.Entity{
			{ID: "S1", Type: "sprint", Title: "Later", Properties: map[string]any{"rank": 2.0}},
			{ID: "S2", Type: "sprint", Title: "Now", Properties: map[string]any{"rank": 1.0}},
		}},
	}}
	cfg := &v1.Config{}
	_ = json.Unmarshal([]byte(`{"kanbans":{"r":{"entity":"ticket","title":"Sprints","quick_add":true,
		"columns_from":{"relation":"in_sprint","order_by":"rank"},"card":{"title":"title"}}}}`), cfg)
	b := build(t, api, cfg, "/kanban/r")
	p := b.Page
	var lanes []string
	for _, m := range contentMarkup(p) {
		lanes = append(lanes, m.ID+"="+m.Label)
	}
	if want := "[lane:S2=Now lane:S1=Later lane:__other__=Other]"; fmt.Sprint(lanes) != want {
		t.Fatalf("lanes = %v, want %s", lanes, want)
	}
	out := submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-2", Target: "lane:S1"})
	if out.Outcome != halyard.Stored || api.writes[0].body != `{"relations":{"in_sprint":{"data":[{"type":"sprint","id":"S1"}]}}}` {
		t.Errorf("move = %+v %+v", out, api.writes)
	}
	out = submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-1", Target: "lane:__other__"})
	if out.Outcome != halyard.Stored || api.writes[1].body != `{"relations":{"in_sprint":{"data":[]}}}` {
		t.Errorf("move to Other = %+v %+v", out, api.writes)
	}
	for id, c := range p.Classes {
		if c.Select != "ticket" {
			t.Errorf("class %s select = %q, want the entity type", id, c.Select)
		}
	}
	if a := actionByID(p, "move"); a == nil || !a.Many {
		t.Fatalf("move = %+v, want a bulk drop", a)
	}
	out = submitOn(t, b, halyard.Submit{Action: "move", Subjects: []string{"T-1", "T-2"}, Target: "lane:S1"})
	if out.Outcome != halyard.Stored || len(api.writes) != 4 {
		t.Fatalf("bulk move = %+v, writes %d", out, len(api.writes))
	}
	if out = submitOn(t, b, halyard.Submit{Action: "move", Subjects: []string{"T-1", "T-9"}, Target: "lane:S1"}); out.Outcome != halyard.Refused || len(api.writes) != 4 {
		t.Errorf("bulk move with a card off the board = %+v, writes %d", out, len(api.writes))
	}
}

// TestKanbanCardsToolbarLaneCreate pins the card fields as the SPA shows
// them (config labels, relation titles, counts, comments), the search and
// sort sent to rela, and a create action per lane with its value set.
func TestKanbanCardsToolbarLaneCreate(t *testing.T) {
	schema := navSchema()
	schema.Entities["person"] = v1.EntityType{Plural: "people"}
	schema.Relations = map[string]v1.RelationType{
		"owns":    {From: []string{"person"}, To: []string{"ticket"}, Inverse: &v1.InverseDef{ID: "owned_by", Label: "Owner"}},
		"has_sub": {From: []string{"ticket"}, To: []string{"ticket"}},
	}
	rest := "/api/v1/tickets?comment_counts=true&field_verdicts=status&group_by=status&include=%2A&kanban_id=b&per_group=25&q=x&sort=-team"
	row := ticketRow("T-1", "open", false)
	row.Properties["team"] = "a"
	row.Relations = map[string][]string{"owned_by": {"P-1"}, "has_sub": {"T-2", "T-3"}}
	row.CommentCount = new(4)
	api := &fakeAPI{schema: schema, gets: map[string]any{rest: listWithIncluded{
		ListResponse: v1.ListResponse{Data: []v1.Entity{row},
			Meta: v1.ListMeta{Groups: []v1.ListGroup{{Key: map[string]*string{"status": new("open")}, Total: 1, IDs: []string{"T-1"}}}}},
		Included: map[string]v1.Entity{"P-1": {ID: "P-1", Type: "person", Title: "Ann"}},
	}}}
	cfg := boardCfg(false)
	k := cfg.Kanbans["b"]
	k.CreateForm = "new_ticket"
	withCreateForm(cfg, "new_ticket", "ticket")
	_ = json.Unmarshal([]byte(`[{"property":"team","label":"Team name"},{"relation":"owns","direction":"incoming"},
		{"relation":"has_sub","display":"count","label":"subs"},{"comments":true}]`), &k.Card.Fields)
	cfg.Kanbans["b"] = k
	b := build(t, api, cfg, "/kanban/b?q=x&sort=-team")
	p := b.Page
	card := mustRec(t, contentBlocks(p)[0])
	var got []string
	for _, f := range card.Fields {
		got = append(got, f.Label+"="+f.Value)
	}
	if want := "[Team name=A Owner=Ann subs=2 Comments=4]"; fmt.Sprint(got) != want {
		t.Errorf("fields = %v, want %s", got, want)
	}
	if b.Live[0].Path != "/api/v1/tickets?field_verdicts=status&group_by=status&kanban_id=b&per_group=25&sort=-team" {
		t.Errorf("live = %s", b.Live[0].Path)
	}
	f := actionByID(p, "filter")
	if ff := inputsOf(p, f); f == nil || ff[0].Name != "q" || ff[1].Name != "sort" || ff[1].Value != "-team" {
		t.Errorf("filter form = %+v", f)
	}
	if o := actionByID(p, "open"); o == nil || o.Region != InspectorRegion {
		t.Errorf("card open = %+v, want region %s", o, InspectorRegion)
	}
	if n := len(p.Regions); n != 2 || p.Regions[0].ID != PeekRegion || p.Regions[1].ID != InspectorRegion ||
		p.Regions[1].Type != InspectorType || p.Menu == "" {

		t.Errorf("menu %q regions = %+v, want a menu, flyout, inspector", p.Menu, p.Regions)
	}
	add := actionByID(p, "new:lane:doing")
	if add == nil || add.Kind != halyard.KindOpen || add.Intent != "task" || add.Scope.Level != halyard.LevelMarkup {
		t.Errorf("lane create = %+v", add)
	}
}

// TestStateTone pins that only a color that stands for a state gives a
// tone; a color that only names a color gives none.
func TestStateTone(t *testing.T) {
	for c, want := range map[string]string{"red": vocab.ToneDanger, "badge-orange": vocab.ToneWarning,
		"kit-yellow-300": vocab.ToneWarning, "green/700": vocab.ToneSuccess, "error": vocab.ToneDanger,
		"warning": vocab.ToneWarning, "new": vocab.ToneInfo, "blue": "", "badge-purple": "", "custom-brand": ""} {
		if got := stateTone(c); got != want {
			t.Errorf("stateTone(%s) = %q, want %q", c, got, want)
		}
	}
}

// TestValueTone pins that a styled value gets a tone by its name, else
// only for red or green.
func TestValueTone(t *testing.T) {
	for _, c := range []struct{ value, hue, want string }{
		{"done", "grey", vocab.ToneSuccess}, {"Blocked", "purple", vocab.ToneDanger},
		{"overdue", "", vocab.ToneWarning}, {"on-hold", "blue", vocab.ToneWaiting},
		{"in progress", "orange", vocab.ToneActive}, {"review", "orange", ""}, {"ready", "blue", ""},
		{"urgent", "red", vocab.ToneDanger}, {"shipped", "green", vocab.ToneSuccess},
	} {
		if got := valueTone(c.value, c.hue); got != c.want {
			t.Errorf("valueTone(%s, %s) = %q, want %q", c.value, c.hue, got, c.want)
		}
	}
}

func TestUngroupedWall(t *testing.T) {
	row := ticketRow("T-1", "open", false)
	row.Busy = []v1.BusyChannel{{Label: "Planning"}, {State: "running"}}
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/tickets?busy=run&kanban_id=notes&per_page=100": v1.ListResponse{Data: []v1.Entity{row}, Meta: v1.ListMeta{Total: 128, Page: 1, HasMore: true}},
	}}
	cfg := &v1.Config{}
	if err := json.Unmarshal([]byte(`{"kanbans":{"notes":{"entity":"ticket","title":"Notes","layout":"wall","quick_add":true,"card":{"title":"title","fields":[{"busy":"run"}]}}}}`), cfg); err != nil {
		t.Fatal(err)
	}
	b := build(t, api, cfg, "/kanban/notes")
	if b.Page.Lens != vocab.TypeBoardV1 || act(b.Page, "move") != nil || act(b.Page, "more") != nil {
		t.Fatal(b.Page)
	}
	if a := act(b.Page, "next"); a == nil || a.To != "/kanban/notes?page=2" {
		t.Fatal(a)
	}
	if block := viewBlock(b.Page, "T-1"); block == nil || !strings.Contains(valueText(block.Props), "Planning +1") {
		t.Fatal(block)
	}
	id := "add:lane:__wall__"
	out := submitOn(t, b, halyard.Submit{Action: id, Subject: "form:" + id, Values: map[string]any{"title": "Another note"}})
	if out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0].body != `{"properties":{"title":"Another note"}}` {
		t.Fatal(out, api.writes)
	}
}

func TestWallOfferedGroups(t *testing.T) {
	schema := navSchema()
	schema.Entities["sprint"] = v1.EntityType{Plural: "sprints", Primary: "title"}
	schema.Relations = map[string]v1.RelationType{"in_sprint": {From: []string{"ticket"}, To: []string{"sprint"}}}
	schema.Relations["offers"] = v1.RelationType{Inverse: &v1.InverseDef{ID: "offered_by"}}
	anchor := ticketRow("T-1", "open", false)
	anchor.Actions = map[string]bool{"update": true}
	api := itemAPI{&fakeAPI{schema: schema, gets: map[string]any{
		"/api/v1/tickets?anchor=T-1&group_by=in_sprint&kanban_id=r&per_group=25&scope_page=work&scope_tab=board": v1.ListResponse{},
		"/api/v1/sprints?page=1&per_page=100":  v1.ListResponse{Actions: map[string]bool{"create": true}, Data: []v1.Entity{{ID: "A"}, {ID: "B"}, {ID: "C"}}},
		"/api/v1/tickets/T-1/relations/offers": json.RawMessage(`[{"id":"A","meta":{"_order_out":2}},{"id":"hidden"},{"id":"B","meta":{"_order_out":1}}]`),
	}}, &anchor}
	cfg := &v1.Config{}
	if err := json.Unmarshal([]byte(`{"pages":{"work":{"entity_type":"ticket"}},"forms":{"add":{"entity":"ticket","relations":[{"relation":"in_sprint"}]}},"kanbans":{"r":{"entity":"ticket","layout":"wall","create_form":"add","columns_from":{"relation":"in_sprint","offered_by":"offers"},"card":{"title":"title"}}}}`), cfg); err != nil {
		t.Fatal(err)
	}
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	tg, err := ParseTarget("/kanban/r?scope_page=work&scope_tab=board&anchor=T-1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Build(t.Context(), cfg, tg)
	if err != nil {
		t.Fatal(err)
	}
	var lanes []string
	for _, m := range contentMarkup(b.Page) {
		lanes = append(lanes, m.ID)
	}
	if fmt.Sprint(lanes) != "[lane:B lane:A lane:__other__]" {
		t.Fatal(lanes)
	}
	if a := act(b.Page, "new:lane:B"); a == nil || a.To != "/form/add?rel=in_sprint%7Cout%7Csprint%3AB" {
		t.Fatal(a)
	}
	for _, a := range b.Page.Actions {
		if a.Label != "Move group later" {
			continue
		}
		out := submitOn(t, b, halyard.Submit{Action: a.ID, Subject: "lane:B"})
		if out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0].body != `{"position":{"after":"A"}}` {
			t.Fatal(out, api.writes)
		}
		out = submitOn(t, b, halyard.Submit{Action: actAddGroup, Subject: "form:addgroup", Values: map[string]any{"title": "Next"}})
		if out.Outcome != halyard.Stored || len(api.writes) != 2 || api.writes[1].body != `{"properties":{"title":"Next"},"relations":{"offered_by":{"data":[{"type":"ticket","id":"T-1"}]}}}` {
			t.Fatal(out, api.writes)
		}
		return
	}
	t.Fatal("missing move")
}

func TestWallGroupOnto(t *testing.T) {
	f := newFakeAPI()
	f.handlers["PATCH /api/v1/tickets/T-2"] = func(url.Values, map[string]any) (any, error) { return v1.Entity{ID: "T-2"}, nil }
	f.handlers["PATCH /api/v1/tickets/T-1"] = f.handlers["PATCH /api/v1/tickets/T-2"]
	f.handlers["POST /api/v1/sprints"] = func(_ url.Values, body map[string]any) (any, error) {
		if !strings.Contains(json0(body), strings.Repeat("ø", 40)+"…") {
			t.Fatal(body)
		}
		return v1.Entity{ID: "Sprint"}, nil
	}
	schema := navSchema()
	schema.Entities["sprint"] = v1.EntityType{Plural: "sprints", Primary: "title"}
	b := &boardDef{listDef: listDef{schema: schema, plural: "tickets"}, rel: "in_sprint", target: "sprint", createGroup: true}
	lane := "lane:__other__"
	bs := &boardSubmit{api: f, b: b, partners: map[string]string{"T-2": lane}, lanes: map[string][2]string{lane: {otherLane, ""}}, rows: map[string]*rowEntity{"T-1": {ID: "T-1"}, "T-2": {ID: "T-2", Title: strings.Repeat("ø", 43)}}}
	drop := func() *halyard.Outcome {
		out, err := bs.submit(t.Context(), &halyard.Action{ID: "move"}, &halyard.Submit{Subject: "T-1", Target: lane, Values: map[string]any{"onto": "T-2"}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	bs.linked = map[string]bool{"T-2": true}
	if drop().Outcome != halyard.Refused || f.last("POST", "/api/v1/sprints") != nil {
		t.Fatal("moved a card linked elsewhere")
	}
	delete(bs.linked, "T-2")
	if out := drop(); out.Outcome != halyard.Stored || len(out.Warnings) > 0 || f.last("PATCH", "/api/v1/tickets/T-1") == nil || f.last("PATCH", "/api/v1/tickets/T-2") == nil {
		t.Fatal(out)
	}
	delete(f.handlers, "POST /api/v1/sprints")
	bs.lanes[lane] = [2]string{"Sprint", ""}
	if out := drop(); out.Outcome != halyard.Stored {
		t.Fatal(out)
	}
}
