package pages

import (
	"context"
	"net/url"
	"slices"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

func blockIDs(p *halyard.Page) []string {
	ids := make([]string, 0, len(p.Blocks))
	for _, b := range p.Blocks {
		ids = append(ids, b.ID)
	}
	return ids
}

func TestEntityPage_TypeNotice(t *testing.T) {
	const notice = "This type is deprecated; use <b>X</b> instead."
	cases := []struct {
		name       string
		notice     string
		faceNotice bool
		want       []string
	}{
		{name: "absent", want: []string{entityBlock}},
		{name: "present", notice: notice, want: []string{entityBlock, typeNoticeBlock}},
		{name: "before face notice", notice: notice, faceNotice: true,
			want: []string{entityBlock, typeNoticeBlock, noticeBlock}},
		{name: "face notice only", faceNotice: true, want: []string{entityBlock, noticeBlock}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeAPI()
			d := f.schema.Entities["ticket"]
			d.Notice = tc.notice
			if tc.faceNotice {
				d.Faces = map[string]v1.FaceDef{"draft": {Label: "Concept", Messages: &v1.FaceMessages{Notice: "A {face}."}}}
				f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
					v := testView(testEntity())
					v.Entry.Self = "/api/v1/tickets/TKT-1@draft"
					return v, nil
				}
			}
			f.schema.Entities["ticket"] = d
			p := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1").Page
			ids := blockIDs(p)
			at := slices.Index(ids, entityBlock)
			if at < 0 || len(ids) < at+len(tc.want) || !slices.Equal(ids[at:at+len(tc.want)], tc.want) {
				t.Fatalf("blocks = %v, want %v after the subject", ids, tc.want)
			}
			if ok, code := vocab.CheckLens(p); !ok {
				t.Errorf("lens check = %s", code)
			}
			if tc.notice == "" {
				return
			}
			n := block(p, typeNoticeBlock)
			if n.Type != baseline.TypeEntryV1 || n.Label != tc.notice {
				t.Errorf("type notice = %+v", n)
			}
		})
	}
}

func TestForm_TypeNotice(t *testing.T) {
	const notice = "Ask the team before you add one."
	cases := []struct {
		name   string
		path   string
		notice string
	}{
		{name: "create present", path: "/new/ticket", notice: notice},
		{name: "create absent", path: "/new/ticket"},
		{name: "edit present", path: "/edit/ticket/TKT-1", notice: notice},
		{name: "edit absent", path: "/edit/ticket/TKT-1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeAPI()
			d := f.schema.Entities["ticket"]
			d.Notice = tc.notice
			f.schema.Entities["ticket"] = d
			ctx := WithPrincipal(context.Background(), "user:ann")
			p := formBuild(t, f, testConfig(), ctx, tc.path).Page
			n := block(p, typeNoticeBlock)
			if tc.notice == "" {
				if n != nil {
					t.Fatalf("unexpected type notice %+v", n)
				}
				return
			}
			if n == nil || n.Type != baseline.TypeEntryV1 || n.Label != tc.notice {
				t.Fatalf("type notice = %+v", n)
			}
			for _, b := range p.Blocks {
				if b.ID == typeNoticeBlock {
					break
				}
				if b.ID != formBlock {
					t.Errorf("block %q precedes the type notice", b.ID)
				}
			}
		})
	}
}

func TestPageHeader(t *testing.T) {
	text := func(id string) halyard.Block {
		return halyard.Block{ID: id, Type: vocab.TypeTextV1, Props: vocab.TextV1{Text: "x"}.Encode()}
	}
	entry := func(id string) halyard.Block {
		return halyard.Block{ID: id, Type: baseline.TypeEntryV1, Props: baseline.EntryV1{}.Encode()}
	}
	cases := []struct {
		name   string
		lens   string
		blocks []halyard.Block
		md     string
		want   []string
	}{
		{name: "absent", lens: vocab.TypeTableV1, blocks: []halyard.Block{text("lead:header"), entry("r")},
			want: []string{"lead:header", "r"}},
		{name: "blank", lens: vocab.TypeTableV1, md: " \n", blocks: []halyard.Block{entry("r")}, want: []string{"r"}},
		{name: "leads a view", lens: vocab.TypeTableV1, md: "**Hi**", blocks: []halyard.Block{text("lead:header"), entry("r")},
			want: []string{pageHeaderBlock, "lead:header", "r"}},
		{name: "after the subject", lens: vocab.TypeItemV1, md: "Hi", blocks: []halyard.Block{entry(entityBlock), entry("s")},
			want: []string{entityBlock, pageHeaderBlock, "s"}},
		{name: "after the notices", lens: vocab.TypeItemV1, md: "Hi",
			blocks: []halyard.Block{text("prompt"), entry(entityBlock), entry(typeNoticeBlock), entry(noticeBlock), entry("s")},
			want:   []string{"prompt", entityBlock, typeNoticeBlock, noticeBlock, pageHeaderBlock, "s"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &halyard.Page{Lens: tc.lens, Blocks: tc.blocks}
			if tc.lens == vocab.TypeItemV1 {
				p.Subject = entityBlock
			}
			pageHeader(LangEN, p, tc.md)
			if got := blockIDs(p); !slices.Equal(got, tc.want) {
				t.Fatalf("blocks = %v, want %v", got, tc.want)
			}
			if b := block(p, pageHeaderBlock); b != nil {
				tx, _, ok := vocab.DecodeTextV1(b.Props)
				if !ok || tx.Markdown != tc.md || b.Type != vocab.TypeTextV1 {
					t.Errorf("header = %+v", tx)
				}
			}
		})
	}
}

func TestTabs_PageHeader(t *testing.T) {
	cases := []struct {
		name   string
		header string
	}{
		{name: "present", header: "Plans for **this** week."},
		{name: "absent"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, cfg := calendarFixture()
			f.answers["/api/v1/_sidebar"] = v1.SidebarResponse{Pages: map[string]v1.SidebarPage{"up": {
				PageHeader: uiconf.PageHeader{Label: "Upcoming"},
				Tabs:       []v1.SidebarPageTab{{ID: "cal", Label: "Calendar", View: "calendar", Target: "cal"}}}}}
			cfg.Pages = map[string]uiconf.Page{"up": {PageHeader: uiconf.PageHeader{Label: "Upcoming", Header: tc.header}}}
			p := buildAt(t, f, cfg, "/p/up/cal?view=week&anchor=2026-03-11").Page
			viewCheckLens(t, p, vocab.TypeCalendarV1)
			b := block(p, pageHeaderBlock)
			if tc.header == "" {
				if b != nil {
					t.Fatalf("unexpected page header %+v", b)
				}
				return
			}
			if cb := contentBlocks(p); len(cb) == 0 || cb[0].ID != pageHeaderBlock {
				t.Fatalf("page header does not lead: %v", blockIDs(p))
			}
			if tx, _, _ := vocab.DecodeTextV1(b.Props); tx.Markdown != tc.header {
				t.Errorf("header = %+v", tx)
			}
			if p.Markup[0].Start == pageHeaderBlock {
				t.Error("page header is inside the tab")
			}
		})
	}
}
