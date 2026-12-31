package pages

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/domain/page"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// call is one request a entityFakeAPI got.
type call struct {
	method, path string
	body         map[string]any
}

// entityFakeAPI is a rela API of handlers keyed by "METHOD path" (path without
// query). It records every call.
type entityFakeAPI struct {
	mu       sync.Mutex
	schema   *v1.Schema
	handlers map[string]func(q url.Values, body map[string]any) (any, error)
	calls    []call
	files    []string
}

func (f *entityFakeAPI) Schema(context.Context) (*v1.Schema, error) { return f.schema, nil }

func (f *entityFakeAPI) Entity(context.Context, string, string, source.Read) (*v1.Entity, error) {
	return nil, errors.New("not used")
}

func (f *entityFakeAPI) PatchEntity(context.Context, string, string, source.Patch) (*v1.Entity, error) {
	return nil, errors.New("not used")
}

func (f *entityFakeAPI) Do(_ context.Context, method, path string, in, out any) error {
	p, rawQ, _ := strings.Cut(path, "?")
	q, _ := url.ParseQuery(rawQ)
	var body map[string]any
	if in != nil {
		b, _ := json.Marshal(in)
		_ = json.Unmarshal(b, &body)
	}
	f.mu.Lock()
	f.calls = append(f.calls, call{method: method, path: path, body: body})
	h := f.handlers[method+" "+p]
	if h == nil && method == http.MethodGet && strings.HasSuffix(p, "/relations") {
		h = func(url.Values, map[string]any) (any, error) { return map[string][]relTarget{}, nil }
	}
	f.mu.Unlock()
	if h == nil {
		return &source.APIError{Status: http.StatusNotFound}
	}
	res, err := h(q, body)
	if err != nil {
		return err
	}
	if out != nil && res != nil {
		b, _ := json.Marshal(res)
		return json.Unmarshal(b, out)
	}
	return nil
}

func (f *entityFakeAPI) DoMultipart(_ context.Context, method, path, field, filename string, data []byte, _ any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files = append(f.files, method+" "+path+" "+field+" "+filename+" "+string(data))
	return nil
}

func (f *entityFakeAPI) last(method, prefix string) *call {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].method == method && strings.HasPrefix(f.calls[i].path, prefix) {
			return &f.calls[i]
		}
	}
	return nil
}

//go:fix inline
func ptr[T any](v T) *T { return new(v) }

func testSchema() *v1.Schema {
	return &v1.Schema{
		Entities: map[string]v1.EntityType{
			"ticket": {Label: "Ticket", Plural: "tickets", Primary: "title", Description: "Work to do.", Commentable: true,
				Properties: map[string]v1.PropertyDef{
					"title":  {Type: "string", Required: true},
					"status": {Type: "status", Required: true},
					"points": {Type: "integer", Min: new(0)},
					"tags":   {Type: "string", List: true},
					"done":   {Type: "boolean"},
					"due":    {Type: "date"},
					"secret": {Type: "string"},
					"proof":  {Type: "file"},
				}},
			"concept": {Label: "Concept", Plural: "concepts", Primary: "title",
				Properties: map[string]v1.PropertyDef{"title": {Type: "string"}}},
		},
		Types: map[string]v1.CustomType{"status": {Values: []string{"open", "in-progress", "done"},
			Labels: map[string]string{"open": "To do"}}},
		Relations: map[string]v1.RelationType{
			"affects": {Label: "affects", From: []string{"ticket"}, To: []string{"concept"},
				Inverse: &v1.InverseDef{ID: "affectedBy"}},
			"parent": {Label: "parent", From: []string{"ticket"}, To: []string{"ticket"}, MaxOutgoing: new(1)},
		},
	}
}

func testEntity() v1.Entity {
	no := false
	return v1.Entity{
		ID: "TKT-1", Type: "ticket", Title: "One", Content: "Body *text*",
		Properties: map[string]any{"title": "One", "status": "open", "points": 3.0, "secret": "s"},
		Actions:    map[string]bool{"update": true, "delete": true, "action:triage": true, "action:hidden": false},
		EditState: v1.EditState{
			FieldAffordances: &map[string]v1.FieldAffordance{"secret": {Writable: &no}},
			Versions: &v1.FieldVersions{Properties: map[string]string{"title": "vt", "status": "vs", "points": "vp"},
				Content: "vc"},
		},
		Activity:    v1.Activity{Lease: &v1.EntityLease{User: "bob", Tool: "vim"}},
		Transitions: &map[string][]v1.Transition{"status": {{To: "in-progress", Allowed: true}, {To: "done", Allowed: false}}},
		Copies:      &[]v1.CopyOffer{{Name: "publish", Label: "Publish", Allowed: true}, {Name: "no", Allowed: false}},
		Conversions: &[]v1.ConversionOffer{{Name: "tobug", Label: "Make bug", To: "concept", Allowed: true}},
	}
}

func testView(e v1.Entity) v1.ViewResponse {
	return v1.ViewResponse{Entry: e, Sections: []v1.ViewSection{
		{Display: "properties", Fields: []v1.SectionField{
			{Property: "status", Label: "status", Values: []string{"open"}},
			{Property: "points", Label: "points", Values: []string{"3"}},
			{Property: "secret", Label: "secret", Values: []string{"s"}},
			{Property: "tags", Label: "tags"},
		}},
		{Display: "content", Content: e.Content},
		{Heading: "affects", SectionID: "affects", Display: "cards", Entities: []v1.ViewEntity{
			{ID: "c1", Title: "Concept one", Type: "concept", Props: map[string]any{"title": "Concept one"}},
		}},
		{Heading: "blocks", SectionID: "blocks", Display: "cards", IsEmpty: true},
	}}
}

func newFakeAPI() *entityFakeAPI {
	f := &entityFakeAPI{schema: testSchema(), handlers: map[string]func(url.Values, map[string]any) (any, error){}}
	f.handlers["GET /api/v1/_me"] = func(url.Values, map[string]any) (any, error) { return meResponse{User: "ann"}, nil }
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return testView(testEntity()), nil
	}
	f.handlers["GET /api/v1/tickets/TKT-1/_presence"] = func(url.Values, map[string]any) (any, error) {
		return v1.PresenceResponse{Viewers: []v1.PresenceViewer{{User: "ann", Tool: "web"}}, More: 2}, nil
	}
	f.handlers["GET /api/v1/_transforms"] = func(url.Values, map[string]any) (any, error) {
		return []transform{{Name: "md", Produces: "text/markdown"}}, nil
	}
	f.handlers["PATCH /api/v1/tickets/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return v1.Entity{ID: "TKT-1", Warnings: []v1.Warning{{Code: "w", Path: "/properties/status", Detail: "d"}}}, nil
	}
	f.handlers["GET /api/v1/tickets/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		e := testEntity()
		e.Included = map[string]v1.Entity{"c1": {ID: "c1", Title: "Concept one"}, "TKT-0": {ID: "TKT-0", Title: "Parent"}}
		return e, nil
	}
	return f
}

func testConfig() *v1.Config {
	cfg := &v1.Config{}
	b, _ := json.Marshal(map[string]any{
		"actions": map[string]any{"triage": map[string]any{"label": "Triage"}},
		"lists":   map[string]any{"open": map[string]any{"entity": "ticket"}},
		"forms": map[string]any{
			"new_ticket": map[string]any{"entity": "ticket", "title": "New ticket", "body": true,
				"fields": []any{
					map[string]any{"property": "title"},
					map[string]any{"property": "status", "hidden": true, "default": "open"},
					map[string]any{"property": "points"},
					map[string]any{"property": "proof"},
				},
				"relations": []any{
					map[string]any{"relation": "affects", "direction": "outgoing"},
					map[string]any{"relation": "parent", "direction": "outgoing"},
				}},
			"edit_ticket": map[string]any{"entity": "ticket", "title": "Edit ticket", "mode": "edit",
				"fields":    []any{map[string]any{"property": "title"}, map[string]any{"property": "status"}},
				"relations": []any{map[string]any{"relation": "affects", "direction": "outgoing"}}},
			"wizard": map[string]any{"entity": "ticket", "title": "Wizard", "body": false, "steps": []any{
				map[string]any{"title": "One", "fields": []any{map[string]any{"property": "title", "help": "A short name."}}},
				map[string]any{"title": "Two", "fields": []any{map[string]any{"property": "points"}}},
			}},
		},
	})
	if err := json.Unmarshal(b, cfg); err != nil {
		panic(err)
	}
	a := cfg.Actions["triage"]
	a.Confirm.Enabled = true
	cfg.Actions["triage"] = a
	return cfg
}

func entityBuild(t *testing.T, f *entityFakeAPI, cfg *v1.Config, ctx context.Context, path string) Built {
	t.Helper()
	router, err := New(f)
	if err != nil {
		t.Fatal(err)
	}
	tg, err := ParseTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := router.Build(ctx, cfg, tg)
	if err != nil {
		t.Fatalf("Build(%s) = %v", path, err)
	}
	if err := page.Validate(b.Page); err != nil {
		t.Fatalf("Build(%s): invalid page: %v", path, err)
	}
	return b
}

// formBuild builds a form page.
func formBuild(t *testing.T, f *entityFakeAPI, cfg *v1.Config, ctx context.Context, path string) Built {
	t.Helper()
	return entityBuild(t, f, cfg, ctx, path)
}

func submit(t *testing.T, ctx context.Context, b Built, s halyard.Submit) *halyard.Outcome {
	t.Helper()
	out, err := submitBuilt(ctx, b, &s)
	if err != nil {
		t.Fatalf("Submit(%s) = %v", s.Action, err)
	}
	return out
}

func actionByID(p *halyard.Page, id string) *halyard.Action {
	for i := range p.Actions {
		if p.Actions[i].ID == id {
			return &p.Actions[i]
		}
	}
	return nil
}

func block(p *halyard.Page, id string) *halyard.Block {
	for i := range p.Blocks {
		if p.Blocks[i].ID == id {
			return &p.Blocks[i]
		}
	}
	return nil
}

func TestEntityPage_Shape(t *testing.T) {
	f := newFakeAPI()
	f.handlers["POST /api/v1/_conversions/tobug/preflight"] = func(url.Values, map[string]any) (any, error) {
		return v1.ConversionPreview{TargetType: "concept"}, nil
	}
	b := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1")
	p := b.Page
	if p.Lens != vocab.TypeItemV1 || p.Subject != entityBlock || p.Title != "One" {
		t.Fatalf("page head = %q %q %q", p.Lens, p.Subject, p.Title)
	}
	// The presence leads the page, then the header record.
	if cb := contentBlocks(p); cb[0].ID != presenceBlock || cb[1].ID != entityBlock {
		t.Errorf("lead and header = %s %s", cb[0].ID, cb[1].ID)
	}
	h, _, ok := decodeRec(block(p, entityBlock))
	if !ok || h.Key != "TKT-1" || h.fieldValue("_kind") != "Ticket" ||
		!strings.Contains(h.fieldValue("_lease"), "bob") || h.Tone != vocab.ToneWaiting || block(p, entityBlock).V["title"] != "vt" {

		t.Errorf("header = %+v %+v", block(p, entityBlock), h)
	}
	if ok, code := vocab.CheckLens(p); !ok {
		t.Errorf("item shape: %s", code)
	}
	av, _, _ := vocab.DecodePresenceV1(block(p, presenceBlock).Props)
	if len(av.People) != 2 || av.People[0].Name != "ann" || av.People[1].Name != "2 more" {
		t.Errorf("presence = %+v", av)
	}
	var sections []string
	for _, m := range contentMarkup(p) {
		if m.Kind == vocab.TypeTabV1 {
			t.Errorf("tab markup %s; sections are stacked", m.ID)
		}
		if m.Kind == baseline.TypeSectionV1 {
			sections = append(sections, m.Label)
		}
	}
	if !slices.Equal(sections, []string{"affects", "blocks", "Export"}) {
		t.Errorf("sections = %v", sections)
	}
	props := block(p, "props:s0")
	if got := p.Classes[props.Class].Edit; !slices.Equal(got, []string{"tags"}) {
		t.Errorf("field actions = %v, want tags only: status and points are inputs, secret is unwritable", got)
	}
	for _, id := range []string{"set:status", "set:points"} {
		if actionByID(p, id) != nil {
			t.Errorf("field action %s on the detail page; the field is an input", id)
		}
	}
	if a := declared(b, "set:tags"); a == nil || a[0].Type != "longtext" {
		t.Errorf("tags action = %+v", a)
	}
	if a := declared(b, "body"); a == nil || a[0].Format != formatMarkdown || block(p, bodyBlock).V["content"] != "vc" {
		t.Errorf("body action = %+v", a)
	}
	// The pen in the body's corner (halyard-components vocabulary 5.4).
	if a := actionByID(p, "body"); a == nil || a.Props["icon"] != "edit" {
		t.Errorf("body action props = %+v", a)
	}
	for _, id := range []string{"edit", "duplicate", "delete", "act:triage", "copy:publish", "convert:tobug", "help",
		"open:concept"} {
		if actionByID(p, id) == nil {
			t.Errorf("no action %s", id)
		}
	}
	for _, id := range []string{"act:hidden", "copy:no"} {
		if actionByID(p, id) != nil {
			t.Errorf("action %s offered", id)
		}
	}
	if a := actionByID(p, "edit"); a.Kind != halyard.KindOpen || a.Weight != "main" || a.To != "/form/edit_ticket/TKT-1" {
		t.Errorf("edit = %+v, want the edit_ticket form as a task", a)
	}
	if dl := actionByID(p, "dl:md"); dl == nil || dl.Kind != vocab.TypeDownloadV1 || dl.Props["path"] != "/download/export/tickets/TKT-1?transform=md" ||
		dl.Scope.Target == nil || dl.Scope.Target.ID != "export:md" {
		t.Errorf("download = %+v", dl)
	}
	if ex := dec(t, block(p, "export:md").Props, baseline.DecodeEntryV1); len(ex.Fields) != 0 || block(p, "export:md").Label == "" {
		t.Errorf("export entry = %+v, want only a label", ex)
	}
	if len(b.Live) != 2 || b.Live[0].Path != "/api/v1/_views/ticket/TKT-1" || b.Live[1].Path != "/api/v1/tickets/TKT-1/_presence" {
		t.Errorf("live = %+v", b.Live)
	}
	if contentBlocks(b.Page)[4].ID != "r:affects:c1" || block(p, "r:affects:c1").Class != "t:concept" {
		t.Errorf("rows = %+v", contentBlocks(b.Page))
	}
}

func itoa64(n int64) string { return json0(n) }

func json0(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestEntityPage_NotFoundAndPast(t *testing.T) {
	f := newFakeAPI()
	router, _ := New(f)
	for _, path := range []string{"/entity/nosuch/TKT-1", "/entity/ticket/TKT-2", "/deleted/nosuch/x", "/help/nosuch",
		"/review/nosuch", "/form/nosuch", "/form/edit_ticket", "/new/nosuch", "/quick"} {
		tg, _ := ParseTarget(path)
		if _, err := router.Build(context.Background(), testConfig(), tg); !errors.Is(err, server.ErrNotFound) {
			t.Errorf("Build(%s) = %v, want ErrNotFound", path, err)
		}
	}
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(q url.Values, _ map[string]any) (any, error) {
		if q.Get("as_of") != "2026-01-01" {
			t.Errorf("as_of not forwarded: %v", q)
		}
		return testView(testEntity()), nil
	}
	b := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1?as_of=2026-01-01")
	if len(b.Live) != 0 || actionByID(b.Page, "set:status") != nil || actionByID(b.Page, "delete") != nil ||
		len(b.Page.Classes) != 1 {

		t.Errorf("past page = %+v live %+v, want no edits and no live", b.Page, b.Live)
	}
	out := submit(t, context.Background(), b, halyard.Submit{Action: "help"})
	if out.Outcome != halyard.Refused {
		t.Errorf("submit on past page = %+v", out)
	}
}

func TestEntityPage_SetField(t *testing.T) {
	f := newFakeAPI()
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	out := submit(t, ctx, b, halyard.Submit{Action: "set:title", Subject: entityBlock, Field: "title",
		Values: map[string]any{"value": "Two"}, Preconditions: map[string]string{"title": "vt"}})
	if out.Outcome != halyard.Stored || out.Warnings[0].Path != "/fields/status" {
		t.Fatalf("set title = %+v", out)
	}
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if c.body["properties"].(map[string]any)["title"] != "Two" ||
		c.body["preconditions"].(map[string]any)["properties"].(map[string]any)["title"] != "vt" {

		t.Errorf("patch = %+v", c.body)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "set:title", Subject: entityBlock, Field: "title",
		Values: map[string]any{"value": 1.5}, Preconditions: map[string]string{"title": "vt"}})
	if out.Outcome != halyard.Refused || out.Refused[0].Path != "/values/value" {
		t.Errorf("number for text = %+v", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "set:title", Subject: entityBlock, Field: "title",
		Values: map[string]any{"value": "Three"}})
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeStale {
		t.Errorf("no token = %+v", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "set:tags", Subject: "props:s0", Field: "tags",
		Values: map[string]any{"value": "a\n\n b "}})
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); out.Outcome != halyard.Stored ||
		json0(c.body["properties"]) != `{"tags":["a","b"]}` {

		t.Errorf("tags = %+v %+v", out, c.body)
	}
	submit(t, ctx, b, halyard.Submit{Action: "set:tags", Subject: "props:s0", Field: "tags",
		Values: map[string]any{"value": ""}})
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); json0(c.body["properties_unset"]) != `["tags"]` {
		t.Errorf("clear = %+v", c.body)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "set:secret", Subject: "props:s0", Field: "secret",
		Values: map[string]any{"value": "x"}})
	if out.Refused[0].Code != halyard.CodeUnknownAction {
		t.Errorf("secret = %+v", out)
	}
	f.handlers["PATCH /api/v1/tickets/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return nil, &source.APIError{Status: http.StatusPreconditionFailed,
			Conflicts: &v1.FieldConflicts{Content: &v1.Conflict{}}}
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "body", Subject: bodyBlock,
		Values: map[string]any{"content": "new"}, Preconditions: map[string]string{"content": "vc"}})
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeStale || out.Refused[0].Path != "/fields/content" {
		t.Errorf("body 412 = %+v", out)
	}
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); c.body["content"] != "new" ||
		c.body["preconditions"].(map[string]any)["content"] != "vc" {

		t.Errorf("body patch = %+v", c.body)
	}
}

func TestEntityPage_DeleteAndUndo(t *testing.T) {
	f := newFakeAPI()
	ctx := context.Background()
	f.handlers["DELETE /api/v1/tickets/TKT-1"] = func(url.Values, map[string]any) (any, error) { return nil, nil }
	f.handlers["POST /api/v1/tickets/TKT-1/restore"] = func(url.Values, map[string]any) (any, error) { return nil, nil }
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	if a := actionByID(b.Page, "delete"); a == nil || a.Weight != "danger" || a.Confirm != "Delete this item?" || len(declared(b, "delete")) != 0 {
		t.Fatalf("delete action = %+v, want danger with a confirm question", a)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "delete", Subject: entityBlock})
	if out.Outcome != halyard.Stored || out.To != "/deleted/ticket/TKT-1" || out.Intent != halyard.IntentTask {
		t.Fatalf("delete = %+v", out)
	}
	d := entityBuild(t, f, testConfig(), ctx, out.To)
	out = submit(t, ctx, d, halyard.Submit{Action: "undo"})
	if out.Outcome != halyard.Stored || out.To != "/entity/ticket/TKT-1" || f.last("POST", "/api/v1/tickets/TKT-1/restore") == nil {
		t.Errorf("undo = %+v", out)
	}
}

func TestEntityPage_Comments(t *testing.T) {
	f := newFakeAPI()
	ctx := context.Background()
	f.handlers["GET /api/v1/_comments/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return map[string]any{"comments": []comment{
			{ID: "k2", Author: "bob", CreatedAt: "2026-12-02T10:00:00Z", Body: "Second", Anchor: commentAnchor{Kind: "property", Ref: "status"}},
			{ID: "k1", Author: "ann", CreatedAt: "2026-12-01T10:00:00Z", Body: "First", Editable: true, Deletable: true,
				Resolved: true, Anchor: commentAnchor{Kind: "section", Ref: "affects"}},
		}}, nil
	}
	for _, m := range []string{"POST /api/v1/_comments/ticket/TKT-1", "PATCH /api/v1/_comments/ticket/TKT-1/k1",
		"DELETE /api/v1/_comments/ticket/TKT-1/k1"} {
		f.handlers[m] = func(url.Values, map[string]any) (any, error) { return nil, nil }
	}
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	p := b.Page
	if actionByID(p, "c:quick") == nil || block(p, "form:comment:body") == nil {
		t.Fatal("no inline comment form")
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: "c:quick", Subject: "form:comment", Values: map[string]any{"anchor": "property:status", "body": "Quick"}}); out.Outcome != halyard.Stored {
		t.Fatalf("inline post = %+v", out)
	}
	c1 := block(p, "c:k1")
	if c1 == nil || contentBlocks(p)[slices.IndexFunc(contentBlocks(p), func(b halyard.Block) bool { return b.ID == "c:k1" })+1].ID != "c:k2" {
		t.Fatalf("comments not oldest first: %+v", contentBlocks(p))
	}
	m, _, _ := vocab.DecodeMessageV1(c1.Props)
	if m.Author.Name != "ann" || vocab.DecorTone(c1.Decor) != "success" || !slices.Equal(p.Classes[c1.Class].Actions, []string{"c:edit", "c:resolve", "c:delete"}) ||
		block(p, "c:k2").Class != "" {

		t.Errorf("comment = %+v %+v", c1, m)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "c:post", Subject: commentsTab,
		Values: map[string]any{"anchor": "property:status", "body": "Hi"}})
	if c := f.last("POST", "/api/v1/_comments/ticket/TKT-1"); out.Outcome != halyard.Stored ||
		json0(c.body) != `{"anchor":{"kind":"property","ref":"status"},"body":"Hi"}` {

		t.Errorf("post = %+v", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "c:post", Subject: commentsTab,
		Values: map[string]any{"anchor": "property:nosuch", "body": "Hi"}})
	if out.Outcome != halyard.Refused {
		t.Errorf("post on unknown anchor = %+v", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "c:resolve", Subject: "c:k1"})
	if c := f.last("PATCH", "/api/v1/_comments/ticket/TKT-1/k1"); out.Outcome != halyard.Stored ||
		json0(c.body) != `{"resolved":false}` {

		t.Errorf("reopen = %+v", out)
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: "c:delete", Subject: "c:k2"}); out.Refused[0].Code != halyard.CodeUnknownAction {
		t.Errorf("delete of another's comment = %+v", out)
	}
	th := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1/comments")
	if th.Page.Lens != vocab.TypeThreadV1 || len(contentBlocks(th.Page)) != 2 || actionByID(th.Page, "c:post") == nil {
		t.Errorf("thread page = %+v", th.Page)
	}
}

func TestEntityPage_ConfiguredActionProposal(t *testing.T) {
	f := newFakeAPI()
	ctx := WithPrincipal(context.Background(), "user:ann")
	f.handlers["POST /api/v1/_action/triage"] = func(_ url.Values, body map[string]any) (any, error) {
		if body["entity_id"] != "TKT-1" {
			t.Errorf("action body = %v", body)
		}
		return actionResponse{Proposal: &proposal{Entity: "TKT-1",
			Set:    []proposedSet{{Property: "points", Current: 3.0, Proposed: 8.0}},
			Relate: []proposedRelate{{Relation: "affects", To: "c2", ToType: "concept", ToTitle: "Two"}}}}, nil
	}
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	if a := actionByID(b.Page, "act:triage"); a == nil || a.Confirm != "Run Triage?" {
		t.Fatalf("configured action = %+v, want a confirm question", a)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "act:triage"})
	if out.Outcome != halyard.Stored || !strings.HasPrefix(out.To, "/review/") || out.Intent != "task" {
		t.Fatalf("action = %+v", out)
	}
	router, _ := New(f)
	tg, _ := ParseTarget(out.To)
	if _, err := router.Build(WithPrincipal(context.Background(), "user:eve"), testConfig(), tg); !errors.Is(err, server.ErrNotFound) {
		t.Errorf("review page for another user = %v, want ErrNotFound", err)
	}
	r := entityBuild(t, f, testConfig(), ctx, out.To)
	apply := formAct(r, "apply")
	if apply == nil || len(formInputs(apply)) != 2 || formInputs(apply)[0].Value != 8.0 {
		t.Fatalf("review = %+v", r.Page)
	}
	o := submit(t, ctx, r, halyard.Submit{Action: "apply", Subject: formID("apply"), Values: map[string]any{"p:points": 8.0, "r:0": true}})
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if o.Outcome != halyard.Stored || !o.Dismiss ||
		json0(c.body) != `{"properties":{"points":8},"relations":{"affects":{"add":[{"id":"c2","type":"concept"}]}}}` {

		t.Errorf("apply = %+v %s", o, json0(c.body))
	}
	if _, err := router.Build(ctx, testConfig(), tg); !errors.Is(err, server.ErrNotFound) {
		t.Errorf("review page after apply = %v, want ErrNotFound", err)
	}
}

func TestEntityPage_ScopeAndCopy(t *testing.T) {
	f := newFakeAPI()
	ctx := context.Background()
	f.handlers["GET /api/v1/_position"] = func(q url.Values, _ map[string]any) (any, error) {
		if q.Get("scope") != `{"source":"list","type":"ticket","q":"x","list_id":"open"}` {
			t.Errorf("scope = %s", q.Get("scope"))
		}
		return position{Prev: &positionRef{ID: "TKT-0", Type: "ticket"}, Current: 2, Total: 2}, nil
	}
	f.handlers["POST /api/v1/_copies/publish"] = func(url.Values, map[string]any) (any, error) {
		return copyResult{EntityID: "TKT-1", Face: "live"}, nil
	}
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1?from=open&q=x")
	if a := actionByID(b.Page, "prev"); a == nil || a.To != "/entity/ticket/TKT-0?from=open&q=x" || actionByID(b.Page, "next") != nil {
		t.Errorf("prev = %+v", a)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "copy:publish"})
	if out.To != "/entity/ticket/TKT-1@live" {
		t.Errorf("copy = %+v", out)
	}
}

func TestDownloadTarget(t *testing.T) {
	tests := []struct{ path, query, want string }{
		{"/download/export/tickets/TKT-1", "transform=md&world=w&x=1", "/api/v1/tickets/TKT-1/_export?transform=md&world=w"},
		{"/download/file/tickets/TKT-1/proof/a%20b.pdf", "", "/api/v1/tickets/TKT-1/_attachments/proof/a%20b.pdf"},
		{"/download/export/tickets/TKT-1", "", ""},
		{"/download/file/tickets/../x/y/z", "", ""},
		{"/download/other/a/b", "", ""},
		{"/nope", "", ""},
	}
	for _, tc := range tests {
		q, _ := url.ParseQuery(tc.query)
		got, ok := DownloadTarget(tc.path, q)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("DownloadTarget(%s) = %q %t, want %q", tc.path, got, ok, tc.want)
		}
	}
}

func TestTokenStore(t *testing.T) {
	var s tokenStore[int]
	id := s.put("a", 1)
	if v, ok := s.get("a", id); !ok || v != 1 {
		t.Fatal("get own")
	}
	if _, ok := s.get("b", id); ok {
		t.Error("get other's")
	}
	s.drop("b", id)
	if _, ok := s.get("a", id); !ok {
		t.Error("another dropped it")
	}
	s.drop("a", id)
	if _, ok := s.get("a", id); ok {
		t.Error("not dropped")
	}
}

// TestEntityPage_PropertyColors checks that the properties block carries
// the color of an enum value, as the SPA's colored tags do.
func TestEntityPage_PropertyColors(t *testing.T) {
	f := newFakeAPI()
	cfg := testConfig()
	cfg.Styles = map[string]map[string]string{"status": {"open": "badge-blue"}}
	// A read-only status is a display line; a writable one is an input.
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		e := testEntity()
		no := false
		e.FieldAffordances = &map[string]v1.FieldAffordance{"status": {Writable: &no}}
		return testView(e), nil
	}
	p := entityBuild(t, f, cfg, context.Background(), "/entity/ticket/TKT-1").Page
	props := block(p, "props:s0")
	if props.Type != vocab.TypeRecordV1 {
		t.Fatalf("props type = %q", props.Type)
	}
	row, _, _ := decodeRec(props)
	if want := []vocab.Look{vocab.ColorLook("status", *swatch(1, 3))}; !reflect.DeepEqual(row.Looks, want) {
		t.Errorf("field looks = %+v", row.Looks)
	}
}

func TestLeadHeading(t *testing.T) {
	for in, want := range map[string][2]string{
		"## Description\n\nBody":   {"Description", "Body"},
		"\n# Title #\ntext":        {"Title", "text"},
		"Body only":                {"", "Body only"},
		"#tag is not a heading":    {"", "#tag is not a heading"},
		"#\nempty heading":         {"", "#\nempty heading"},
		"####### seven\nnot valid": {"", "####### seven\nnot valid"},
	} {
		l, r := leadHeading(in)
		if l != want[0] || r != want[1] {
			t.Errorf("leadHeading(%q) = %q, %q", in, l, r)
		}
	}
}

// A long-text property shows as its own text@1 with the value as Markdown,
// not as a plain field of the properties row, and stays editable.
func TestEntityPage_LongTextAsMarkdown(t *testing.T) {
	f := newFakeAPI()
	f.schema.Entities["ticket"].Properties["notes"] = v1.PropertyDef{Type: "text"}
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) { //nolint:unparam // the handler type
		v := testView(testEntity())
		v.Sections[0].Fields = append(v.Sections[0].Fields,
			v1.SectionField{Property: "notes", Label: "Notes", Values: []string{"# Head\n\n*x*"}})
		return v, nil
	}
	p := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1").Page
	var tb *halyard.Block
	for i := range p.Blocks {
		if strings.HasSuffix(p.Blocks[i].ID, ":notes") {
			tb = &p.Blocks[i]
		}
	}
	if tb == nil || tb.Type != vocab.TypeTextV1 || tb.Label != "Notes" {
		t.Fatalf("long text block = %+v", tb)
	}
	if tv, _, _ := vocab.DecodeTextV1(tb.Props); tv.Markdown != "# Head\n\n*x*" {
		t.Errorf("markdown = %q", tv.Markdown)
	}
	if !slices.Contains(p.Classes[tb.Class].Edit, "notes") {
		t.Errorf("notes not editable: class %q", tb.Class)
	}
	for _, b := range contentBlocks(p) {
		if strings.HasPrefix(b.ID, "props:") {
			rv, _, _ := decodeRec(b)
			for _, fl := range rv.Fields {
				if fl.Field == "notes" {
					t.Errorf("notes also in the row")
				}
			}
		}
	}
}

func TestEntityPage_SectionsChangesNotice(t *testing.T) {
	f := newFakeAPI()
	f.schema.Entities["ticket"] = func(d v1.EntityType) v1.EntityType {
		d.Faces = map[string]v1.FaceDef{"draft": {Label: "Concept", Messages: &v1.FaceMessages{Notice: "{title} is a {face}."}}}
		return d
	}(f.schema.Entities["ticket"])
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		v := testView(testEntity())
		v.Entry.Self = "/api/v1/tickets/TKT-1@draft"
		v.Sections = append(v.Sections, v1.ViewSection{Heading: "affects", SectionID: "affects", Display: "cards", IsEmpty: true})
		return v, nil
	}
	f.handlers["GET /api/v1/_changes/ticket/TKT-1"] = func(q url.Values, _ map[string]any) (any, error) {
		if q.Get("limit") == "" {
			t.Errorf("changes query = %v", q)
		}
		return map[string]any{"changes": []changeRecord{
			{Seq: 7, Time: "2026-12-01T10:00:00Z", Op: "update", User: "ann", Summary: "status"},
			{Seq: 8, Time: "2026-12-01T11:00:00Z", Op: "update-entity", User: "ann", Tool: "halyard", Summary: "updated: status, due"},
			{Seq: 9, Time: "2026-12-01T12:00:00Z", Op: "purge-deleted-entity", User: "ann", Tool: "soft-delete-gc"},
		}}, nil
	}
	ordinary := entityBuild(t, f, testConfig(), t.Context(), "/entity/ticket/TKT-1").Page
	if block(ordinary, "chg:7") != nil || f.last("GET", "/api/v1/_changes/") != nil {
		t.Fatal("unexpected recent changes on detail page")
	}
	router, err := New(f)
	if err != nil {
		t.Fatal(err)
	}
	router.SetSail(func() *sailconf.Config { return &sailconf.Config{HideChanges: ptr(false)} })
	target, _ := ParseTarget("/entity/ticket/TKT-1")
	built, err := router.Build(t.Context(), testConfig(), target)
	if err != nil {
		t.Fatal(err)
	}
	p := built.Page
	var labels []string
	for _, m := range contentMarkup(p) {
		if m.ID == "tab:changes" {
			group, _, _ := vocab.DecodeGroupV1(m.Props)
			if m.Kind != vocab.TypeGroupV1 || !group.Collapsed || group.Count != 3 {
				t.Errorf("expected three changes collapsed by default, got %+v", m)
			}
		}
		if m.Kind == baseline.TypeSectionV1 || m.ID == "tab:changes" {
			labels = append(labels, m.Label)
		}
	}
	if ok, code := vocab.CheckLens(p); !ok {
		t.Errorf("lens check = %s", code)
	}
	if !slices.Equal(labels, []string{"affects", "blocks", "affects (2)", "Changes", "Export"}) {
		t.Errorf("sections = %v", labels)
	}
	if b := block(p, "chg:7"); b == nil || b.Label != "Update" {
		t.Errorf("change block = %+v", b)
	} else if e, _, _ := baseline.DecodeEntryV1(b.Props); e.Fields[0].Value != "Dec 1, 2026, 10:00 AM UTC" ||
		e.Fields[0].Kind != baseline.FieldKindInstant || e.Fields[0].Raw != "2026-12-01T10:00:00Z" {

		t.Errorf("change time = %+v", e.Fields[0])
	}
	// The title says what changed; the tool that made a change is not shown.
	for id, want := range map[string]string{"chg:8": "Status and due changed", "chg:9": "Removed for good"} {
		b := block(p, id)
		if b == nil || b.Label != want {
			t.Errorf("%s = %+v, want %q", id, b, want)
			continue
		}
		if e, _, _ := baseline.DecodeEntryV1(b.Props); len(e.Fields) != 2 || e.Fields[1].Value != "ann" {
			t.Errorf("%s fields = %+v, want When and By ann only", id, e.Fields)
		}
	}
	if n := block(p, noticeBlock); n == nil || !strings.HasSuffix(n.Label, " is a Concept.") {
		t.Errorf("notice = %+v", n)
	}
}

func TestCommentsPage_EmptyThread(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_comments/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return map[string]any{"comments": []comment{}}, nil
	}
	p := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1/comments").Page
	if b := contentBlocks(p); b == nil || len(b) != 0 {
		t.Errorf("thread page holds more than its composer: %+v", b)
	}
	if post := actionByID(p, "c:post"); post == nil || post.Weight != "main" || len(inputsOf(p, post)) != 1 ||
		inputsOf(p, post)[0].Type != "longtext" {
		t.Errorf("composer = %+v, want one longtext input and a main action", post)
	}
	e := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1").Page
	if actionByID(e, "c:post") == nil || actionByID(e, "comments") != nil {
		t.Errorf("entity page comment actions = %+v", e.Actions)
	}
}

func TestChangeTitle(t *testing.T) {
	ec := &entityCtx{def: v1.EntityType{Properties: map[string]v1.PropertyDef{
		"status": {Label: "Status"}, "due": {Label: "Vervaldatum"}, "url": {Label: "URL"}}}}
	nl := LangNL
	for _, c := range []struct{ summary, op, want string }{
		{"updated: status", "update-entity", "Status gewijzigd"},
		{"updated: status,due", "update-entity", "Status en vervaldatum gewijzigd"},
		{"updated: status,due,url", "update-entity", "Status, vervaldatum en URL gewijzigd"},
		{"updated: status,due,url,x", "update-entity", "Status, vervaldatum en 2 meer gewijzigd"},
		{"", "update-entity", "Gewijzigd"},
		{"note", "delete-relation", "Ontkoppeld"},
	} {
		if got := ec.changeTitle(nl, changeRecord{Op: c.op, Summary: c.summary}); got != c.want {
			t.Errorf("changeTitle(%q) = %q, want %q", c.summary, got, c.want)
		}
	}
}

func TestEntityPage_EmptyDescription(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		e := testEntity()
		e.Content = ""
		return testView(e), nil
	}
	ctx := WithLang(context.Background(), LangNL)
	built := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	p := built.Page
	b := block(p, bodyBlock)
	if b == nil {
		t.Fatal("no body block")
	}
	if tx := dec(t, b.Props, vocab.DecodeTextV1); tx.Text != "Nog geen beschrijving" || !strings.Contains(tx.Markdown, "Nog geen beschrijving") {
		t.Errorf("empty body = %+v, want the placeholder", tx)
	}
	if a := actionByID(p, "body"); a == nil || a.Label != "Beschrijving toevoegen" {
		t.Errorf("body action = %+v, want Beschrijving toevoegen", a)
	} else if in := declared(built, "body"); len(in) != 1 || in[0].Value != "" {
		t.Errorf("body input = %+v, want an empty value, not the placeholder", in)
	}
	if actionByID(p, actQuote) != nil {
		t.Error("an empty body offers quotes")
	}
}

func TestInspectorBodyEditor(t *testing.T) {
	f := newFakeAPI()
	ctx := WithPrincipal(context.Background(), "user:ann")
	cfg := testConfig()
	const path = "/entity/ticket/TKT-1?panel=1"
	view := entityBuild(t, f, cfg, ctx, path)
	edit := actionByID(view.Page, "body")
	if edit == nil || edit.Kind != halyard.KindOpen || edit.Intent == "task" || edit.Props["icon"] != "edit" {
		t.Fatalf("pencil = %+v", edit)
	}
	b := entityBuild(t, f, cfg, ctx, edit.To)
	if block(b.Page, bodyBlock) != nil || block(b.Page, "form:body:content") == nil || actionByID(b.Page, "body").Form != "form:body" {
		t.Fatal("expected a single inline form in place of the body")
	}
	cancel := submit(t, ctx, b, halyard.Submit{Action: "cancel-body", Subject: "form:body"})
	if cancel.To != path || cancel.Intent != "replace" || f.last("PATCH", "/api/v1/tickets/TKT-1") != nil {
		t.Fatalf("cancel = %+v", cancel)
	}
	s := halyard.Submit{Action: "body", Subject: "form:body", Values: map[string]any{"content": "# Updated"}, Preconditions: map[string]string{"content": ""}}
	if out := submit(t, ctx, b, s); out.Outcome != halyard.Refused || out.To != "" {
		t.Fatalf("stale = %+v", out)
	}
	s.Preconditions["content"] = "vc"
	if out := submit(t, ctx, b, s); out.Outcome != halyard.Stored || out.To != path || out.Intent != "replace" {
		t.Fatalf("save = %+v", out)
	}
}

func TestCommentAuthor(t *testing.T) {
	ctx := context.Background()
	ec := entityCtx{schema: &v1.Schema{Entities: map[string]v1.EntityType{
		"person": {Plural: "people", IDPrefix: "P-", IDPrefixes: []string{"OLD-"}},
	}}}
	ec.in.Reads = itemAPI{item: &v1.Entity{ID: "P-1", Title: "Ann"}}
	if got := ec.commentAuthor(ctx, "P-1"); got != "Ann" {
		t.Errorf("author = %q", got)
	}
	ec.in.Reads = itemAPI{}
	if got := ec.commentAuthor(ctx, "OLD-2"); got != "unknown" {
		t.Errorf("unavailable author = %q", got)
	}
	if got := ec.commentAuthor(ctx, "Ann"); got != "Ann" {
		t.Errorf("plain author = %q", got)
	}
}

func TestOwnPersonHasNoDelete(t *testing.T) {
	f := newFakeAPI()
	f.handlers["GET /api/v1/_me"] = func(url.Values, map[string]any) (any, error) {
		return map[string]any{"person": map[string]string{"type": "ticket", "id": "TKT-1"}}, nil
	}
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	if actionByID(b.Page, "delete") != nil {
		t.Fatal("own person offers delete")
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: "delete"}); out.Outcome != halyard.Refused || f.last("DELETE", "") != nil {
		t.Fatalf("self delete = %+v", out)
	}
}

func TestLibraryPanelHeadingEdit(t *testing.T) {
	ctx := WithAppLibrary(t.Context())
	b := entityBuild(t, newFakeAPI(), testConfig(), ctx, "/entity/ticket/TKT-1?panel=1")
	a := actionByID(b.Page, "set:title")
	if a == nil || a.Kind != halyard.KindSubmit || a.Props["edit"] == nil {
		t.Fatalf("expected inline title action, got %+v", a)
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "set:title", Subject: entityBlock, Field: "title", Values: map[string]any{"value": "New heading"}, Preconditions: map[string]string{"title": "vt"}})
	if out.Outcome != halyard.Stored {
		t.Fatalf("edit: %+v", out)
	}
}

func TestMixedLinks(t *testing.T) {
	s := v1.ViewSection{}
	s.Entities = []v1.ViewEntity{{Type: "task"}, {Type: "task"}}
	if mixedLinks(s) {
		t.Fatal("repeated type on homogeneous links")
	}
	s.Entities[1].Type = "project"
	if !mixedLinks(s) {
		t.Fatal("missing type on mixed links")
	}
	s.Hide = []string{v1.SectionHideType}
	if mixedLinks(s) {
		t.Fatal("explicitly hidden type")
	}
}
