package pages

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

func groupedCfg(groupBy map[string]any) *v1.Config {
	cfg := listCfg()
	l := cfg.Lists["t"]
	l.Columns = nil
	b, _ := json.Marshal(map[string]any{"group_by": groupBy, "columns": []map[string]any{
		{"property": "title"}, {"property": "status"}, {"relation": "owns", "direction": "incoming", "label": "Owner"},
	}})
	_ = json.Unmarshal(b, &l.List)
	cfg.Lists["t"] = l
	return cfg
}

func groupSchema() *v1.Schema {
	s := navSchema()
	tk := s.Entities["ticket"]
	tk.Properties["due"] = v1.PropertyDef{Type: "date"}
	s.Entities["ticket"] = tk
	s.Relations = map[string]v1.RelationType{"owns": {Inverse: &v1.InverseDef{ID: "owned_by"}}}
	return s
}

func TestListGroupedByEnum(t *testing.T) {
	cfg := groupedCfg(map[string]any{"property": "status", "max_rows": 100,
		"groups": []map[string]any{{"value": "doing", "label": "Busy", "color": "amber"}}})
	rest := "/api/v1/tickets?filter%5Bstatus%5D%5Bin%5D=open%2Cdoing&include=%2A&list_id=t&per_page=100&sort=status%2Ctitle"
	r1 := ticketRow("T-1", "doing", true)
	r1.Relations = map[string][]string{"owned_by": {"P-1"}}
	api := &fakeAPI{schema: groupSchema(), gets: map[string]any{
		rest: listRead{ListResponse: v1.ListResponse{Data: []v1.Entity{r1}},
			Included: map[string]v1.Entity{"P-1": {ID: "P-1", Title: "Piet"}}},
		"/api/v1/_piles": v1.PileList{Piles: []v1.PileSummary{{ID: "pl1", Name: "Mine"}, {ID: "pl2", Locked: true}}},
	}}
	b := build(t, api, cfg, "/list/t?filter_status=open&filter_status=doing")
	p := b.Page
	// open is empty but kept, doing has the row, done is ruled out by the filter.
	if len(contentMarkup(p)) != 2 || contentMarkup(p)[0].ID != "value:open" || contentMarkup(p)[0].At != "T-1" || contentMarkup(p)[1].Label != "Busy" {
		t.Fatalf("markup = %+v", contentMarkup(p))
	}
	g := dec(t, contentMarkup(p)[1].Props, vocab.DecodeGroupV1)
	if g.Count != 1 || vocab.DecorTone(contentMarkup(p)[1].Decor) != vocab.ToneActive {
		t.Errorf("group props = %+v", g)
	}
	if a := act(p, "new:value:open"); a == nil || a.Kind != halyard.KindOpen || a.Intent != "task" || !strings.Contains(a.To, "set_status=open") {
		t.Errorf("group add = %+v", a)
	}
	tab := dec(t, p.Props, vocab.DecodeTableV1)
	for _, c := range tab.Columns {
		if c.Field == "status" {
			t.Errorf("the grouped column is shown: %+v", tab.Columns)
		}
	}
	row := mustRec(t, contentBlocks(p)[0])
	if row.Fields[0].Value != "Piet" {
		t.Errorf("relation cell = %+v", row.Fields)
	}
	if act(p, "next") != nil {
		t.Error("a grouped list is paged")
	}
	pa := act(p, "pile")
	if pa == nil || !pa.Many || len(declared(b, "pile")[0].Choices) != 1 {
		t.Fatalf("pile action = %+v", pa)
	}
	out := submitOn(t, b, halyard.Submit{Action: "pile", Subjects: []string{"T-1"}, Values: map[string]any{"pile": "pl1"}})
	if out.Outcome != halyard.Stored || api.writes[0].method != http.MethodPost ||
		api.writes[0].path != "/api/v1/_piles/pl1/items" || api.writes[0].body != `{"items":["T-1"]}` {
		t.Errorf("pile = %+v %+v", out, api.writes)
	}
	out = submitOn(t, b, halyard.Submit{Action: "pile", Subjects: []string{"T-1"}, Values: map[string]any{"pile": "pl2"}})
	if out.Outcome != halyard.Refused {
		t.Errorf("pile on a locked stack = %+v", out)
	}
}

func TestListRelativeBuckets(t *testing.T) {
	old := viewNow
	viewNow = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }
	defer func() { viewNow = old }()
	cfg := groupedCfg(map[string]any{"property": "due", "buckets": "relative", "labels": map[string]string{"today": "Vandaag"}})
	row := func(id, due string) v1.Entity {
		e := ticketRow(id, "open", false)
		if due != "" {
			e.Properties["due"] = due
		}
		return e
	}
	rest := "/api/v1/tickets?include=%2A&list_id=t&per_page=100&sort=due%2Ctitle"
	api := &fakeAPI{schema: groupSchema(), gets: map[string]any{rest: v1.ListResponse{Data: []v1.Entity{
		row("N", ""), row("A", "2026-12-01"), row("B", "2026-12-05"), row("C", "2026-12-06"), row("D", "2026-12-10"), row("E", "2027-01-10"),
	}}}}
	p := build(t, api, cfg, "/list/t").Page
	var got []string
	for _, m := range contentMarkup(p) {
		got = append(got, m.Label+":"+m.Start)
	}
	want := "Overdue:A Vandaag:B Tomorrow:C Next 7 days:D Later:E No date:N"
	if strings.Join(got, " ") != want {
		t.Errorf("buckets = %v, want %s", got, want)
	}
	if contentBlocks(p)[len(contentBlocks(p))-1].ID != "N" {
		t.Errorf("rows are not in section order: %+v", contentBlocks(p))
	}
	if vocab.DecorTone(contentMarkup(p)[0].Decor) != vocab.ToneWarning {
		t.Error("overdue is not a warning")
	}
}

func TestListGroupedReadsAllPages(t *testing.T) {
	cfg := groupedCfg(map[string]any{"property": "status", "max_rows": 3})
	rest := "/api/v1/tickets?include=%2A&list_id=t&per_page=100&sort=status%2Ctitle"
	api := &fakeAPI{schema: groupSchema(), gets: map[string]any{
		rest: v1.ListResponse{Data: []v1.Entity{ticketRow("T-1", "open", false), ticketRow("T-2", "open", false)},
			Meta: v1.ListMeta{HasMore: true}},
		strings.Replace(rest, "list_id=t", "list_id=t&page=2", 1): v1.ListResponse{
			Data: []v1.Entity{ticketRow("T-3", "done", false), ticketRow("T-4", "done", false)}},
	}}
	p := build(t, api, cfg, "/list/t").Page
	if len(contentBlocks(p)) != 3 {
		t.Fatalf("rows = %d, want max_rows 3", len(contentBlocks(p)))
	}
	if g := dec(t, contentMarkup(p)[0].Props, vocab.DecodeGroupV1); g.Count != -1 {
		t.Errorf("count of a cut read = %d, want unknown", g.Count)
	}
}
