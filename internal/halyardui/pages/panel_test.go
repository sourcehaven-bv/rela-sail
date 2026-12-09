package pages

import (
	"context"
	"strings"
	"testing"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

func hasInspector(t *testing.T, name string, b Built) {
	t.Helper()
	for _, r := range b.Page.Regions {
		if r.ID == InspectorRegion && r.Type == InspectorType {
			return
		}
	}
	t.Errorf("%s regions = %+v, want the inspector", name, b.Page.Regions)
}

// A list row opens its item in the inspector, marked as a panel page.
func TestPanel_ListRowOpensInInspector(t *testing.T) {
	rest := "/api/v1/tickets?field_verdicts=flag&list_id=t&per_page=2&sort=title"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		rest: v1.ListResponse{Data: []v1.Entity{ticketRow("T-1", "open", true)}, Meta: v1.ListMeta{Total: 1, Page: 1, PerPage: 2}},
	}}
	b := build(t, api, listCfg(), "/list/t?sort=title")
	o := act(b.Page, "open")
	if o == nil || o.Region != InspectorRegion || o.To != "/entity/ticket/{id}?panel=1" {
		t.Errorf("row open = %+v", o)
	}
	hasInspector(t, "list", b)
}

// The views' block opens (calendar, timeline, sankey) keep the space and
// as_of and open in the inspector.
func TestPanel_ViewOpensKeepSpaceAndAsOf(t *testing.T) {
	tg := Target{Space: "iso", Read: source.Read{AsOf: "2026-01-01"}}
	acts := viewOpenActions(LangEN, tg, map[string]string{"t:risico": "risico"})
	if len(acts) != 1 || acts[0].Region != InspectorRegion ||
		acts[0].To != "/s/iso/entity/risico/{id}?as_of=2026-01-01&panel=1" {

		t.Errorf("view opens = %+v", acts)
	}
}

// A page opened in the inspector offers Open as page: the same path,
// with its as_of, without the panel mark. A screen does not.
func TestPanel_OpenAsPage(t *testing.T) {
	f := newFakeAPI()
	b := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1?as_of=2026-01-01&panel=1")
	a := actionByID(b.Page, "open-page")
	if a == nil || a.Region != "" || a.To != "/entity/ticket/TKT-1?as_of=2026-01-01" || a.Label != "Open as page" {
		t.Errorf("open as page = %+v", a)
	}
	b = entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1")
	if actionByID(b.Page, "open-page") != nil {
		t.Error("a screen offers Open as page")
	}
	in := openAsPage(LangNL, Target{Space: "iso", Segs: []string{"entity", "maatregel", "M 1"}})
	if in.To != "/s/iso/entity/maatregel/M%201" || in.Label != "Openen als pagina" {
		t.Errorf("open as page in a space = %+v", in)
	}
}

// The Create menu is named in the interface language: no English "Create"
// beside "Nieuw" on a Dutch page.
func TestCreateMenuInDutch(t *testing.T) {
	ctx := WithLang(WithPrincipal(context.Background(), "user:ann"), LangNL)
	b := entityBuild(t, r9API(), testConfig(), ctx, "/s/team/entity/ticket/TKT-1")
	n := 0
	for _, a := range b.Page.Actions {
		if strings.HasPrefix(a.ID, "create:") {
			n++
			if a.Props["menu"] != "Aanmaken" {
				t.Errorf("%s menu = %v, want Aanmaken", a.ID, a.Props["menu"])
			}
		}
	}
	if n == 0 {
		t.Fatal("no Create menu entry")
	}
}
