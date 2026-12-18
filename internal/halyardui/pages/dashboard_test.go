package pages

import (
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

func TestDashboard_Page(t *testing.T) {
	card := func(i int, c uiconf.DashboardCard) v1.DashboardCardEntry {
		return v1.DashboardCardEntry{DashboardCard: c, Index: i}
	}
	f := &viewRela{
		schema: &v1.Schema{Entities: map[string]v1.EntityType{"ticket": {Plural: "tickets"}}},
		answers: map[string]any{
			"/api/v1/_dashboard": v1.DashboardResponse{Title: "Home", Validation: true, Cards: []v1.DashboardCardEntry{
				card(0, uiconf.DashboardCard{Title: "Open", List: "open", Display: "count"}),
				card(1, uiconf.DashboardCard{Title: "By status", List: "open", Display: "breakdown", Width: "wide"}),
				card(2, uiconf.DashboardCard{Title: "Bugs", Query: "type:ticket bug", Display: "table",
					Columns: []uiconf.ListColumn{{Property: "status"}}}),
				card(3, uiconf.DashboardCard{Title: "Empty", List: "none", Display: "count", HideEmpty: true}),
			}},
			"/api/v1/_dashboard/card?card=0": v1.DashboardCardValue{Total: 7},
			"/api/v1/_dashboard/card?card=1": v1.DashboardCardValue{Total: 7, Groups: []v1.DashboardGroup{{Value: "a", Label: "A", Count: 4}, {Value: "", Count: 3}}},
			"/api/v1/_dashboard/card?card=3": v1.DashboardCardValue{Total: 0},
			"/api/v1/_search":                v1.ListResponse{Data: []v1.Entity{{ID: "T-1", Type: "ticket", Title: "Login", Properties: map[string]any{"status": "open"}}}, Meta: v1.ListMeta{Total: 1}},
			"/api/v1/_analyze":               map[string]int{"errors": 2, "warnings": 1},
		},
	}
	cfg := &v1.Config{Lists: map[string]v1.List{"open": {List: uiconf.List{EntityType: "ticket"}}}}
	b := buildAt(t, f, cfg, "/dashboard")
	p := b.Page
	viewCheckLens(t, p, vocab.TypeDashboardV1)
	m, _, _ := vocab.DecodeMetricV1(viewBlock(p, "c:0").Props)
	if m.Value != "7" {
		t.Errorf("count metric = %+v", m)
	}
	c, _, _ := vocab.DecodeChartV1(viewBlock(p, "c:1").Props)
	if len(c.Series) != 1 || len(c.Series[0].Points) != 2 || c.Series[0].Points[1].X != "(none)" {
		t.Errorf("breakdown chart = %+v", c)
	}
	row := viewBlock(p, "c:2:T-1")
	if row == nil || row.Class != "row:ticket" {
		t.Fatalf("table row = %+v", row)
	}
	if a := viewAction(p, "open:row:ticket"); a == nil || a.To != "/entity/ticket/{props.key}?panel=1" || a.Region != InspectorRegion {
		t.Errorf("open = %+v", a)
	}
	for _, m := range p.Markup {
		if m.ID == "t:3" {
			t.Error("a hide_empty card with no rows is drawn")
		}
		if m.ID == "t:1" {
			cs, _, _ := vocab.DecodeColspanV1(roundTripProps(t, m.Decor[len(m.Decor)-1].Props))
			if len(m.Decor) == 0 || m.Decor[len(m.Decor)-1].Name != vocab.TypeColspanV1 || cs.Cols == nil || cs.Cols.Wide != 2 {
				t.Errorf("wide card colspan = %+v", m.Decor)
			}
		}
	}
	if viewBlock(p, "validation") == nil {
		t.Error("no validation tile")
	}
	if len(b.Live) != 3 || b.Live[0].Path != "/api/v1/_dashboard" || b.Live[1].Path != "/api/v1/_dashboard/card?card=0" ||
		!strings.HasPrefix(b.Live[2].Path, "/api/v1/_search?") {

		t.Errorf("live = %+v", b.Live)
	}
	peek := buildAt(t, f, cfg, "/dashboard?panel=peek").Page
	if a := viewAction(peek, "open:row:ticket"); a == nil || a.To != "/entity/ticket/{props.key}?panel=peek" || a.Region != PeekRegion {
		t.Errorf("flyout row = %+v", a)
	}
	if a := viewAction(peek, "open-page"); a == nil || a.To != "/dashboard" {
		t.Errorf("expand dashboard = %+v", a)
	}
	f.errs = map[string]error{"/api/v1/_dashboard/card?card=0": &failError{}}
	p = buildAt(t, f, cfg, "/dashboard").Page
	if viewBlock(p, "t:0:error") == nil {
		t.Error("a failed card is not shown as failed")
	}
}

type failError struct{}

func (*failError) Error() string { return "boom" }

// TestDashboard_QueryBreakdownAndSort pins that a query card's breakdown is
// rela's grouped search count, labeled as the schema shows the values,
// and that a card's sort reaches rela as a `sort:` clause.
func TestDashboard_QueryBreakdownAndSort(t *testing.T) {
	card := func(i int, c uiconf.DashboardCard) v1.DashboardCardEntry {
		return v1.DashboardCardEntry{DashboardCard: c, Index: i}
	}
	f := &viewRela{
		schema: &v1.Schema{Entities: map[string]v1.EntityType{"ticket": {Plural: "tickets",
			Properties: map[string]v1.PropertyDef{"status": {Type: "enum", Values: []string{"open", "done"},
				Labels: map[string]string{"open": "Open now"}}}}}},
		answers: map[string]any{
			"/api/v1/_dashboard": v1.DashboardResponse{Title: "Home", Cards: []v1.DashboardCardEntry{
				card(0, uiconf.DashboardCard{Title: "By status", Query: "type:ticket", Display: "breakdown", GroupBy: "status"}),
				card(1, uiconf.DashboardCard{Title: "Latest", Query: "type:ticket", Display: "table",
					Sort: []uiconf.SortSpec{{Property: "status", Direction: "desc"}}}),
			}},
			"/api/v1/_search?group_by=status&limit=1&q=type%3Aticket": v1.ListResponse{Meta: v1.ListMeta{Total: 5, GroupsPartial: true,
				Groups: []v1.ListGroup{{Key: map[string]*string{"status": new("open")}, Total: 3}, {Key: map[string]*string{"status": nil}, Total: 2}}}},
			"/api/v1/_search?limit=100&q=type%3Aticket+sort%3Astatus%3Adesc": v1.ListResponse{Meta: v1.ListMeta{Total: 0}},
		},
	}
	p := buildAt(t, f, &v1.Config{}, "/dashboard").Page
	c, _, _ := vocab.DecodeChartV1(viewBlock(p, "c:0").Props)
	if len(c.Series) != 1 || len(c.Series[0].Points) != 2 || c.Series[0].Points[0].X != "Open now" || c.Series[0].Points[0].Y != 3 {
		t.Errorf("breakdown = %+v", c)
	}
	if viewBlock(p, "c:0:partial") == nil {
		t.Error("a partial count is not marked")
	}
	if viewBlock(p, "c:1:error") != nil || viewBlock(p, "t:1:error") != nil {
		t.Error("the sorted table card did not read the sorted search")
	}
}

func TestDashboard_EmptyChartAndEmptyFirst(t *testing.T) {
	card := func(i int, c uiconf.DashboardCard) v1.DashboardCardEntry {
		return v1.DashboardCardEntry{DashboardCard: c, Index: i}
	}
	f := &viewRela{
		schema: &v1.Schema{Entities: map[string]v1.EntityType{"ticket": {Plural: "tickets"}}},
		answers: map[string]any{
			"/api/v1/_dashboard": v1.DashboardResponse{Title: "Home", Cards: []v1.DashboardCardEntry{
				card(0, uiconf.DashboardCard{Title: "By status", Query: "type:ticket", Display: "breakdown", GroupBy: "status"}),
				card(1, uiconf.DashboardCard{Title: "Due", Query: "type:ticket", Display: "table", Limit: 2,
					Sort: []uiconf.SortSpec{{Property: "due", Direction: "asc"}}}),
			}},
			"/api/v1/_search?group_by=status&limit=1&q=type%3Aticket": v1.ListResponse{},
			"/api/v1/_search?limit=100&q=type%3Aticket+sort%3Adue": v1.ListResponse{Meta: v1.ListMeta{Total: 3}, Data: []v1.Entity{
				{ID: "T-1", Type: "ticket", Properties: map[string]any{"due": "2024-01-01"}},
				{ID: "T-2", Type: "ticket", Properties: map[string]any{"due": "2024-02-01"}},
				{ID: "T-3", Type: "ticket", Properties: map[string]any{}},
			}},
		},
	}
	p := buildAt(t, f, &v1.Config{}, "/dashboard").Page
	if b := viewBlock(p, "c:0"); b == nil || b.Label != "No data" {
		t.Errorf("empty chart card = %+v", b)
	}
	if viewBlock(p, "c:1:T-3") == nil || viewBlock(p, "c:1:T-1") == nil || viewBlock(p, "c:1:T-2") != nil {
		t.Errorf("rows without a due date do not come first: %+v", p.Blocks)
	}
}
