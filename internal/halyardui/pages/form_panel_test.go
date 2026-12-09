package pages

import (
	"context"
	"net/url"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// TestForm_SidePanel pins the edit form's side panel as an accordion: a
// group@1 per section inside one section@1, the first open and the others
// closed, with fields, related items and the empty message as blocks.
func TestForm_SidePanel(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/tickets/TKT-1/relations"] = func(url.Values, map[string]any) (any, error) {
		return map[string][]relTarget{}, nil
	}
	f.handlers["GET /api/v1/_sidepanel/edit_ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return []v1.SidePanelSection{
			{Heading: "Facts", Fields: []v1.SectionField{{Label: "Owner", Values: []string{"ann"}},
				{Label: "Parent", Relation: "parent", Targets: []v1.SectionFieldTarget{{ID: "TKT-0", Title: "Zero"}}},
				{Label: "Secret", Inaccessible: true}, {Label: "Due"}}},
			{Heading: "Related", Entities: []v1.SidePanelEntity{{ID: "c1", Title: "Concept one", Type: "concept"}}},
			{Heading: "Notes", IsEmpty: true, EmptyMessage: "Nothing yet"},
		}, nil
	}
	b := formBuild(t, f, testConfig(), context.Background(), "/form/edit_ticket/TKT-1")
	p := b.Page
	sec := markupOf(p, panelID)
	if sec == nil || sec.Kind != baseline.TypeSectionV1 || sec.Start != "sp:0:fields" || sec.End != "empty:sp:2:none" {
		t.Fatalf("panel section = %+v, markup %+v", sec, p.Markup)
	}
	for i, want := range []bool{false, true, true} {
		part := markupOf(p, "sp:"+string(rune('0'+i))+":part")
		pv, _, _ := vocab.DecodeGroupV1(part.Props)
		if part.Parent != panelID || pv.Collapsed != want {
			t.Errorf("part %d = %+v %+v", i, part, pv)
		}
	}
	facts := block(p, "sp:0:fields")
	ev, _, _ := baseline.DecodeEntryV1(facts.Props)
	if len(ev.Fields) != 4 || ev.Fields[1].Value != "Zero" || ev.Fields[2].Value != "Encrypted" || ev.Fields[3].Value != "None" {
		t.Errorf("facts = %+v", ev.Fields)
	}
	if r := block(p, "sp:1:concept:c1"); r == nil || r.Label != "Concept one" {
		t.Errorf("related row = %+v", r)
	}
	if e := block(p, "empty:sp:2:none"); e == nil || e.Label != "Nothing yet" {
		t.Errorf("empty section = %+v", e)
	}
	// A create form reads no panel.
	if c := formBuild(t, f, testConfig(), context.Background(), "/form/new_ticket"); markupOf(c.Page, panelID) != nil {
		t.Error("a create form has a side panel")
	}
}
