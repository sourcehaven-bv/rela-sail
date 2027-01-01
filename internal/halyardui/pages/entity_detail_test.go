package pages

import (
	"net/url"
	"slices"
	"testing"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	"github.com/sourcehaven-bv/halyard/go/domain/page"
)

func TestRecordDetailProjection(t *testing.T) {
	r, err := New(autoAPI())
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{Types: map[string]sailconf.TypeStyle{"ticket": {Detail: []sailconf.DetailField{
			{Property: "status", Place: "summary", Edit: true},
			{Property: "due", Place: "summary", HideEmpty: true},
			{Property: "points", Place: "quick"},
			{Property: "done", Place: "section", Section: "Progress", Collapsed: true, Edit: true},
			{Property: "labels", Place: "edit"},
			{Property: "unknown", Place: "summary", Edit: true},
		}}}}
	})
	tg, _ := ParseTarget("/entity/ticket/TKT-1")
	result, err := r.Build(t.Context(), testConfig(), tg)
	if err != nil {
		t.Fatal(err)
	}
	p := result.Page
	if err := page.Validate(p); err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, b := range p.Blocks {
		if b.Type != vocab.TypeRecordV1 {
			continue
		}
		record, problems, ok := vocab.DecodeRecordV1(b.Props)
		if !ok {
			t.Fatal(problems)
		}
		for _, f := range record.Fields {
			if f.Field == "" {
				continue
			}
			seen[f.Field] = b.ID
		}
		if b.ID == entityBlock && !slices.Contains(p.Classes[b.Class].Edit, "status") {
			t.Fatal("missing summary action")
		}
		if b.ID == "detail:quick" && slices.Contains(p.Classes[b.Class].Edit, "points") {
			t.Fatal("read-only quick value is editable")
		}
	}
	if seen["status"] != entityBlock || seen["points"] != "detail:quick" || seen["done"] != "detail:section:0" || seen["unknown"] != "" || seen["labels"] != "" || seen["due"] != "" {
		t.Fatal(seen)
	}
	group := markupOf(p, "tab:detail:section:0")
	if group == nil || group.Label != "Progress" || group.Props["collapsed"] != true {
		t.Fatal(group)
	}
}

func TestDetailEmptyRelation(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		v := testView(testEntity())
		for _, section := range []v1.ViewSection{
			{SectionID: "default", Source: "affects", Display: "cards", IsEmpty: true},
			{SectionID: "custom", Source: "affects", Display: "cards", IsEmpty: true, EmptyMessage: "Add a link"},
			{SectionID: "partial", Source: "affects", Display: "cards", IsEmpty: true, Incomplete: true},
		} {
			section.Heading = section.SectionID
			v.Sections = append(v.Sections, section)
		}
		return v, nil
	}
	r, err := New(f)
	if err != nil {
		t.Fatal(err)
	}
	r.SetSail(func() *sailconf.Config {
		return &sailconf.Config{Types: map[string]sailconf.TypeStyle{"ticket": {Detail: []sailconf.DetailField{{Property: "status", Place: "summary"}}}}}
	})
	tg, _ := ParseTarget("/entity/ticket/TKT-1")
	result, err := r.Build(t.Context(), testConfig(), tg)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.Validate(result.Page); err != nil {
		t.Fatal(err)
	}
	if block(result.Page, "empty:tab:default") != nil || markupOf(result.Page, "tab:default") != nil {
		t.Fatal("default empty relation still shown")
	}
	for _, key := range []string{"custom", "partial"} {
		if block(result.Page, "empty:tab:"+key) == nil {
			t.Errorf("lost %s relation feedback", key)
		}
	}
}
