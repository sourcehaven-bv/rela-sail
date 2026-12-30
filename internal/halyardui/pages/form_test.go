package pages

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

func input(a *halyard.Action, name string) *formInput {
	ins := formInputs(a)
	for i := range ins {
		if ins[i].Name == name {
			return &ins[i]
		}
	}
	return nil
}

func TestForm_CreateShape(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_templates/ticket"] = func(url.Values, map[string]any) (any, error) {
		return []template{{Name: "bug_report", Content: "## Steps"}}, nil
	}
	ctx := context.Background()
	b := formBuild(t, f, testConfig(), ctx, "/form/new_ticket")
	save := formAct(b, "save")
	if save == nil || save.Label != "Create" {
		t.Fatalf("form page = %+v", b.Page)
	}
	if in := input(save, "p:status"); in != nil {
		t.Errorf("hidden field offered: %+v", in)
	}
	if in := input(save, "f:proof"); in == nil || in.Type != "file" {
		t.Errorf("file input = %+v", in)
	}
	if in := input(save, "r+:affects"); in == nil || in.Type != "relation" || in.Source != "/pick/concept" {
		t.Errorf("many relation input = %+v", in)
	}
	if in := input(save, "r:parent"); in == nil || in.Type != "relation" || in.Source != "/pick/ticket" {
		t.Errorf("single relation input = %+v", in)
	}
	if in := input(save, inContent); in == nil || in.Format != formatMarkdown {
		t.Errorf("body input = %+v", in)
	}
	tb := formBuild(t, f, testConfig(), ctx, "/form/new_ticket?template=bug_report")
	if in := input(formAct(tb, "save"), inContent); in.Value != "## Steps" {
		t.Errorf("template body = %+v", in.Value)
	}
	// The inputs are blocks of one form, named by the title. Without a
	// description there is no introduction, which would only repeat the
	// title.
	if form := markupOf(b.Page, formID("save")); form == nil || form.Label != "New ticket" ||
		b.Page.Subject != "" || form.Start != b.Page.Blocks[0].ID || b.Page.Blocks[0].Type != "halyard.input@1" {
		t.Errorf("form markup = %+v, blocks %+v", form, b.Page.Blocks)
	}
	// A description opens the form as its introduction.
	cfg := testConfig()
	nf := cfg.Forms["new_ticket"]
	nf.Description = "Report a bug."
	cfg.Forms["new_ticket"] = nf
	d := formBuild(t, f, cfg, ctx, "/form/new_ticket")
	if form := markupOf(d.Page, formID("save")); form == nil || d.Page.Subject != formBlock ||
		d.Page.Blocks[0].ID != formBlock || form.Start != d.Page.Blocks[1].ID {
		t.Errorf("form with description = %+v, blocks %+v", form, d.Page.Blocks)
	}
}

// TestForm_SetPrefill pins that `set_<property>` presets a property of the
// type, as a board lane's create does, and that an unknown key is ignored.
func TestForm_SetPrefill(t *testing.T) {
	b := formBuild(t, newFakeAPI(), testConfig(), context.Background(), "/form/new_ticket?set_title=Hi&set_nope=x")
	save := formAct(b, "save")
	if in := input(save, "p:title"); in == nil || in.Value != "Hi" {
		t.Errorf("title = %+v", in)
	}
	if in := input(save, "p:nope"); in != nil {
		t.Errorf("unknown property offered: %+v", in)
	}
}

func TestForm_CreateSubmit(t *testing.T) {
	f := newFakeAPI()
	var created map[string]any
	dry := 0
	f.handlers["POST /api/v1/tickets"] = func(q url.Values, body map[string]any) (any, error) {
		if q.Get("dry_run") == "true" {
			dry++
			return v1.Entity{Warnings: []v1.Warning{{Code: "w", Path: "/properties/points", Detail: "Points look high."}}}, nil
		}
		created = body
		return v1.Entity{ID: "TKT-9"}, nil
	}
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := formBuild(t, f, testConfig(), ctx, "/form/new_ticket")
	values := map[string]any{"p:title": "New", "p:points": 13.0, "r+:affects": "concept:c1", "r:parent": "ticket:TKT-0",
		inContent: "Body"}
	out := submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: values})
	if out.Outcome != halyard.Refused || out.Refused[0].Detail != "Points look high." || created != nil {
		t.Fatalf("dry-run warning = %+v, want it refused with the warning", out)
	}
	eve := WithPrincipal(context.Background(), "user:eve")
	if out := submit(t, eve, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: values}); out.Outcome != halyard.Refused || created != nil {
		t.Fatalf("another user's resend = %+v, want warned again", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: values})
	if out.Outcome != halyard.Stored || out.To != "" || out.Focus != "TKT-9" || dry != 2 {
		t.Fatalf("create = %+v", out)
	}
	if json0(created) != `{"content":"Body","properties":{"points":13,"status":"open","title":"New"},`+
		`"relations":{"affects":{"data":[{"id":"c1","type":"concept"}]},"parent":{"data":[{"id":"TKT-0","type":"ticket"}]}}}` {

		t.Errorf("create body = %s", json0(created))
	}
	values["r:parent"] = "concept:c1"
	out = submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: values})
	if out.Outcome != halyard.Refused || out.Refused[0].Detail != errRelationTarget {
		t.Errorf("wrong target type = %+v", out)
	}
	values["r:parent"] = "ticket:TKT-0"
	for _, status := range []int{http.StatusNotFound, http.StatusForbidden, http.StatusUnprocessableEntity} {
		f.handlers["POST /api/v1/tickets"] = func(url.Values, map[string]any) (any, error) {
			e := &source.APIError{Status: status}
			if status == http.StatusUnprocessableEntity {
				e.Errors = []v1.FieldError{{Message: "no such target \"TKT-0\"", Source: v1.ErrorSource{Pointer: "/relations/parent"}}}
			}
			return nil, e
		}
		out = submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: values})
		if out.Outcome != halyard.Refused || len(out.Refused) != 2 || out.Refused[0].Detail != errRelationTarget ||
			strings.Contains(out.Refused[0].Detail, "TKT-0") {

			t.Errorf("rela %d on relation target = %+v, want the uniform invalid problem", status, out)
		}
	}
}

func TestForm_Upload(t *testing.T) {
	f := newFakeAPI()
	f.handlers["POST /api/v1/tickets"] = func(q url.Values, _ map[string]any) (any, error) { return v1.Entity{ID: "TKT-9"}, nil }
	ann := WithPrincipal(context.Background(), "user:ann")
	id, err := Upload(ann, "proof.txt", "text/plain", bytes.NewReader([]byte("hello")), 5)
	if err != nil || len(id) < 22 {
		t.Fatalf("Upload = %q %v", id, err)
	}
	if _, err := Upload(ann, "big", "", bytes.NewReader(nil), MaxUpload+1); !errors.Is(err, server.ErrTooLarge) {
		t.Errorf("large upload = %v", err)
	}
	b := formBuild(t, f, testConfig(), ann, "/form/new_ticket")
	eve := WithPrincipal(context.Background(), "user:eve")
	values := map[string]any{"p:title": "New", "f:proof": id}
	out := submit(t, eve, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: values})
	if out.Outcome != halyard.Refused || out.Refused[0].Path != "/values/f:proof" || len(f.files) != 0 {
		t.Fatalf("another user's upload id = %+v", out)
	}
	out = submit(t, ann, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: values})
	if out.Outcome != halyard.Stored || len(f.files) != 1 ||
		f.files[0] != "PUT /api/v1/tickets/TKT-9/_attachments/proof file proof.txt hello" {

		t.Fatalf("attach = %+v %v", out, f.files)
	}
	if _, ok := uploads.get("user:ann", id); ok {
		t.Error("upload id not used up")
	}
}

func TestForm_ReusedCreateFormTitle(t *testing.T) {
	ctx := context.Background()
	f := newFakeAPI()
	cfg := testConfig()
	for path, want := range map[string]string{
		"/form/new_ticket":        "New ticket",
		"/form/new_ticket/TKT-1":  "Edit Ticket",
		"/form/edit_ticket/TKT-1": "Edit ticket",
	} {
		if page := formBuild(t, f, cfg, ctx, path).Page; page.Title != want {
			t.Errorf("%s title = %q, want %q", path, page.Title, want)
		}
	}
}

func TestForm_Edit(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/tickets/TKT-1/relations"] = func(url.Values, map[string]any) (any, error) {
		return map[string][]relTarget{"affects": {{Type: "concept", ID: "c1", Direction: "outgoing"}}}, nil
	}
	ctx := context.Background()
	b := formBuild(t, f, testConfig(), ctx, "/form/edit_ticket/TKT-1")
	save := formAct(b, "save")
	if save == nil || save.Label != "Save" {
		t.Fatalf("edit form = %+v", b.Page)
	}
	if in := input(save, "p:title"); in.Value != "One" {
		t.Errorf("title = %+v", in)
	}
	if in := input(save, "p:status"); len(in.Choices) != 2 {
		t.Errorf("status choices = %+v, want current and allowed transition", in.Choices)
	}
	if in := input(save, "r:affects"); in == nil || in.Type != "multichoice" || in.Choices[0].Label != "Concept one" {
		t.Errorf("kept targets = %+v", in)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{
		"p:title": "Uno", "p:status": "open", "r:affects": []any{}, "r+:affects": "concept:c3"}})
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if out.Outcome != halyard.Stored || !out.Dismiss || json0(c.body) != `{"preconditions":{"properties":{"status":"vs","title":"vt"}},`+
		`"properties":{"status":"open","title":"Uno"},"relations":{"affects":{"add":[{"id":"c3","type":"concept"}],`+
		`"remove":[{"id":"c1","type":"concept"}]}}}` {

		t.Errorf("edit = %+v %s", out, json0(c.body))
	}
	g := formBuild(t, f, testConfig(), ctx, "/edit/ticket/TKT-1")
	if formAct(g, "save") == nil || input(formAct(g, "save"), "p:secret") != nil {
		t.Errorf("generated edit form = %+v", formAct(g, "save"))
	}
}

func TestForm_WizardAndDuplicate(t *testing.T) {
	f := newFakeAPI()
	var created map[string]any
	f.handlers["POST /api/v1/tickets"] = func(q url.Values, body map[string]any) (any, error) {
		if q.Get("dry_run") == "" {
			created = body
		}
		return v1.Entity{ID: "TKT-9"}, nil
	}
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := formBuild(t, f, testConfig(), ctx, "/form/wizard")
	a := formAct(b, "save")
	if a.Label != "Create" || input(a, "p:title") == nil || input(a, "p:points") == nil || input(a, "p:title").Help != "A short name." {
		t.Fatalf("wizard = %+v, want its steps as one form", a)
	}
	// Each step is a section of the form, headed by its title.
	var steps []string
	for _, m := range b.Page.Markup {
		if m.Parent == formID("save") {
			steps = append(steps, m.Label+":"+m.Start)
		}
	}
	if !slices.Equal(steps, []string{"One:form:save:p:title", "Two:form:save:p:points"}) {
		t.Errorf("wizard steps = %v", steps)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{"p:title": "W", "p:points": 2.0}})
	if out.Outcome != halyard.Stored || json0(created["properties"]) != `{"points":2,"title":"W"}` {
		t.Errorf("create = %+v %v", out, created)
	}
	d := formBuild(t, f, testConfig(), ctx, "/new/ticket?copy=TKT-1")
	if in := input(formAct(d, "save"), "p:title"); in.Value != "One" {
		t.Errorf("duplicate title = %+v", in.Value)
	}
}

func TestPick(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_search"] = func(q url.Values, _ map[string]any) (any, error) {
		if q.Get("q") != "con" || q.Get("type") != "concept" {
			t.Errorf("search = %v", q)
		}
		return v1.ListResponse{Data: []v1.Entity{{ID: "c1", Type: "concept", Title: "Concept one"}}}, nil
	}
	f.handlers["GET /api/v1/tickets"] = func(url.Values, map[string]any) (any, error) {
		return v1.ListResponse{Data: []v1.Entity{{ID: "TKT-1", Type: "ticket", Title: "One"}}}, nil
	}
	ctx := context.Background()
	// Every block is a choice: no search input, no actions.
	b := entityBuild(t, f, nil, ctx, "/pick/concept?q=con")
	if b.Page.Lens != vocab.TypeTableV1 || len(b.Page.Blocks) != 1 || b.Page.Blocks[0].ID != "concept:c1" ||
		b.Page.Blocks[0].Label != "Concept one" || len(b.Page.Actions) != 0 || len(b.Page.Markup) != 0 {

		t.Errorf("pick = %+v", b.Page)
	}
	b = entityBuild(t, f, nil, ctx, "/pick/ticket,concept")
	if len(contentBlocks(b.Page)) != 1 || contentBlocks(b.Page)[0].ID != "ticket:TKT-1" {
		t.Errorf("pick without q = %+v", contentBlocks(b.Page))
	}
	f.handlers["GET /api/v1/_search"] = func(url.Values, map[string]any) (any, error) { return v1.ListResponse{}, nil }
	if b = entityBuild(t, f, nil, ctx, "/pick/concept?q=zzz"); len(b.Page.Blocks) != 0 {
		t.Errorf("pick without matches = %+v, want no choices", b.Page.Blocks)
	}
	many := strings.TrimSuffix(strings.Repeat("ticket,", 16), ",")
	if b = entityBuild(t, f, nil, ctx, "/pick/"+many); b.Page == nil {
		t.Errorf("pick of 16 types has no page")
	}
	router, _ := New(f)
	tg, _ := ParseTarget("/pick/" + strings.TrimSuffix(strings.Repeat("ticket,", maxPickTypes+1), ","))
	if _, err := router.Build(ctx, nil, tg); !errors.Is(err, server.ErrNotFound) {
		t.Errorf("too many types = %v", err)
	}
	tg, _ = ParseTarget("/pick/nosuch")
	if _, err := router.Build(ctx, nil, tg); !errors.Is(err, server.ErrNotFound) {
		t.Errorf("unknown type = %v", err)
	}
}

func TestQuick(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_assign"] = func(url.Values, map[string]any) (any, error) {
		return assignValues{EntityType: "ticket", Properties: map[string]any{"points": 1.0},
			Relations: map[string]relationsUpdate{"parent": {Add: []v1.ResourceIdentifier{{Type: "ticket", ID: "TKT-0"}}}}}, nil
	}
	f.handlers["POST /api/v1/tickets"] = func(url.Values, map[string]any) (any, error) { return v1.Entity{ID: "TKT-9"}, nil }
	cfg := testConfig()
	cfg.App.QuickEntry = &v1.QuickEntry{Form: "new_ticket", List: "open"}
	ctx := context.Background()
	b := entityBuild(t, f, cfg, ctx, "/quick")
	save := formAct(b, "save")
	if b.Page.Title != "Quick entry" || input(save, "p:points").Value != 1.0 || input(save, "r:parent").Value != "ticket:TKT-0" {
		t.Fatalf("quick = %+v", save)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"),
		Values: map[string]any{"p:title": "Q"}})
	if out.Outcome != halyard.Stored || out.To != "/quick" || len(out.Warnings) != 0 {
		t.Errorf("quick save = %+v", out)
	}
}

func TestHelpAndConvert(t *testing.T) {
	f := newFakeAPI()
	f.handlers["POST /api/v1/_conversions/tobug/preflight"] = func(url.Values, map[string]any) (any, error) {
		return v1.ConversionPreview{TargetType: "concept", Required: []string{"title"}, RelationsToDrop: []string{"parent"}}, nil
	}
	f.handlers["POST /api/v1/_conversions/tobug"] = func(_ url.Values, body map[string]any) (any, error) {
		return map[string]any{"entity_id": "c9"}, nil
	}
	ctx := WithPrincipal(context.Background(), "user:ann")
	h := entityBuild(t, f, nil, ctx, "/help/ticket")
	tx, _, _ := vocab.DecodeTextV1(contentBlocks(h.Page)[0].Props)
	if !strings.Contains(tx.Markdown, "Work to do.") || !strings.Contains(tx.Markdown, "To do") {
		t.Errorf("help = %q", tx.Markdown)
	}
	entity := entityBuild(t, f, nil, ctx, "/entity/ticket/TKT-1")
	preview := submit(t, ctx, entity, halyard.Submit{Action: "convert:tobug"})
	if preview.Intent != "task" || !strings.HasPrefix(preview.To, "/convert/tobug/ticket/TKT-1?preview=") {
		t.Fatalf("preview = %+v", preview)
	}
	c := formBuild(t, f, nil, ctx, preview.To)
	conv := formAct(c, "convert")
	if conv == nil || input(conv, "p:title") == nil || input(conv, "confirm") != nil ||
		conv.Weight != "danger" || !strings.Contains(conv.Confirm, "parent") {
		t.Fatalf("convert = %+v", c.Page)
	}
	out := submit(t, ctx, c, halyard.Submit{Action: "convert", Subject: formID("convert"),
		Values: map[string]any{"p:title": "T"}})
	if out.Outcome != halyard.Stored || out.To != "/entity/concept/c9" {
		t.Errorf("convert = %+v", out)
	}
	if body := f.last("POST", "/api/v1/_conversions/tobug").body; json0(body) != `{"drop_relations":["parent"],"properties":{"title":"T"},"source_id":"TKT-1"}` {
		t.Errorf("convert body = %s", json0(body))
	}
	router, _ := New(f)
	tg, _ := ParseTarget("/convert/nosuch/ticket/TKT-1")
	if _, err := router.Build(ctx, nil, tg); !errors.Is(err, server.ErrNotFound) {
		t.Errorf("unknown conversion = %v", err)
	}
}

// TestFormTasks pins how actions with forms reach the user (core 6.5):
// Edit and Duplicate open their form pages as tasks; a field action opens
// the action form page; a block submit without values is refused with
// needs_input and that page. Each form page dismisses itself once stored.
func TestFormTasks(t *testing.T) {
	f := newFakeAPI()
	f.handlers["POST /api/v1/tickets"] = func(url.Values, map[string]any) (any, error) { return v1.Entity{ID: "TKT-9"}, nil }
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	edit := actionByID(b.Page, "edit")
	if edit == nil || edit.Kind != halyard.KindOpen || edit.Intent != "task" || edit.Prefetch != halyard.PrefetchIntent ||
		edit.Weight != "main" || edit.To != "/form/edit_ticket/TKT-1" {
		t.Fatalf("edit = %+v", edit)
	}
	e := formBuild(t, f, testConfig(), ctx, edit.To)
	save := actionByID(e.Page, "save")
	form := markupOf(e.Page, formID("save"))
	if save == nil || save.Scope.Level != halyard.LevelMarkup || save.Label != "Save" || form == nil ||
		form.Label != "Edit ticket" || form.V["p:title"] != "vt" || !slices.Contains(save.Touches, "p:title") {
		t.Fatalf("edit form = %+v %+v", save, form)
	}
	if e.Page.Blocks[0].ID == formBlock {
		t.Errorf("edit form opens with an empty introduction: %+v", e.Page.Blocks[0])
	}
	if in := input(formAct(e, "save"), "p:title"); in == nil || in.Value != "One" {
		t.Fatalf("title input = %+v", in)
	}
	out := submit(t, ctx, e, halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{"p:title": "Uno"},
		Preconditions: map[string]string{"p:title": "old"}})
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if out.Outcome != halyard.Stored || !out.Dismiss || c == nil ||
		c.body["preconditions"].(map[string]any)["properties"].(map[string]any)["title"] != "old" {
		t.Fatalf("edit submit = %+v %+v", out, c)
	}
	dup := actionByID(b.Page, "duplicate")
	if dup == nil || dup.Kind != halyard.KindOpen || dup.Intent != "task" {
		t.Fatalf("duplicate = %+v", dup)
	}
	d := formBuild(t, f, testConfig(), ctx, dup.To)
	out = submit(t, ctx, d, halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{"p:title": "Copy"}})
	// A duplicate opens the copy (R16).
	if out.Outcome != halyard.Stored || !out.Dismiss || out.To != "/entity/ticket/TKT-9" ||
		len(out.Warnings) != 0 {
		t.Errorf("duplicate submit = %+v", out)
	}

	router, _ := New(f)
	// The header's title keeps its field action and form page.
	st := actionByID(b.Page, "set:title")
	if st == nil || st.Kind != halyard.KindOpen || st.Scope.Level != halyard.LevelField || st.Intent != "task" {
		t.Fatalf("set:title = %+v", st)
	}
	sf := actForm(t, ctx, router, testConfig(), st, entityBlock)
	ins := inputsOf(sf.Page, formAction(t, sf))
	if len(ins) != 1 || ins[0].Name != "value" || ins[0].Type != "text" || markupOf(sf.Page, actFormID).V["title"] != "vt" {
		t.Fatalf("title form = %+v", sf.Page)
	}
	// An edit saves, and the form opens with its input: an introduction
	// without help would only repeat the title.
	if a := formAction(t, sf); a.Label != "Save" || sf.Page.Blocks[0].Type != "halyard.input@1" {
		t.Errorf("title form = %+v, blocks %+v", a, sf.Page.Blocks)
	}
	out = submit(t, ctx, sf, halyard.Submit{Action: "set:title", Subject: actFormID, Values: map[string]any{"value": "Two"},
		Preconditions: map[string]string{"title": "vt"}})
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); out.Outcome != halyard.Stored || !out.Dismiss || out.Frame != nil ||
		json0(c.body["properties"]) != `{"title":"Two"}` {
		t.Fatalf("title submit = %+v %+v", out, c.body)
	}

	out = submit(t, ctx, b, halyard.Submit{Action: "body", Subject: bodyBlock})
	if out.Outcome != halyard.Refused || len(out.Refused) != 1 || out.Refused[0].Code != halyard.CodeNeedsInput ||
		!strings.HasPrefix(out.To, "/act?") {
		t.Fatalf("body without values = %+v", out)
	}
	tg, _ := ParseTarget(out.To)
	bf, err := router.Build(ctx, testConfig(), tg)
	if err != nil {
		t.Fatal(err)
	}
	if ins := inputsOf(bf.Page, formAction(t, bf)); len(ins) != 1 || ins[0].Name != "content" || ins[0].Format != formatMarkdown {
		t.Fatalf("body form = %+v", bf.Page)
	}
	if a, form := formAction(t, bf), markupOf(bf.Page, actFormID); a.Label != "Save" || len(bf.Page.Blocks) != 1 ||
		form.Label != bf.Page.Title || bf.Page.Title != "Edit description" {
		t.Errorf("body form = %+v %+v, blocks %+v", a, form, bf.Page.Blocks)
	}
	out = submit(t, ctx, bf, halyard.Submit{Action: "body", Subject: actFormID, Values: map[string]any{"content": "new"},
		Preconditions: map[string]string{"content": "vc"}})
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); out.Outcome != halyard.Stored || !out.Dismiss || c.body["content"] != "new" {
		t.Fatalf("body submit = %+v %+v", out, c.body)
	}

	// The action form page of an action the subject does not offer is not
	// found.
	tg, _ = ParseTarget("/act?on=%2Fentity%2Fticket%2FTKT-1&a=set%3Asecret&s=props%3As0&f=secret")
	if _, err := router.Build(ctx, testConfig(), tg); !errors.Is(err, server.ErrNotFound) {
		t.Errorf("act form of an unoffered action = %v, want ErrNotFound", err)
	}
}

// markupOf is markup id of p; nil for none.
func markupOf(p *halyard.Page, id string) *halyard.Markup {
	for i := range p.Markup {
		if p.Markup[i].ID == id {
			return &p.Markup[i]
		}
	}
	return nil
}

func TestFormPlaceholder(t *testing.T) {
	cfg := testConfig()
	for i, field := range cfg.Forms["new_ticket"].Fields {
		if field.Property == "title" {
			cfg.Forms["new_ticket"].Fields[i].Placeholder = "Example title"
			cfg.Forms["new_ticket"].Fields[i].Help = "Keep it short"
		}
	}
	b := formBuild(t, newFakeAPI(), cfg, context.Background(), "/form/new_ticket")
	for _, block := range b.Page.Blocks {
		if block.ID == formID("save")+":p:title" {
			in, _, ok := baseline.DecodeInputV1(block.Props)
			if !ok || in.Placeholder != "Example title" || in.Help != "Keep it short" || in.Value != "" {
				t.Fatalf("title input = %+v, decoded = %v", in, ok)
			}
			return
		}
	}
	t.Fatal("missing title")
}

func TestConditionalSubmit(t *testing.T) {
	for _, policy := range []string{"no", "yes", "confirm", "unavailable", "required"} {
		t.Run(policy, func(t *testing.T) {
			ctx := context.Background()
			f := newFakeAPI()
			cfg := testConfig()
			field := &cfg.Forms["edit_ticket"].Fields[0]
			field.VisibleWhen = bothConditions("form.status == 'open'", "form.status != 'closed'")
			field.ClearWhenHidden = policy
			values := map[string]any{"p:title": "edited", "p:status": "closed"}
			if policy == "unavailable" {
				field.VisibleWhen = "form.secret == 'yes'"
				field.ClearWhenHidden = "yes"
			}
			if policy == "required" {
				field.RequiredWhen = "form.status == 'open'"
				values["p:title"] = ""
				values["p:status"] = "open"
			}
			b := formBuild(t, f, cfg, ctx, "/form/edit_ticket/TKT-1")
			if policy != "unavailable" {
				rules, ok := actionByID(b.Page, "save").Props["halyard-components.conditions"].(draftRules)
				if !ok || rules.Prefix != "p:" || len(rules.Rules) == 0 || rules.Rules[0].Name != "p:title" {
					t.Fatalf("missing shared draft rules: %+v", rules)
				}
			}
			send := func() *halyard.Outcome {
				return submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"), Values: values})
			}
			out := send()
			if policy == "confirm" || policy == "required" {
				if out.Outcome == halyard.Stored || f.last("PATCH", "/api/v1/tickets/TKT-1") != nil {
					t.Fatalf("missing refusal %+v", out)
				}
				if policy == "required" {
					return
				}
				values["clear:title"] = true
				out = send()
			}
			if out.Outcome != halyard.Stored {
				t.Fatalf("save %+v", out)
			}
			body := json0(f.last("PATCH", "/api/v1/tickets/TKT-1").body)
			if strings.Contains(body, "edited") != (policy == "unavailable") || strings.Contains(body, `"properties_unset":["title"]`) != (policy == "yes" || policy == "confirm") {
				t.Errorf("patch %s", body)
			}
		})
	}
}

func TestPickerPages(t *testing.T) {
	f := newFakeAPI()
	for _, path := range []string{"tickets", "_search"} {
		f.handlers["GET /api/v1/"+path] = func(q url.Values, _ map[string]any) (any, error) {
			if q.Get("page") == "2" {
				return v1.ListResponse{Data: []v1.Entity{{Type: "ticket", ID: "T-2"}}}, nil
			}
			return v1.ListResponse{Meta: v1.ListMeta{HasMore: true}, Data: []v1.Entity{{Type: "ticket", ID: "T-1"}}}, nil
		}
	}
	for _, path := range []string{"/pick/ticket", "/pick/ticket?q=t"} {
		b := entityBuild(t, f, nil, t.Context(), path)
		if len(b.Page.Blocks) != 2 || b.Page.Blocks[1].ID != "ticket:T-2" {
			t.Fatal(path, b.Page.Blocks)
		}
	}
}

func TestEditRelationSnapshot(t *testing.T) {
	f := newFakeAPI()
	ctx := context.Background()
	f.handlers["GET /api/v1/tickets/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		e := testEntity()
		e.Versions.Relations = "both"
		return e, nil
	}
	f.handlers["GET /api/v1/tickets/TKT-1/relations"] = func(url.Values, map[string]any) (any, error) {
		return map[string][]relTarget{"affects": {{Type: "concept", ID: "c1"}, {Type: "concept", ID: "c2"}}}, nil
	}
	b := formBuild(t, f, testConfig(), ctx, "/form/edit_ticket/TKT-1")
	v := markupByID(b.Page, formID("save")).V
	if v["r:affects"] != "both" || v["r+:affects"] != "both" {
		t.Fatalf("relation versions = %v", v)
	}
	s := halyard.Submit{Action: "save", Subject: formID("save"), Values: map[string]any{"p:title": "New", "r:affects": []any{"concept:c1"}}}
	for _, token := range []string{"one", ""} {
		s.Preconditions = map[string]string{"r:affects": token}
		out := submit(t, ctx, b, s)
		if len(out.Refused) == 0 || out.Refused[0].Code != halyard.CodeStale || f.last("PATCH", "") != nil {
			t.Fatalf("stale edit = %+v", out)
		}
	}
	s.Preconditions = v
	out := submit(t, ctx, b, s)
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if out.Outcome != halyard.Stored || c == nil || !strings.Contains(json0(c.body["preconditions"]), `"relations":"both"`) ||
		json0(c.body["relations"]) != `{"affects":{"remove":[{"id":"c2","type":"concept"}]}}` {
		t.Fatalf("explicit removal = %+v, %+v", out, c)
	}
}

func TestStagedFileWarnings(t *testing.T) {
	w := formWrite{files: map[string]string{"cover": "staged"}}
	warnings := []v1.Warning{
		{Code: "required_property_unset", Path: "/properties/cover"},
		{Code: "invalid_value", Path: "/properties/cover"},
		{Code: "required_property_unset", Path: "/properties/title"},
	}
	got := w.createWarnings(warnings)
	if len(got) != 2 || got[0].Code != "invalid_value" || got[1].Path != "/properties/title" {
		t.Fatalf("unexpected warnings %v", got)
	}
}
