package pages

import (
	"slices"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

func matrixFixture(scope bool) (*viewRela, *v1.Config) {
	c := v1.DashboardCardEntry{DashboardCard: uiconf.DashboardCard{Title: "Risk", List: "open", Display: "matrix"}}
	path := "/api/v1/_dashboard/card"
	if scope {
		c.Scope = &uiconf.PageTabScope{}
	}
	f := &viewRela{
		schema: &v1.Schema{Entities: map[string]v1.EntityType{"ticket": {Plural: "tickets",
			Properties: map[string]v1.PropertyDef{"prio": {Type: "string"}, "state": {Type: "string"}}}}},
		answers: map[string]any{
			"/api/v1/_dashboard": v1.DashboardResponse{Title: "Home", Cards: []v1.DashboardCardEntry{c}},
			path: v1.DashboardCardValue{Total: 3, Matrix: &v1.DashboardMatrix{
				RowProperty: "prio", ColumnProperty: "state",
				Rows:    []v1.DashboardAxisValue{{Value: "high", Label: "High"}, {Value: "low"}},
				Columns: []v1.DashboardAxisValue{{Value: "ready", Label: "Ready"}, {Value: "done", Label: "Done"}},
				Cells:   []v1.DashboardCell{{Row: "high", Column: "ready", Count: 3, Color: "badge-red"}, {Row: "low", Column: "done", Count: 1}},
			}},
		},
	}
	cfg := &v1.Config{Lists: map[string]v1.List{"open": {List: uiconf.List{EntityType: "ticket"}}}}
	return f, cfg
}

func TestDashboard_Matrix(t *testing.T) {
	f, cfg := matrixFixture(false)
	p := buildAt(t, f, cfg, "/s/ops/dashboard?world=w1").Page
	viewCheckLens(t, p, vocab.TypeDashboardV1)
	high := viewBlock(p, "c:0:r0")
	r, _, _ := decodeRec(high)
	if r.Key != "" || high.Label != "High" || r.Fields[0].Value != "3" || r.Fields[0].Raw != "3" || r.Fields[0].Kind != "number" ||
		r.Fields[1].Value != "" || len(r.Looks) != 1 || r.Looks[0] != vocab.ToneLook("ready", vocab.ToneDanger) {

		t.Fatalf("row = %+v", r)
	}
	if low := viewBlock(p, "c:0:r1"); low.Label != "low" {
		t.Errorf("unlabelled row label = %q", low.Label)
	}
	if cls := p.Classes[high.Class]; !slices.Equal(cls.Edit, []string{"ready"}) {
		t.Errorf("class = %+v", cls)
	}
	a := viewAction(p, "cell:c:0:r0:ready")
	if a == nil || a.Scope.Field != "ready" || a.Scope.Target.ID != "c:0:r0" || a.Label != "High, Ready" ||
		a.To != "/s/ops/list/open?filter_prio=high&filter_state=ready&world=w1&panel=1" || a.Region != InspectorRegion {

		t.Errorf("cell action = %+v", a)
	}
	if viewAction(p, "cell:c:0:r0:done") != nil || viewAction(p, "cell:c:0:r1:done") == nil {
		t.Error("an empty cell has a link, or a counted one has none")
	}

	f, cfg = matrixFixture(true)
	p = buildAt(t, f, cfg, "/dashboard?anchor=T-9").Page
	if viewBlock(p, "c:0:r0") == nil || viewAction(p, "cell:c:0:r0:ready") != nil {
		t.Error("a matrix on an entity dashboard links its cells")
	}
}

func TestListAdHocFilter(t *testing.T) {
	l := &listDef{id: "open", def: v1.EntityType{Properties: map[string]v1.PropertyDef{"prio": {}}}}
	rq := l.restQuery(map[string][]string{"filter_prio": {"high"}, "filter_ghost": {"x"}, "filter_": {"y"}}, "")
	if rq.Get("filter[prio]") != "high" || rq.Has("filter[ghost]") || rq.Has("filter[]") {
		t.Errorf("rest query = %v", rq)
	}
}
