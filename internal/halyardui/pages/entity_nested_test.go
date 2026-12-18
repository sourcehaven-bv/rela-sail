package pages

import (
	"context"
	"net/url"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

func markupByID(p *halyard.Page, id string) *halyard.Markup {
	for i := range p.Markup {
		if p.Markup[i].ID == id {
			return &p.Markup[i]
		}
	}
	return nil
}

func TestEntityPage_NestedTree(t *testing.T) {
	f := newFakeAPI()
	node := func(id string, kids ...v1.ViewTreeNode) v1.ViewTreeNode {
		return v1.ViewTreeNode{Entity: v1.ViewEntity{ID: id, Title: "Ticket " + id, Type: "ticket"}, Children: kids}
	}
	cut := node("B", node("B1", node("B1a")), node("B2"))
	cut.ChildCount, cut.HasMoreChildren = 5, true
	unknown := node("C")
	unknown.HasMoreChildren = true
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		v := testView(testEntity())
		v.Sections = append(v.Sections, v1.ViewSection{Heading: "Tree", SectionID: "tree", Display: "nested",
			Tree: []v1.ViewTreeNode{node("A"), cut, unknown}})
		return v, nil
	}
	p := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1").Page
	want := []struct {
		id, parent, start, end string
		collapsed              bool
		count                  int64
	}{
		{"n:r:tree:A", "tab:tree", "r:tree:A", "r:tree:A", false, 1},
		{"n:r:tree:B", "tab:tree", "r:tree:B", "r:tree:B2", false, 7},
		{"n:r:tree:B1", "n:r:tree:B", "r:tree:B1", "r:tree:B1a", true, 2},
		{"n:r:tree:C", "tab:tree", "r:tree:C", "r:tree:C", false, -1},
	}
	for _, w := range want {
		m := markupByID(p, w.id)
		if m == nil {
			t.Fatalf("no part %s in %+v", w.id, p.Markup)
		}
		pp, _, _ := vocab.DecodeGroupV1(m.Props)
		if m.Kind != vocab.TypeGroupV1 || m.Parent != w.parent || m.Start != w.start || m.End != w.end ||
			pp.Collapsed != w.collapsed || pp.Count != w.count {

			t.Errorf("part %s = %+v %+v", w.id, m, pp)
		}
	}
	if markupByID(p, "n:r:tree:B2") != nil || markupByID(p, "n:r:tree:B1a") != nil {
		t.Error("a leaf below the top is a row, not a part")
	}
	if b := block(p, "r:tree:B1a"); b == nil || b.Label != "Ticket B1a" {
		t.Errorf("leaf = %+v", b)
	}
	if ok, code := vocab.CheckLens(p); !ok {
		t.Errorf("CheckLens = %s", code)
	}
}
