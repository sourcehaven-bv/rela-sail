package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/action"
	"github.com/sourcehaven-bv/halyard/go/domain/manifest"
	"github.com/sourcehaven-bv/halyard/go/domain/page"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// fakeAPI answers GETs from a map of path to JSON value and records every
// write. A path not in the map is a 404.
type fakeAPI struct {
	schema *v1.Schema
	gets   map[string]any
	writes []write
	fail   map[string]*source.APIError
}

type write struct {
	method, path string
	body         string
}

func (f *fakeAPI) Schema(context.Context) (*v1.Schema, error) { return f.schema, nil }
func (f *fakeAPI) Entity(context.Context, string, string, source.Read) (*v1.Entity, error) {
	return nil, &source.APIError{Status: http.StatusNotFound}
}
func (f *fakeAPI) PatchEntity(context.Context, string, string, source.Patch) (*v1.Entity, error) {
	return nil, &source.APIError{Status: http.StatusNotFound}
}

func (f *fakeAPI) Do(_ context.Context, method, path string, in, out any) error {
	if e := f.fail[method+" "+path]; e != nil {
		return e
	}
	if method != http.MethodGet {
		b, _ := json.Marshal(in)
		f.writes = append(f.writes, write{method, path, string(b)})
		return nil
	}
	v, ok := f.gets[path]
	if !ok && path == "/api/v1/_me" {
		v, ok = meResponse{User: "ann"}, true
	}
	if !ok {
		return &source.APIError{Status: http.StatusNotFound}
	}
	if out == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return json.Unmarshal(b, out)
}

func navSchema() *v1.Schema {
	return &v1.Schema{
		Entities: map[string]v1.EntityType{
			"ticket": {Label: "Ticket", LabelPlural: "Tickets", Plural: "tickets", Properties: map[string]v1.PropertyDef{
				"title": {Type: "string"}, "status": {Type: "enum", Values: []string{"open", "doing", "done"}},
				"flag": {Type: "boolean"}, "team": {Type: "enum", Values: []string{"a", "b"}},
			}},
		},
	}
}

func build(t *testing.T, api *fakeAPI, cfg *v1.Config, path string) Built {
	t.Helper()
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	tg, err := ParseTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Build(context.Background(), cfg, tg)
	if err != nil {
		t.Fatalf("Build(%s) = %v", path, err)
	}
	if err := page.Validate(b.Page); err != nil {
		t.Fatalf("Build(%s): invalid page: %v", path, err)
	}
	if ok, code := vocab.CheckLens(b.Page); !ok {
		t.Fatalf("Build(%s): lens %s shape: %s", path, b.Page.Lens, code)
	}
	return b
}

func act(p *halyard.Page, id string) *halyard.Action {
	for i := range p.Actions {
		if p.Actions[i].ID == id {
			return &p.Actions[i]
		}
	}
	return nil
}

func submitOn(t *testing.T, b Built, s halyard.Submit) *halyard.Outcome {
	t.Helper()
	s.Path, s.Position = b.Page.Path, b.Page.Position
	out, err := submitBuilt(context.Background(), b, &s)
	if err != nil {
		t.Fatalf("Submit(%s) = %v", s.Action, err)
	}
	return out
}

func TestSidePage(t *testing.T) {
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/_sidebar?space=ops": v1.SidebarResponse{
			App:    v1.AppConfig{Name: "Acme"},
			Space:  "ops",
			Spaces: []v1.SidebarSpace{{ID: "ops", Label: "Ops", Home: "/list/open"}, {ID: "dev", Label: "Dev", Home: "/"}},
			Navigation: []v1.SidebarGroup{
				{Items: []v1.SidebarItem{{Label: "Dashboard", Href: "/"}}},
				{Group: "Open work", Items: []v1.SidebarItem{{Entities: &v1.SidebarEntities{Type: "ticket", QueryScope: "mine"}}}},
				{Group: "Work", Items: []v1.SidebarItem{
					{Label: "Open", Href: "/list/open", Icon: "inbox", StatusKey: "k1"},
					{Label: "Run", Action: "sync"},
					{Label: "Bad", Href: "//evil"},
				}},
			},
			HiddenBuiltins: nil,
		},
		"/api/v1/_nav_status?space=ops":                 v1.NavStatusResponse{Items: map[string]v1.NavStatus{"k1": {Tone: "error", Label: "3 blocked", Count: 3}}},
		"/api/v1/tickets?per_page=100&query_scope=mine": v1.ListResponse{Data: []v1.Entity{{ID: "T-1", Type: "ticket", Title: "One"}}},
		"/api/v1/_me": map[string]any{"user": "ann", "person": map[string]string{"type": "person", "id": "P-1", "title": "Ann"},
			"links": map[string]string{"sign_out": "/oauth2/sign_out", "account": "https://u:p@idp.example/acct"}},
		"/api/v1/_git/status": gitStatus{Available: true, Branch: "main", LocalChanges: 2},
		"/api/v1/_flows":      map[string]any{"data": []any{map[string]string{"id": "f"}}},
	}}
	cfg := &v1.Config{Lists: map[string]v1.List{"open": {}}}
	l := cfg.Lists["open"]
	l.EntityType = "ticket"
	cfg.Lists["open"] = l
	b := build(t, api, cfg, "/s/ops/_side")
	p := b.Page
	if p.Lens != vocab.TypeNavV1 || p.Title != "Acme" || contentBlocks(p)[0].Type != vocab.TypePlacesV1 {
		t.Fatalf("side page = %s %q, first %s", p.Lens, p.Title, contentBlocks(p)[0].Type)
	}
	sw := dec(t, contentBlocks(p)[0].Props, vocab.DecodePlacesV1)
	if sw.Selected != 0 || sw.Options[1].Path != "/s/dev/dashboard" {
		t.Errorf("switch = %+v", sw)
	}
	byID := map[string]halyard.Block{}
	for _, bl := range contentBlocks(p) {
		byID[bl.ID] = bl
	}
	open := mustRec(t, byID["href:/list/open"])
	if open.fieldValue("count") != "3 blocked" || open.Tone != vocab.ToneDanger || open.Icon != "inbox" {
		t.Errorf("Open entry = %+v, want badge 3 danger", open)
	}
	if a := act(p, "go:href:/list/open"); a == nil || a.To != "/s/ops/list/open" {
		t.Errorf("Open action = %+v", a)
	}
	if a := act(p, "go:entity:ticket/T-1"); a == nil || a.To != "/s/ops/entity/ticket/T-1" {
		t.Errorf("entity entry action = %+v", a)
	}
	if a := act(p, "go:href://evil"); a != nil {
		t.Errorf("an entry with a bad path got action %+v", a)
	}
	if a := act(p, "go:profile"); a == nil || a.To != "/s/ops/entity/person/P-1" {
		t.Errorf("profile entry = %+v", a)
	}
	// The account entries sit in a part headed by the name, not indented
	// under a name entry.
	if _, ok := byID["me"]; ok {
		t.Error("a name entry was sent beside the account heading")
	}
	if m := p.Markup[len(p.Markup)-1]; m.Label != "Ann" || m.Start != "profile" || m.End != "sign-out" {
		t.Errorf("account part = %+v", m)
	}
	so := mustRec(t, byID["sign-out"])
	if so.Href != "/oauth2/sign_out" || markupOf(p, "sub:sign-out") != nil {
		t.Errorf("sign out = %+v", so)
	}
	if _, ok := byID["account"]; ok {
		t.Error("an account link with credentials was sent")
	}
	if a := act(p, "go:flow-tasks"); a == nil || a.To != "/s/ops/flows/tasks" || act(p, "go:flow-runs") == nil {
		t.Errorf("flow rows = %+v", a)
	}
	if !strings.Contains(byID["git"].Label, "2 local") {
		t.Errorf("git entry = %q", byID["git"].Label)
	}
	paths := []string{}
	for _, s := range b.Live {
		paths = append(paths, s.Path)
	}
	for _, want := range []string{"/api/v1/_nav_status?space=ops", "/api/v1/tickets?per_page=100&query_scope=mine",
		"/api/v1/_flows", "/api/v1/_git/status", "/api/v1/_me"} {
		if !slices.Contains(paths, want) {
			t.Errorf("live = %v, want %s in it", paths, want)
		}
	}
	if slices.Contains(paths, "/api/v1/tickets?list_id=open&per_page=200") {
		t.Errorf("live = %v", paths)
	}
	out := submitOn(t, b, halyard.Submit{Action: "run:action:sync", Subject: "action:sync"})
	if out.Outcome != halyard.Stored || api.writes[0].path != "/api/v1/_action/sync" {
		t.Errorf("run = %+v %+v", out, api.writes)
	}
	alias := act(p, "command:run:action:sync")
	if alias == nil || alias.Scope.Level != "page" || alias.CommandHint() == nil || alias.CommandHint().ID != "act:sync" {
		t.Fatalf("missing command alias: %+v", alias)
	}
	out = submitOn(t, b, halyard.Submit{Action: alias.ID})
	if out.Outcome != halyard.Stored || len(api.writes) != 2 || api.writes[1].path != "/api/v1/_action/sync" {
		t.Fatalf("command dispatch: %+v %+v", out, api.writes)
	}
}

func TestCommandSpaceAndScope(t *testing.T) {
	p := &halyard.Page{Actions: []halyard.Action{
		{ID: "delete", Kind: "submit", Confirm: "Really?", Scope: halyard.Scope{Level: "block"}},
		{ID: "custom", Kind: "submit", Label: "Delete", Scope: halyard.Scope{Level: "page"}},
	}}
	SetSide(p, Target{Space: "ops"})
	if p.CommandPath != "/s/ops/_side" || p.Actions[0].CommandHint().Role != "delete" || p.Actions[0].Confirm != "Really?" || p.Actions[0].Scope.Level != "block" || p.Actions[1].CommandHint() != nil {
		t.Fatalf("wrong scope or role: %+v", p)
	}
	p.CommandPath = "/special"
	SetSide(p, Target{Space: "dev"})
	if p.CommandPath != "/special" {
		t.Fatal("overrode an explicit command resource")
	}
}

func listCfg() *v1.Config {
	var l v1.List
	l.EntityType, l.Title, l.PageSize, l.CreateForm = "ticket", "Tickets", 2, "new_ticket"
	l.Actions = []string{"close"}
	b, _ := json.Marshal(map[string]any{
		"columns": []map[string]any{
			{"property": "title", "sortable": true}, {"property": "status", "sortable": true},
			{"property": "flag", "widget": "toggle"},
		},
		"filter_controls": []map[string]any{{"property": "status"}},
		"default_sort":    []map[string]any{{"property": "title"}},
	})
	_ = json.Unmarshal(b, &l.List)
	l.EntityType, l.Title, l.PageSize, l.CreateForm, l.Actions = "ticket", "Tickets", 2, "new_ticket", []string{"close"}
	return withCreateForm(&v1.Config{Lists: map[string]v1.List{"t": l}, Actions: nil}, "new_ticket", "ticket")
}

// withForm adds create form id of type typ with a title field to cfg.
func withCreateForm(cfg *v1.Config, id, typ string) *v1.Config {
	if cfg.Forms == nil {
		cfg.Forms = map[string]uiconf.Form{}
	}
	cfg.Forms[id] = uiconf.Form{EntityType: typ, Title: "New", Fields: []uiconf.FormField{{Property: "title"}}}
	return cfg
}

func ticketRow(id, status string, flag bool) v1.Entity {
	e := v1.Entity{ID: id, Type: "ticket", Title: "T " + id,
		Properties: map[string]any{"title": "T " + id, "status": status, "flag": flag}}
	e.Versions = &v1.FieldVersions{Properties: map[string]string{"flag": "v-" + id, "status": "s-" + id}}
	return e
}

func TestPluralCaption(t *testing.T) {
	if pluralCaption("", "projecten.taken") != "taken" || pluralCaption("Acties", "projecten.taken") != "acties" {
		t.Fatal("search must use the plural label or the unqualified plural")
	}
}

func TestListPage(t *testing.T) {
	rest := "/api/v1/tickets?field_verdicts=flag&filter%5Bstatus%5D%5Bin%5D=open%2Cdoing&list_id=t&per_page=2&sort=-status"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		rest: v1.ListResponse{Data: []v1.Entity{ticketRow("T-1", "open", true), ticketRow("T-2", "doing", false)},
			Meta: v1.ListMeta{Total: 3, Page: 1, PerPage: 2, HasMore: true}},
	}}
	b := build(t, api, listCfg(), "/list/t?sort=-status&filter_status=open&filter_status=doing")
	p := b.Page
	if p.Lens != vocab.TypeTableV1 || len(contentBlocks(p)) != 2 || contentBlocks(p)[0].V["flag"] != "v-T-1" {
		t.Fatalf("list page = %s %d blocks", p.Lens, len(contentBlocks(p)))
	}
	if len(b.Live) != 1 || b.Live[0].Path != rest {
		t.Errorf("live = %+v", b.Live)
	}
	f := act(p, "filter")
	if ff := inputsOf(p, f); f == nil || f.To != "/list/t" || ff[2].Type != "multichoice" || len(ff[2].Value.([]string)) != 2 {
		t.Errorf("filter form = %+v", f)
	}
	if n := act(p, "next"); n == nil || !strings.Contains(n.To, "page=2") {
		t.Errorf("next = %+v", n)
	}
	if a := act(p, "new"); a == nil || a.Kind != halyard.KindOpen || a.Weight != "main" || a.Intent != "task" || a.Prefetch != halyard.PrefetchIntent {
		t.Errorf("new = %+v", a)
	}
	cls := p.Classes[contentBlocks(p)[0].Class]
	if !slices.Contains(cls.Edit, "flag") || !slices.Contains(cls.Actions, "delete") || !slices.Contains(cls.Actions, "run:close") {
		t.Errorf("row class = %+v", cls)
	}
	if cls.Select != "ticket" {
		t.Errorf("row class select = %q, want the entity type", cls.Select)
	}

	// One protected row must also prevent a bulk delete containing it.
	api.gets["/api/v1/_me"] = map[string]any{"person": map[string]string{"type": "ticket", "id": "T-1"}}
	own := build(t, api, listCfg(), "/list/t?sort=-status&filter_status=open&filter_status=doing")
	for _, request := range []halyard.Submit{
		{Action: "delete", Subject: "T-1"},
		{Action: "delete", Subjects: []string{"T-2", "T-1"}},
	} {
		if got := submitOn(t, own, request); got.Outcome != halyard.Refused || len(api.writes) != 0 {
			t.Fatalf("self delete = %+v, writes %+v", got, api.writes)
		}
	}
	delete(api.gets, "/api/v1/_me")

	// The toggle writes the boolean with the row's token.
	out := submitOn(t, b, halyard.Submit{Action: "set:flag", Subject: "T-1", Field: "flag",
		Values: map[string]any{"value": false}, Preconditions: map[string]string{"flag": "v-T-1"}})
	if out.Outcome != halyard.Stored || api.writes[0].method != http.MethodPatch ||
		api.writes[0].body != `{"properties":{"flag":false},"preconditions":{"properties":{"flag":"v-T-1"}}}` {

		t.Errorf("toggle = %+v %+v", out, api.writes)
	}
	// Without the token it is stale.
	out = submitOn(t, b, halyard.Submit{Action: "set:flag", Subject: "T-1", Field: "flag", Values: map[string]any{"value": true}})
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeStale {
		t.Errorf("toggle without token = %+v", out)
	}
	// Delete opens the page with the undo.
	out = submitOn(t, b, halyard.Submit{Action: "delete", Subject: "T-2"})
	if out.Outcome != halyard.Stored || !strings.Contains(out.To, "deleted=T-2") {
		t.Errorf("delete = %+v", out)
	}
	// A configured action runs on the row.
	out = submitOn(t, b, halyard.Submit{Action: "run:close", Subject: "T-1"})
	last := api.writes[len(api.writes)-1]
	if out.Outcome != halyard.Stored || last.path != "/api/v1/_action/close" || !strings.Contains(last.body, `"entity_id":"T-1"`) {
		t.Errorf("run = %+v %+v", out, last)
	}
	// A row not on the page is unknown.
	out = submitOn(t, b, halyard.Submit{Action: "delete", Subject: "T-9"})
	if out.Outcome != halyard.Refused {
		t.Errorf("delete of a row not on the page = %+v", out)
	}
}

func TestListUndoAndQuery(t *testing.T) {
	rest := "/api/v1/tickets?field_verdicts=flag&list_id=t&per_page=2&q=x&sort=title"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{rest: v1.ListResponse{}}}
	cfg := listCfg()
	l := cfg.Lists["t"]
	l.EmptyMessage = "Create your first ticket"
	cfg.Lists["t"] = l
	b := build(t, api, cfg, "/list/t?q=x&deleted=T-2")
	// A search watches the rows without q; each frame reads with q again.
	if len(b.Live) != 1 || strings.Contains(b.Live[0].Path, "q=") {
		t.Errorf("a search is not live without q: %+v", b.Live)
	}
	if len(contentBlocks(b.Page)) != 0 || !strings.Contains(fmt.Sprint(b.Page.Props["footer"]), "No tickets match.") {
		t.Errorf("empty list = %+v %v", contentBlocks(b.Page), b.Page.Props)
	}
	out := submitOn(t, b, halyard.Submit{Action: "undo"})
	if out.Outcome != halyard.Stored || api.writes[0].path != "/api/v1/tickets/T-2/restore" || strings.Contains(out.To, "deleted") {
		t.Errorf("undo = %+v %+v", out, api.writes)
	}
}

func TestListManualOrderAndBulk(t *testing.T) {
	cfg := listCfg()
	l := cfg.Lists["t"]
	l.Order = "manual"
	cfg.Lists["t"] = l
	rest := "/api/v1/tickets?field_verdicts=flag&list_id=t&manual_order=1&per_page=2&sort=title"
	// A manual list with no reader sort still sends the config sort; rela
	// applies the stored order on top when manual_order is set.
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		rest: v1.ListResponse{Meta: v1.ListMeta{ManualOrder: true}, Data: []v1.Entity{ticketRow("T-1", "open", true), ticketRow("T-2", "doing", false)}},
	}}
	b := build(t, api, cfg, "/list/t")
	if act(b.Page, "move") == nil || len(contentMarkup(b.Page)) != 1 {
		t.Fatalf("manual list has no move: %+v", contentMarkup(b.Page))
	}
	out := submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-2", Target: "rows", Values: map[string]any{"before": "T-1"}})
	if out.Outcome != halyard.Stored || !strings.HasPrefix(api.writes[0].path, "/api/v1/_list_order?") ||
		api.writes[0].body != `{"id":"T-2","before":"T-1"}` {

		t.Errorf("move = %+v %+v", out, api.writes)
	}
	out = submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-1", Target: "rows", Values: map[string]any{"before": ""}})
	if out.Outcome != halyard.Stored || api.writes[1].body != `{"id":"T-1","after":"T-2"}` {
		t.Errorf("move to end = %+v %+v", out, api.writes)
	}

	// A bulk submit through the page: the binding checks the shape, the
	// list deletes each row.
	out = submitOn(t, b, halyard.Submit{Action: "delete", Subjects: []string{"T-1", "T-2"}})
	if out.Outcome != halyard.Stored || len(api.writes) != 4 || api.writes[3].path != "/api/v1/tickets/T-2" {
		t.Errorf("bulk delete = %+v %+v", out, api.writes)
	}
	if !act(b.Page, "delete").Many || act(b.Page, "move").Many {
		t.Error("delete is not a bulk action, or move is")
	}
	ls := listSubmitOf(t, api, cfg, "/list/t")
	del := &halyard.Action{Kind: halyard.KindOpen, ID: "delete"}
	if out, _ := ls.submitMany(context.Background(), del, []string{"T-1", "T-9"}); out.Outcome != halyard.Refused ||
		out.Refused[0].Code != halyard.CodeUnknownAction {

		t.Errorf("bulk with a foreign subject = %+v", out)
	}
	if out, _ := ls.submitMany(context.Background(), del, []string{"T-1", "T-1"}); out.Refused[0].Code != halyard.CodeInvalid {
		t.Errorf("bulk with a repeat = %+v", out)
	}
	api.fail = map[string]*source.APIError{"DELETE /api/v1/tickets/T-2": {Status: http.StatusForbidden}}
	out, _ = ls.submitMany(context.Background(), del, []string{"T-1", "T-2"})
	if out.Outcome != halyard.Stored || len(out.Warnings) != 1 || out.Warnings[0].Subject != "T-2" {
		t.Errorf("bulk with one refusal = %+v", out)
	}
}

// listSubmitOf builds the list page at path again and returns its submit
// state, for submitMany, which halyard.Submit cannot reach yet.
func listSubmitOf(t *testing.T, api *fakeAPI, cfg *v1.Config, path string) *listSubmit {
	t.Helper()
	tg, _ := ParseTarget(path)
	lb, _, err := makeList(context.Background(), Input{Reads: api, Writes: api, API: api, Config: cfg, Target: tg,
		Args: map[string]string{"id": strings.TrimPrefix(tg.Segs[1], "")}})
	if err != nil {
		t.Fatal(err)
	}
	return lb.sub
}

// dec decodes props through JSON, as a client gets them.
func dec[T any](t *testing.T, props halyard.Props, f func(map[string]any) (T, []manifest.Problem, bool)) T {
	t.Helper()
	b, _ := json.Marshal(props)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	v, probs, ok := f(m)
	if !ok {
		t.Fatalf("props %v do not decode: %v", m, probs)
	}
	return v
}

func boardCfg(swim bool) *v1.Config {
	b, _ := json.Marshal(map[string]any{
		"entity": "ticket", "title": "Board", "column_property": "status", "quick_add": true,
		"columns":         []map[string]any{{"value": "open", "label": "Open"}, {"value": "doing", "collapsed": true}, {"value": "done"}},
		"card":            map[string]any{"title": "title", "fields": []map[string]any{{"property": "team"}}},
		"filter_controls": []map[string]any{{"property": "team"}},
		"cell_colors":     map[string]any{"done": map[string]any{"a": map[string]string{"color": "green"}}},
	})
	cfg := &v1.Config{}
	_ = json.Unmarshal([]byte(`{"kanbans":{"b":`+string(b)+`}}`), cfg)
	if swim {
		k := cfg.Kanbans["b"]
		k.SwimlaneProperty = "team"
		cfg.Kanbans["b"] = k
	}
	return cfg
}

//go:fix inline
func strp(s string) *string { return new(s) }

func TestKanbanPage(t *testing.T) {
	rest := "/api/v1/tickets?field_verdicts=status&filter%5Bteam%5D=a&group_by=status&kanban_id=b&per_group=25"
	moving := ticketRow("T-1", "open", false)
	moving.Properties["team"] = "a"
	trs := map[string][]v1.Transition{"status": {{To: "doing", Allowed: true}, {To: "done", Allowed: false}}}
	moving.Transitions = &trs
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{rest: v1.ListResponse{
		Data: []v1.Entity{moving, ticketRow("T-2", "done", false)},
		Meta: v1.ListMeta{Groups: []v1.ListGroup{
			{Key: map[string]*string{"status": new("open")}, Total: 7, IDs: []string{"T-1"}},
			{Key: map[string]*string{"status": new("done")}, Total: 1, IDs: []string{"T-2"}},
		}},
	}}}
	b := build(t, api, boardCfg(false), "/kanban/b?filter_team=a")
	p := b.Page
	if p.Lens != vocab.TypeBoardV1 || len(contentMarkup(p)) != 3 || b.Live[0].Path != rest {
		t.Fatalf("board = %s %d lanes, live %+v", p.Lens, len(contentMarkup(p)), b.Live)
	}
	open := dec(t, contentMarkup(p)[0].Props, vocab.DecodeGroupV1)
	doing := dec(t, contentMarkup(p)[1].Props, vocab.DecodeGroupV1)
	if open.Count != 7 || !doing.Collapsed || doing.Count != 0 || contentMarkup(p)[1].Label != "Doing" {
		t.Errorf("lanes = %+v %+v", open, doing)
	}
	if cls := p.Classes[contentBlocks(p)[0].Class]; !slices.Equal(cls.Drop, []string{"lane:doing"}) {
		t.Errorf("card with transitions drops on %v, want lane:doing", cls.Drop)
	}
	if cls := p.Classes[contentBlocks(p)[1].Class]; !slices.Equal(cls.Drop, []string{"*"}) {
		t.Errorf("card without transitions drops on %v", cls.Drop)
	}
	if cls := p.Classes[contentBlocks(p)[1].Class]; cls.Select != "ticket" {
		t.Errorf("card select = %q, want the entity type", cls.Select)
	}
	if a := act(p, "fold:lane:doing"); a == nil || a.Label != "Expand" || !strings.Contains(a.To, "fold=doing") {
		t.Errorf("fold of a collapsed lane = %+v", a)
	}
	if act(p, "more") == nil {
		t.Error("a lane with more cards than shown has no more action")
	}
	out := submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-1", Target: "lane:doing",
		Preconditions: map[string]string{"status": "s-T-1"}})
	if out.Outcome != halyard.Stored || api.writes[0].body != `{"properties":{"status":"doing"},"preconditions":{"properties":{"status":"s-T-1"}}}` {
		t.Errorf("move = %+v %+v", out, api.writes)
	}
	if a := act(p, "add:lane:done"); a == nil || a.Props["lane"] != "lane:done" || a.Scope.Level != halyard.LevelMarkup ||
		a.Scope.Target.ID != "form:add:lane:done" {

		t.Fatalf("quick add of lane done = %+v", a)
	}
	out = submitOn(t, b, halyard.Submit{Action: "add:lane:done", Subject: "form:add:lane:done", Values: map[string]any{"title": " New "}})
	if out.Outcome != halyard.Stored || api.writes[1].path != "/api/v1/tickets" ||
		api.writes[1].body != `{"properties":{"status":"done","title":"New"}}` {

		t.Errorf("quick add = %+v %+v", out, api.writes)
	}
	out = submitOn(t, b, halyard.Submit{Action: "add:lane:done", Subject: "form:add:lane:done", Values: map[string]any{"title": ""}})
	if out.Outcome != halyard.Refused {
		t.Errorf("quick add without title = %+v", out)
	}
}

func TestKanbanSwimlanes(t *testing.T) {
	rest := "/api/v1/tickets?field_verdicts=status&group_by=status%2Cteam&kanban_id=b&per_group=25"
	row := ticketRow("T-1", "done", false)
	row.Properties["team"] = "a"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{rest: v1.ListResponse{
		Data: []v1.Entity{row},
		Meta: v1.ListMeta{Groups: []v1.ListGroup{
			{Key: map[string]*string{"status": new("done"), "team": new("a")}, Total: 1, IDs: []string{"T-1"}},
		}},
	}}}
	b := build(t, api, boardCfg(true), "/kanban/b")
	p := b.Page
	if len(contentMarkup(p)) != 8 || contentMarkup(p)[0].Kind != vocab.TypeGroupV1 || contentMarkup(p)[3].ID != "lane:a/done" {
		t.Fatalf("swimlane markup = %+v", contentMarkup(p))
	}
	if l := dec(t, contentMarkup(p)[3].Props, vocab.DecodeGroupV1); vocab.DecorTone(contentMarkup(p)[3].Decor) != vocab.ToneSuccess || l.Count != 1 {
		t.Errorf("cell a/done = %+v", l)
	}
	out := submitOn(t, b, halyard.Submit{Action: "move", Subject: "T-1", Target: "lane:b/open",
		Preconditions: map[string]string{"status": "s-T-1"}})
	if out.Outcome != halyard.Stored || !strings.Contains(api.writes[0].body, `"team":"b"`) {
		t.Errorf("swimlane move = %+v %+v", out, api.writes)
	}
}

func TestSearchInboxPile(t *testing.T) {
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/_search?limit=50&q=bug": v1.ListResponse{Data: []v1.Entity{{ID: "T-1", Type: "ticket", Title: "A bug"}},
			Meta: v1.ListMeta{Capped: true, Total: 100}},
		"/api/v1/_search?limit=50&q=bug&type=ticket": v1.ListResponse{Data: []v1.Entity{{ID: "T-1", Type: "ticket", Title: "A bug"}},
			Meta: v1.ListMeta{Total: 1}},
		"/api/v1/_inbox": v1.Inbox{UnreadChannels: []v1.InboxUnread{{Channel: v1.InboxChannel{Anchor: "T-1", EntityType: "ticket",
			AnchorTitle: "One", Type: "chat"}, Unread: 2, LastSeq: 9}}},
		"/api/v1/_piles": v1.PileList{Piles: []v1.PileSummary{{ID: "p1", Key: "favorites", Name: "Favorites"}}},
		"/api/v1/_piles/p1": v1.Pile{PileSummary: v1.PileSummary{ID: "p1", Name: "Favorites"},
			Items: []v1.PileItem{{ID: "T-1", Type: "ticket", Title: "One", Address: "ticket/T-1"}}},
	}}
	cfg := &v1.Config{}
	if p := build(t, api, cfg, "/search").Page; contentBlocks(p)[0].ID != "hint" {
		t.Errorf("empty search = %+v", contentBlocks(p))
	}
	s := build(t, api, cfg, "/search?q=bug").Page
	if o := act(s, "open:ticket/T-1"); len(s.Warnings) != 1 || o.To != "/entity/ticket/T-1?panel=1" || o.Region != InspectorRegion {
		t.Errorf("search = %+v", s)
	}
	if tv, _, _ := vocab.DecodeTableV1(s.Props); leadMarkdown(s, "lead:count") != "100+ results" || len(tv.Columns) != 1 {
		t.Errorf("search header and columns = %+v", tv)
	}
	if f := inputsOf(s, act(s, "search")); len(f) != 2 || f[1].Name != "type" || len(f[1].Choices) < 2 {
		t.Errorf("search form = %+v", f)
	}
	if got := leadMarkdown(build(t, api, cfg, "/search?q=bug&type=ticket").Page, "lead:count"); got != "1 result" {
		t.Errorf("typed search header = %q", got)
	}
	off := &fakeAPI{schema: navSchema(), gets: map[string]any{}}
	if p := build(t, off, cfg, "/s/x/inbox").Page; contentBlocks(p)[0].ID != "off" {
		t.Errorf("inbox without realtime = %+v", contentBlocks(p))
	}
	ib := build(t, api, cfg, "/inbox")
	if len(contentMarkup(ib.Page)) != 1 || ib.Live[0].Path != "/api/v1/_inbox" {
		t.Errorf("inbox = %+v", contentMarkup(ib.Page))
	}
	if out := submitOn(t, ib, halyard.Submit{Action: "read", Subject: "unread:0"}); out.Outcome != halyard.Stored ||
		api.writes[0].path != "/api/v1/tickets/T-1/_channels/chat/_read" {

		t.Errorf("mark read = %+v %+v", out, api.writes)
	}
	pb := build(t, api, cfg, "/pile/favorites")
	if pb.Page.Title != "Favorites" {
		t.Errorf("pile = %+v", pb.Page)
	}
	if out := submitOn(t, pb, halyard.Submit{Action: "remove", Subject: "ticket/T-1"}); out.Outcome != halyard.Stored ||
		api.writes[1].path != "/api/v1/_piles/p1/items/_remove" || api.writes[1].body != `{"items":["ticket/T-1"]}` {

		t.Errorf("remove = %+v %+v", out, api.writes)
	}
}

func TestNavHelpers(t *testing.T) {
	for p, want := range map[string]bool{"/a": true, "": false, "//x": false, "/a#b": false, "/a\nb": false, "a": false} {
		if validPath(p) != want {
			t.Errorf("validPath(%q) = %v", p, !want)
		}
	}
	if inSpace("x y", "/") != "/s/x%20y/dashboard" || inSpace("", "/list/a") != "/list/a" {
		t.Error("inSpace")
	}
	if toneOf("error") != "danger" || toneOf("zzz") != "neutral" || iconOf("rocket") == "" {
		t.Error("toneOf, iconOf")
	}
	if sidePath(Target{Space: "ops"}) != "/s/ops/_side" || sidePath(Target{}) != "/_side" {
		t.Error("sidePath")
	}
	ids := ids{}
	if ids.next("a") != "a" || ids.next("a") != "a:2" {
		t.Error("ids")
	}
	if strProp([]any{"a", true, 2.5}) != "a, yes, 2.5" {
		t.Error("strProp")
	}
	_ = url.Values{}
}

func TestSetSide(t *testing.T) {
	p := &halyard.Page{}
	tg, _ := ParseTarget("/s/ops/entity/ticket/T-1")
	SetSide(p, tg)
	if p.Menu != "/s/ops/_side" || len(p.Regions) != 1 ||
		p.Regions[0].ID != PeekRegion || p.Regions[0].Type != vocab.TypeFlyoutV1 || p.Regions[0].Path != "" {

		t.Errorf("menu %q regions = %+v, want the space's side page and the flyout", p.Menu, p.Regions)
	}
	// A page with its own regions keeps them and still gets the menu.
	own := &halyard.Page{Regions: []halyard.Region{}}
	SetSide(own, tg)
	if own.Menu != "/s/ops/_side" || len(own.Regions) != 0 {
		t.Errorf("own regions: menu %q regions %+v", own.Menu, own.Regions)
	}
	side := &halyard.Page{}
	tg, _ = ParseTarget("/s/ops/_side")
	SetSide(side, tg)
	if side.Regions != nil || side.Menu != "/s/ops/_side" {
		t.Errorf("the side page: menu %q regions %+v, want itself and none", side.Menu, side.Regions)
	}
}

func TestValues(t *testing.T) {
	schema := navSchema()
	tk := schema.Entities["ticket"]
	tk.Properties["kind"] = v1.PropertyDef{Type: "kind_t"}
	tk.Properties["prio"] = v1.PropertyDef{Type: "enum", Values: []string{"hi"}, Labels: map[string]string{"hi": "High!"}}
	schema.Entities["ticket"] = tk
	schema.Types = map[string]v1.CustomType{"kind_t": {Values: []string{"in-progress", "new feature"}}}
	cfg := &v1.Config{Styles: map[string]map[string]string{
		"kind_t": {"in-progress": "badge-orange", "new_feature": "kit-grey-700"},
		"status": {"open": "badge-blue", "done": "custom-brand"},
	}}
	v := NewValues(schema, cfg, LangEN)
	for _, c := range []struct {
		prop  string
		val   any
		text  string
		color *vocab.Swatch
		tone  string
	}{
		{"kind", "in-progress", "In-progress", swatch(1, 2), vocab.ToneActive},
		{"kind", "new feature", "New Feature", swatch(2, 2), ""},
		{"prio", "hi", "High!", nil, ""},
		{"status", "open", "Open", swatch(1, 3), ""},
		{"status", "done", "Done", swatch(3, 3), vocab.ToneSuccess},
		{"title", "plain text", "plain text", nil, ""},
		{"flag", true, "Yes", nil, ""},
		{"status", []any{"open", "done"}, "Open, Done", swatch(1, 3), ""},
	} {
		if got := v.Text("ticket", c.prop, c.val); got != c.text {
			t.Errorf("Text(%s, %v) = %q, want %q", c.prop, c.val, got, c.text)
		}
		if got := v.Swatch("ticket", c.prop, c.val); !reflect.DeepEqual(got, c.color) {
			t.Errorf("Swatch(%s, %v) = %+v, want %+v", c.prop, c.val, got, c.color)
		}
		if got := v.Tone("ticket", c.prop, c.val); got != c.tone {
			t.Errorf("Tone(%s, %v) = %q, want %q", c.prop, c.val, got, c.tone)
		}
	}
	var lk FieldLook
	if f := v.Field("ticket", "status", "Status", "open", &lk); f.Field != "status" || f.Value != "Open" ||
		len(lk.Looks) != 1 || !reflect.DeepEqual(lk.Looks[0].Color, swatch(1, 3)) {

		t.Errorf("Field = %+v %+v", f, lk)
	}
}

func TestPlaceEmpty(t *testing.T) {
	ms := []halyard.Markup{{ID: "a", Start: "1", End: "1"}, {ID: "b"}, {ID: "c", Start: "2", End: "2"}, {ID: "d"}}
	placeEmpty(ms)
	if ms[1].At != "2" || ms[3].At != "" {
		t.Errorf("at = %q %q", ms[1].At, ms[3].At)
	}
}

func TestExternalHref(t *testing.T) {
	for h, ok := range map[string]bool{"/a": true, "https://x.example/a": true, "http://x": true,
		"//x.example": false, "javascript:alert(1)": false, "https://u:p@x": false, "ftp://x": false, "": false} {
		if (externalHref(h) != "") != ok {
			t.Errorf("externalHref(%q) = %q", h, externalHref(h))
		}
	}
}

// The shell's search path (core 10.5) is the search page with the 20 hits
// a command palette shows; the page asks rela for that many, and a limit
// above the page's own is clamped.
func TestShellSearchPalette(t *testing.T) {
	cfg := &v1.Config{Spaces: []uiconf.Space{{ID: "projecten"}}}
	if s := Shell(context.Background(), cfg); s.Search != "/s/projecten/search?limit=20" {
		t.Errorf("shell search = %q", s.Search)
	}
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/_search?limit=20&q=bug": v1.ListResponse{Data: []v1.Entity{{ID: "T-1", Type: "ticket", Title: "A bug"}},
			Meta: v1.ListMeta{Total: 1, HasMore: true}},
		"/api/v1/_search?limit=50&q=bug": v1.ListResponse{Data: []v1.Entity{}, Meta: v1.ListMeta{}},
	}}
	p := build(t, api, &v1.Config{}, "/search?limit=20&q=bug").Page
	if act(p, "open:ticket/T-1").To != "/entity/ticket/T-1" || act(p, "next").To != "/search?limit=20&page=2&q=bug" {
		t.Errorf("palette search = %+v", p.Actions)
	}
	if p := build(t, api, &v1.Config{}, "/search?limit=500&q=bug").Page; contentBlocks(p)[0].ID != "empty" {
		t.Errorf("clamped search = %+v", contentBlocks(p))
	}
}

// The side page opens a flyout entry in the flyout region, marks main
// entries, never a flyout one, and offers the space's quick create
// actions as main page actions (vocabulary 11.1, 17.1).
func TestSidePageFlyoutMainQuick(t *testing.T) {
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/_piles": v1.PileList{Piles: []v1.PileSummary{{ID: "p1", Name: "Later"}}},
		"/api/v1/_sidebar?space=ops": v1.SidebarResponse{
			Space: "ops", PilesAvailable: true,
			Navigation: []v1.SidebarGroup{{Items: []v1.SidebarItem{
				{Label: "Mine", Href: "/list/mine", Flyout: &v1.SidebarFlyout{List: "mine"}, Weight: "main"},
				{Label: "Open", Href: "/list/open", Weight: "main"},
				{Label: "Later", Pile: "Later", Weight: "main"},
				{Label: "Other", Href: "/list/other"},
			}}},
			QuickCreate: []v1.SidebarQuickCreate{
				{Type: "ticket", Label: "Nieuwe taak", TypeLabel: "Ticket", Form: "new_ticket"},
				{Type: "bug", TypeLabel: "Bug", Form: "new_bug"},
				{Type: "none", TypeLabel: "None"},
			},
		},
	}}
	p := build(t, api, &v1.Config{}, "/s/ops/_side").Page
	api.gets["/api/v1/_piles"] = v1.PileList{}
	after := build(t, api, &v1.Config{}, "/s/ops/_side").Page
	if act(after, "go:pile-name:Later") != nil {
		t.Fatal("lost access but named pile still offered")
	}
	weight := map[string]string{}
	for _, bl := range contentBlocks(p) {
		weight[bl.ID] = "other"
		if a := act(p, "go:"+bl.ID); a != nil && a.Weight == "main" {
			weight[bl.ID] = "main"
		}
	}
	if weight["href:/list/mine"] != "other" || weight["href:/list/open"] != "main" ||
		weight["pile-name:Later"] != "main" || weight["href:/list/other"] != "other" {

		t.Errorf("weights = %v", weight)
	}
	if a := act(p, "go:href:/list/mine"); a == nil || a.Region != PeekRegion || a.To != "/s/ops/list/mine?panel=peek" {
		t.Errorf("flyout entry = %+v", a)
	}
	if a := act(p, "go:href:/list/open"); a == nil || a.Region != "" {
		t.Errorf("page entry = %+v", a)
	}
	// Core reads the keys and main entries off the entry actions (core
	// 10.4, 10.6): the top-level view entries get 1 to 9 in sidebar order,
	// the flyout list too, the pile none; the built-in rows their letters.
	r, err := action.NewResolver(p)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys := map[string]string{"1": "/s/ops/list/mine?panel=peek", "2": "/s/ops/list/open", "3": "/s/ops/list/other",
		"s": "/s/ops/search", "a": "/s/ops/analyze", "d": "/s/ops/dashboard"}
	if got := r.MenuKeys(); !maps.Equal(got, wantKeys) {
		t.Errorf("menu keys = %v, want %v", got, wantKeys)
	}
	var mains []string
	for _, e := range r.MainEntries() {
		mains = append(mains, e.Path)
	}
	if !slices.Equal(mains, []string{"/s/ops/list/open", "/s/ops/pile/Later"}) {
		t.Errorf("main entries = %v", mains)
	}
	if probs := server.CheckMenu(p); len(probs) > 0 {
		t.Errorf("menu problems: %v", probs)
	}
	q := act(p, "quick:ticket")
	if q == nil || q.Kind != halyard.KindOpen || q.Weight != "main" || q.Intent != "task" ||
		q.Scope.Level != halyard.LevelPage || q.Label != "Nieuwe taak" || q.To != "/s/ops/form/new_ticket" {

		t.Errorf("quick action = %+v", q)
	}
	if q := act(p, "quick:bug"); q == nil || q.Label != "New Bug" {
		t.Errorf("default quick label = %+v", q)
	}
	if act(p, "quick:none") != nil {
		t.Error("a quick action without a form was sent")
	}
}

// A list opened in the flyout opens its rows in the flyout too, and gets
// "Open as page"; opened as a screen, its rows open in the inspector.
func TestListInFlyout(t *testing.T) {
	cfg := listCfg()
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/tickets?field_verdicts=flag&list_id=t&per_page=2&sort=title": v1.ListResponse{
			Data: []v1.Entity{ticketRow("T-1", "open", true)}, Meta: v1.ListMeta{Total: 1, Page: 1, PerPage: 2}},
	}}
	for _, path := range []string{"/list/t?panel=peek", "/list/t"} {
		p := build(t, api, cfg, path).Page
		o := act(p, "open")
		peek := strings.Contains(path, "peek")
		switch {
		case o == nil:
			t.Fatalf("%s: no open action", path)
		case peek && (o.Region != PeekRegion || !strings.HasSuffix(o.To, "panel=peek")):
			t.Errorf("%s: row open = %+v, want the flyout", path, o)
		case !peek && o.Region != InspectorRegion:
			t.Errorf("%s: row open = %+v, want the inspector", path, o)
		}
		if peek && act(p, "open-page") == nil {
			t.Errorf("%s: no Open as page", path)
		}
	}
}

// The menu carries navigation keys (core 10.4): the SPA's g-sequence
// letters on Dashboard, Search, Analysis and Inbox, and 1 to 9 on the
// top-level view entries in sidebar order. Action entries, entries in a
// named group and the default dashboard get no digit.
func TestSideNavKeys(t *testing.T) {
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/_sidebar?space=projecten": v1.SidebarResponse{
			Space: "projecten",
			Navigation: []v1.SidebarGroup{
				{Items: []v1.SidebarItem{
					{Label: "Overzicht", Href: "/dashboard"},
					{Label: "Mijn taken", Href: "/list/mijn_taken"},
					{Label: "Run", Action: "x"},
					{Label: "Tijdlijn", Href: "/gantt/portfolio"},
				}},
				{Group: "Meer", Items: []v1.SidebarItem{{Label: "Other", Href: "/list/other"}}},
			},
		},
	}}
	cfg := &v1.Config{Channels: map[string]uiconf.ChannelPresentation{"c": {}}}
	p := build(t, api, cfg, "/s/projecten/_side").Page
	r, err := action.NewResolver(p)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"d": "/s/projecten/dashboard",
		"s": "/s/projecten/search",
		"a": "/s/projecten/analyze",
		"i": "/s/projecten/inbox",
		"1": "/s/projecten/list/mijn_taken",
		"2": "/s/projecten/gantt/portfolio",
	}
	if got := r.MenuKeys(); !maps.Equal(got, want) {
		t.Errorf("menu keys = %v, want %v", got, want)
	}
}

// The shell opens a flyout entry of the first space in the flyout region
// and marks its main entries (core 10, 10.2.3).
func TestShellFlyoutAndMain(t *testing.T) {
	cfg := &v1.Config{
		Lists: map[string]v1.List{"mine": {}, "all": {}, "other": {}},
		Spaces: []uiconf.Space{{ID: "work", Navigation: []uiconf.NavigationEntry{
			{Label: "Mine", List: "mine", NavPlacement: uiconf.NavPlacement{Open: "flyout"}},
			{Group: "G", Items: []uiconf.NavigationEntry{{Label: "All", List: "all", NavPlacement: uiconf.NavPlacement{Weight: "main"}}}},
			{Label: "Search", AppPages: uiconf.AppPages{Search: true}, NavPlacement: uiconf.NavPlacement{Weight: "main"}},
		}}},
	}
	// The menu is the first space's side page; the shell declares the
	// flyout. The side page marks main and flyout entries (TestSidePageFlyoutMainQuick).
	s := Shell(context.Background(), cfg)
	if s.Menu != "/s/work/_side" || len(s.Regions) != 1 || s.Regions[0].ID != PeekRegion || s.Regions[0].Type != vocab.TypeFlyoutV1 {
		t.Errorf("shell menu %q regions %+v", s.Menu, s.Regions)
	}
}

// A project without `navigation:` lists the dashboard and every view on
// the side page, one section per kind, without digit keys. Navigation that
// the user's permissions filter to nothing is still configured: the side
// page then lists no views (second half).
func TestSideViewsWithoutNavigation(t *testing.T) {
	api := &fakeAPI{gets: map[string]any{"/api/v1/_sidebar": v1.SidebarResponse{}}}
	cfg := &v1.Config{Lists: map[string]v1.List{"b": beeList(), "a": {}}, Gantts: map[string]uiconf.Gantt{"k": {}}}
	p := build(t, api, cfg, "/_side").Page
	var got []string
	for _, b := range contentBlocks(p) {
		if a := act(p, "go:"+b.ID); a != nil {
			got = append(got, b.Label+"="+a.To+"/"+a.Key)
		}
	}
	want := []string{"Dashboard=/dashboard/d", "a=/list/a/", "Bees=/list/b/", "k=/gantt/k/"}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("side entries %v lack %q", got, w)
		}
	}
	if i, j := slices.Index(got, "a=/list/a/"), slices.Index(got, "Bees=/list/b/"); i > j {
		t.Errorf("views out of id order: %v", got)
	}

	cfg.Navigation = []uiconf.NavigationEntry{{Label: "Hidden", List: "a"}}
	p = build(t, api, cfg, "/_side").Page
	for _, b := range contentBlocks(p) {
		if strings.HasPrefix(b.ID, "view:") {
			t.Errorf("views listed although navigation is configured: %s", b.ID)
		}
	}
}

// The router's shell opens on the home rela's sidebar names for the user's
// first space, in the space the sidebar resolved. A failed sidebar read,
// and a home no route builds, leave the dashboard.
func TestRouterShellHome(t *testing.T) {
	cfg := &v1.Config{Spaces: []uiconf.Space{{ID: "projecten"}, {ID: "other"}}}
	sidebar := "/api/v1/_sidebar?space=projecten"
	cases := []struct {
		name string
		sb   any
		home string
		menu string
	}{
		{"home", v1.SidebarResponse{Space: "projecten", Spaces: []v1.SidebarSpace{
			{ID: "projecten", Home: "/list/mijn_taken"}, {ID: "other", Home: "/kanban/b"}}},
			"/s/projecten/list/mijn_taken", "/s/projecten/_side"},
		{"other space", v1.SidebarResponse{Space: "other", Spaces: []v1.SidebarSpace{{ID: "other", Home: "/kanban/b"}}},
			"/s/other/kanban/b", "/s/other/_side"},
		{"unserved", v1.SidebarResponse{Space: "projecten", Spaces: []v1.SidebarSpace{{ID: "projecten", Home: "/nowhere/x"}}},
			"/s/projecten/dashboard", "/s/projecten/_side"},
		{"no home", v1.SidebarResponse{Space: "projecten", Spaces: []v1.SidebarSpace{{ID: "projecten"}}},
			"/s/projecten/dashboard", "/s/projecten/_side"},
		{"sidebar fails", nil, "/s/projecten/dashboard", "/s/projecten/_side"},
	}
	for _, c := range cases {
		api := &fakeAPI{gets: map[string]any{}}
		if c.sb != nil {
			api.gets[sidebar] = c.sb
		}
		r, err := New(api)
		if err != nil {
			t.Fatal(err)
		}
		if s := r.Shell(context.Background(), cfg); s.Home != c.home || s.Menu != c.menu {
			t.Errorf("%s: shell home %q menu %q, want %q %q", c.name, s.Home, s.Menu, c.home, c.menu)
		}
	}
}

func TestListBusyAndFace(t *testing.T) {
	cfg := listCfg()
	l := cfg.Lists["t"]
	l.Columns = nil
	if err := json.Unmarshal([]byte(`{"columns":[{"busy":"run"},{"face":true}]}`), &l.List); err != nil {
		t.Fatal(err)
	}
	cfg.Lists["t"] = l
	row := ticketRow("T-1", "open", false)
	if err := json.Unmarshal([]byte(`{"_world":{"face":"working"},"_busy":[{"state":"running"}]}`), &row); err != nil {
		t.Fatal(err)
	}
	rest := "/api/v1/tickets?busy=run&list_id=t&per_page=2&sort=title"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{rest: v1.ListResponse{Data: []v1.Entity{row}}}}
	b := build(t, api, cfg, "/list/t")
	text := valueText(contentBlocks(b.Page)[0].Props)
	if !strings.Contains(text, "working") || !strings.Contains(text, "running") || b.Live[0].Path != rest {
		t.Fatal(text, b.Live)
	}
}

func TestPrivatePileMoveNeedsCapabilityAndFaces(t *testing.T) {
	pile := map[string]any{"id": "personal", "name": "Work", "items": []v1.PileItem{{ID: "T-1", Face: "a", Type: "ticket", Address: "T-1@a"}, {ID: "T-1", Face: "b", Type: "ticket", Address: "T-1@b"}}}
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{"/api/v1/_piles": v1.PileList{}, "/api/v1/_piles/personal": pile}}
	open := func() Built { return build(t, api, &v1.Config{}, "/pile/personal") }
	if act(open().Page, "move") != nil {
		t.Fatal("old server offered move")
	}
	pile["movable"] = true
	b := open()
	out := submitOn(t, b, halyard.Submit{Action: "move", Subject: "ticket/T-1@b", Target: "rows", Values: map[string]any{"before": "ticket/T-1@a"}})
	if out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0].path != "/api/v1/_piles/personal/items/_move" || api.writes[0].body != `{"item":"T-1@b","before":"T-1@a"}` {
		t.Fatal(out, api.writes)
	}
	pile["locked"] = true
	if act(open().Page, "move") != nil {
		t.Fatal("locked pile offered move")
	}
}

func TestRecordTitle(t *testing.T) {
	for _, label := range []string{"", "T-1"} {
		if got := recordTitle(LangNL, label, "T-1"); got != "Zonder titel" {
			t.Errorf("caption %q", got)
		}
	}
	if got := recordTitle(LangNL, "First", "T-1"); got != "First" {
		t.Errorf("caption %q", got)
	}
}

func TestNamedDashboardFlyout(t *testing.T) {
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/_sidebar?space=ops": v1.SidebarResponse{
			Space: "ops",
			Navigation: []v1.SidebarGroup{{Items: []v1.SidebarItem{
				{Label: "Mine", Href: "/dashboard/mine", Flyout: &v1.SidebarFlyout{Dashboard: "mine"}},
				{Label: "Team", Href: "/dashboard/team"},
			}}},
		},
	}}
	p := build(t, api, &v1.Config{}, "/s/ops/_side").Page
	if a := act(p, "go:href:/dashboard/mine"); a == nil || a.Region != PeekRegion || a.To != "/s/ops/dashboard/mine?panel=peek" || a.Key != "1" {
		t.Errorf("dashboard flyout = %+v", a)
	}
	if a := act(p, "go:href:/dashboard/team"); a == nil || a.Region != "" || a.To != "/s/ops/dashboard/team" {
		t.Errorf("dashboard page = %+v", a)
	}
}

func TestGeneratedMenuInitial(t *testing.T) {
	b := sideBuild{ids: ids{}, page: &halyard.Page{}, items: map[string]v1.NavItemList{
		"active": {Entries: []v1.NavItem{
			{Type: "project", ID: "P1", Label: "Roadmap", Initial: "É", Status: &v1.NavStatus{Count: 3}},
			{Type: "project", ID: "P2", Label: "Unassigned"},
		}},
	}}
	b.addGenerated(v1.SidebarGroup{ItemsKey: "active"})
	first, _, _ := decodeRec(b.page.Blocks[0])
	second, _, _ := decodeRec(b.page.Blocks[1])
	if first.fieldValue("initial") != "É" || first.fieldValue("count") != "3" || second.fieldValue("initial") != "" || second.Icon != "document" {
		t.Fatalf("generated entries: %+v", b.page.Blocks)
	}
}

func TestPileDestinations(t *testing.T) {
	api := &fakeAPI{gets: map[string]any{}}
	api.gets["/api/v1/_piles"] = v1.PileList{Piles: []v1.PileSummary{
		{ID: "old", Name: "Notices"},
		{ID: "system", Key: "alerts", Name: "NOTICES", Locked: true, ReadState: true},
		{ID: "star", Locked: true},
	}}
	if stackInput(t.Context(), api) != nil {
		t.Fatal("offered a system or legacy pile")
	}
	api.gets["/api/v1/_piles"] = v1.PileList{Piles: []v1.PileSummary{{ID: "mine", Name: "Notices"}}}
	if in := stackInput(t.Context(), api); in == nil || in.Value != "mine" {
		t.Fatal("hid a personal pile without a notification declaration")
	}
}

func TestEmptyPileKeepsSubscription(t *testing.T) {
	for _, pile := range []v1.Pile{{ReadState: true, Locked: true}, {}, {Locked: true}} {
		api := &fakeAPI{schema: navSchema(), gets: map[string]any{"/api/v1/_piles": v1.PileList{}, "/api/v1/_piles/work": pile}}
		b := build(t, api, &v1.Config{}, "/pile/work")
		if b.Page.Lens != "" || len(b.Page.Blocks) != 1 || b.Page.Blocks[0].ID != "empty:pile" || len(b.Live) == 0 || len(b.Page.Actions) != 0 || (b.Page.Blocks[0].Label == "You're all caught up") != pile.ReadState {
			t.Fatalf("empty pile: %+v", b.Page)
		}
	}
}

func TestFlyoutScreen(t *testing.T) {
	for _, tt := range []struct{ region, path, want string }{
		{PeekRegion, "/dashboard/mine?panel=peek", "/dashboard/mine"},
		{PeekRegion, "/list/tasks?q=a%26b&panel=peek&edit_body=1", "/list/tasks?q=a%26b"},
		{InspectorRegion, "/item?panel=1", ""},
		{PeekRegion, "/list/tasks", ""},
		{PeekRegion, "//host?panel=peek", ""},
	} {
		if got := FlyoutScreen(tt.region, tt.path); got != tt.want {
			t.Errorf("%s: got %q want %q", tt.path, got, tt.want)
		}
	}
}
