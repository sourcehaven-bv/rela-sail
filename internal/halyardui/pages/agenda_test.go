package pages

import (
	"strings"
	"testing"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
	halyard "github.com/vloothuis-lieuwes/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
)

func TestAgendaSourcesAndDates(t *testing.T) {
	today := viewToday()
	card := func(i int, id string) v1.DashboardCardEntry {
		return v1.DashboardCardEntry{Index: i, DashboardCard: uiconf.DashboardCard{List: id, Display: "table", Columns: []uiconf.ListColumn{{Property: "due"}}}}
	}
	cards := v1.DashboardResponse{Cards: []v1.DashboardCardEntry{card(0, "work"), card(1, "checks")}}
	f := &viewRela{schema: &v1.Schema{Entities: map[string]v1.EntityType{"work.task": {Plural: "tasks", Label: "Task"}, "audit.task": {Plural: "checks", Label: "Audit task"}}}, answers: map[string]any{
		"/api/v1/_sidebar":                         v1.SidebarResponse{Spaces: []v1.SidebarSpace{{ID: "projects", Label: "All projects", ShortLabel: "Projects", PrimaryFor: []string{"work.task"}}}},
		"/api/v1/_dashboard/card?card=0&name=mine": v1.DashboardCardValue{Rows: []v1.DashboardRow{{ID: "a", Type: "work.task", Title: "Alpha", Properties: map[string]any{"due": today.Format(viewDayLayout)}}}},
		"/api/v1/_dashboard/card?card=1&name=mine": v1.DashboardCardValue{Rows: []v1.DashboardRow{{ID: "b", Type: "audit.task", Title: "Bravo", Properties: map[string]any{"due": today.AddDate(0, 0, -1).Format(viewDayLayout)}}}},
		"/api/v1/tasks":                            listRead{ListResponse: v1.ListResponse{Data: []v1.Entity{{ID: "a", Relations: map[string][]string{"parent": {"p", "missing"}}}}}, Included: map[string]v1.Entity{"p": {Type: "project", Title: "Apollo"}}},
	}}
	in := Input{Target: Target{Space: "home"}, API: f, Reads: f, Config: &v1.Config{Lists: map[string]v1.List{
		"work":   {List: uiconf.List{EntityType: "work.task", Columns: []uiconf.ListColumn{{Relation: "parent"}}}},
		"checks": {List: uiconf.List{EntityType: "audit.task"}},
	}}, Sail: &sailconf.Config{Agendas: map[string]sailconf.Agenda{"mine": {Date: "due", Context: "parent", Tag: "project"}}}}
	buildAgenda := func() *dashboardBuilder {
		d := &dashboardBuilder{in: in, name: "mine", schema: f.schema, page: &halyard.Page{}, classes: map[string]string{}}
		d.side, _ = getJSON[v1.SidebarResponse](t.Context(), f, "/api/v1/_sidebar")
		if !d.agenda(t.Context(), cards) {
			t.Fatal("agenda skipped")
		}
		return d
	}
	d := buildAgenda()
	if len(d.page.Blocks) != 2 || d.page.Blocks[0].Label != "Bravo" || len(d.page.Markup) != 2 {
		t.Fatalf("agenda = %+v", d.page)
	}
	props := json0(d.page.Blocks[1].Props)
	if !strings.Contains(props, "Projects") || strings.Contains(props, "missing") || !strings.Contains(props, "Apollo") || !strings.Contains(json0(d.page.Blocks[0].Props), "Audit task") {
		t.Fatal(d.page.Blocks)
	}
	if !strings.Contains(json0(d.openRowActions()), "/s/projects/") {
		t.Fatal(d.openRowActions())
	}
	cards.Cards = cards.Cards[:1]
	if strings.Contains(json0(buildAgenda().page.Blocks), "_source") {
		t.Fatal("single-space view repeats source")
	}
}
