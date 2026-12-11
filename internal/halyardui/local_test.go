package halyardui_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

func oneTicket(title string) fixture {
	return fixture{entities: []testEntity{ent("TKT-1", "ticket", "title", title)}}
}

// Host.API refuses a context that did not pass the /api/ edge, so the
// Halyard source cannot write without one.
func TestLocal_WriteWithoutEdgeIsRefused(t *testing.T) {
	p := openProject(t, oneTicket("before"))
	src, err := source.New(p.host.API)
	if err != nil {
		t.Fatal(err)
	}
	_, err = src.PatchEntity(context.Background(), "tickets", "TKT-1", source.Patch{Properties: map[string]string{"title": "after"}})
	if pr := source.AsAPIError(err); pr == nil || pr.Status != http.StatusUnauthorized {
		t.Fatalf("PatchEntity without an edge = %v, want a 401 problem", err)
	}
	if got := pageTitle(t, p.handler, "/entity/ticket/TKT-1"); got != "before" {
		t.Fatalf("title = %q, want it unchanged", got)
	}
}

// caps keep a page to the types the client renders; a malformed value is a
// 400 that does not echo it.
func TestLocal_Caps(t *testing.T) {
	h := openProject(t, oneTicket("one")).handler
	tests := []struct {
		name string
		caps string
		want int
	}{
		{"none", "", http.StatusOK},
		{"unknown type", "board@1,chart@2", http.StatusOK},
		{"malformed", "<script>bad", http.StatusBadRequest},
		{"duplicate param", "", http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var rec *httptest.ResponseRecorder
			if tc.name == "duplicate param" {
				rec = serveGet(h, halyardui.Prefix+"/page?path=/entity/ticket/TKT-1&caps=a@1&caps=b@1")
			} else {
				rec = halyardPage(h, "/entity/ticket/TKT-1", tc.caps)
			}
			if rec.Code != tc.want {
				t.Fatalf("caps %q = %d %s, want %d", tc.caps, rec.Code, rec.Body, tc.want)
			}
			if tc.caps != "" && strings.Contains(rec.Body.String(), tc.caps) {
				t.Errorf("answer %s echoes the caps value", rec.Body)
			}
			if rec.Code != http.StatusOK {
				return
			}
			p := decodePage(t, rec)
			for _, b := range p.Blocks {
				if b.Type != baseline.TypeEntryV1 && b.Type != baseline.TypeInputV1 {
					t.Errorf("block %s has type %s outside the baseline", b.ID, b.Type)
				}
			}
			for _, mk := range p.Markup {
				if mk.Kind != baseline.TypeSectionV1 && mk.Kind != baseline.TypeFormV1 {
					t.Errorf("markup %s has kind %s outside the baseline", mk.ID, mk.Kind)
				}
			}
		})
	}
}

// A field action writes through PATCH with the version token as the
// precondition: a current token stores, a stale one is refused as stale
// with the field's path, and a soft condition comes back as a warning.
func TestLocal_SubmitOutcomes(t *testing.T) {
	h := openProject(t, fixture{entities: []testEntity{
		ent("TKT-1", "ticket", "title", "one"),
		ent("TKT-2", "ticket", "status", "open"),
	}}).handler

	p := decodePage(t, halyardPage(h, "/entity/ticket/TKT-1", entityCaps))
	token := p.Blocks[0].V["title"]
	if token == "" {
		t.Fatalf("entity block has no version token for title: %+v", p.Blocks[0])
	}
	if out := setTitle(t, h, p, "two", token); out.Outcome != halyard.Stored {
		t.Fatalf("submit with a current token = %+v, want stored", out)
	}
	if got := pageTitle(t, h, "/entity/ticket/TKT-1"); got != "two" {
		t.Errorf("title after the write = %q, want two", got)
	}

	out := setTitle(t, h, p, "three", token)
	if out.Outcome != halyard.Refused || len(out.Refused) != 1 || out.Refused[0].Code != halyard.CodeStale ||
		out.Refused[0].Path != "/fields/title" || out.Refused[0].Subject != "form" {

		t.Fatalf("submit with a stale token = %+v, want refused stale on /fields/title", out)
	}

	// The properties section is an autosave form (core 6.5.4): its markup
	// carries the tokens.
	p2 := decodePage(t, halyardPage(h, "/entity/ticket/TKT-2", entityCaps))
	var statusToken string
	for _, mk := range p2.Markup {
		if mk.ID == "form:props:s0" {
			statusToken = mk.V["status"]
		}
	}
	out = submit(t, h, halyard.Submit{Path: "/entity/ticket/TKT-2", Action: "save:s0",
		Subject: "form:props:s0", Values: map[string]any{"status": "done"},
		Preconditions: map[string]string{"status": statusToken}}, entityCaps)
	if out.Outcome != halyard.Stored || len(out.Warnings) == 0 {
		t.Fatalf("submit on a ticket without a title = %+v, want stored with a warning", out)
	}
	if w := out.Warnings[0]; w.Path != "/fields/title" || w.Code == "" {
		t.Errorf("warning = %+v, want one on /fields/title", w)
	}

	out = submit(t, h, halyard.Submit{Path: "/entity/ticket/TKT-1", Action: "set:nosuchfield",
		Subject: "entity", Field: "nosuchfield", Values: map[string]any{"value": "x"}}, entityCaps)
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeUnknownAction {
		t.Errorf("submit of an action not on the page = %+v, want unknown_action", out)
	}
}

// setTitle sets the title of the entity page p through the form page its
// title field action opens, with token as the precondition ("" for none).
func setTitle(t *testing.T, h http.Handler, p *halyard.Page, value, token string) *halyard.Outcome {
	t.Helper()
	var to string
	for _, a := range p.Actions {
		if a.ID == "set:title" {
			to = strings.ReplaceAll(a.To, "{id}", "entity")
		}
	}
	if to == "" {
		t.Fatalf("page %s has no title field action", p.Path)
	}
	s := halyard.Submit{Path: to, Action: "set:title", Subject: "form", Values: map[string]any{"value": value}}
	if token != "" {
		s.Preconditions = map[string]string{"title": token}
	}
	return submit(t, h, s, entityCaps)
}

// A submit on a field whose version the page carried is refused as stale
// when it lacks the token, and nothing is written.
func TestLocal_SubmitWithoutTokenIsStale(t *testing.T) {
	h := openProject(t, oneTicket("one")).handler
	p := decodePage(t, halyardPage(h, "/entity/ticket/TKT-1", entityCaps))
	if p.Blocks[0].V["title"] == "" {
		t.Fatalf("entity block has no version token for title: %+v", p.Blocks[0])
	}
	out := setTitle(t, h, p, "two", "")
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeStale || out.Refused[0].Path != "/fields/title" {
		t.Fatalf("submit without the token = %+v, want refused stale on /fields/title", out)
	}
	if got := pageTitle(t, h, "/entity/ticket/TKT-1"); got != "one" {
		t.Fatalf("title = %q, want it unchanged", got)
	}
}

// A page offers set: only for string-valued properties, because the
// action submits the text as typed: an integer keeps its type.
func TestLocal_NoSetForTypedProperties(t *testing.T) {
	h := openProject(t, fixture{entities: []testEntity{ent("TKT-1", "ticket", "title", "t", "points", 3)}}).handler
	p := decodePage(t, halyardPage(h, "/entity/ticket/TKT-1", entityCaps))
	if got := p.Classes["entity"].Edit; !slices.Equal(got, []string{"title"}) {
		t.Fatalf("editable fields = %v, want title only", got)
	}
	out := submit(t, h, halyard.Submit{Path: "/entity/ticket/TKT-1", Action: "set:points",
		Subject: "entity", Field: "points", Values: map[string]any{"value": "4"}}, entityCaps)
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeUnknownAction {
		t.Fatalf("submit on an integer = %+v, want unknown_action", out)
	}
}

// A submit that is not JSON is refused before the provider runs.
func TestLocal_SubmitNeedsJSON(t *testing.T) {
	h := openProject(t, fixture{}).handler
	req := httptest.NewRequest(http.MethodPost, halyardui.Prefix+"/submit",
		strings.NewReader(`{"path":"/search","action":"x"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain submit = %d %s, want 415", rec.Code, rec.Body)
	}
}

// Every lens path of the route table answers a stub page for a configured
// entry and the uniform 404 for an unknown one.
func TestLocal_LensStubs(t *testing.T) {
	h := openProject(t, fixture{dataEntry: `app:
  name: Test App
lists:
  open:
    entity_type: ticket
    title: Open tickets
kanbans:
  board:
    entity_type: ticket
    title: Board
    column_property: status
`}).handler
	for _, path := range []string{"/list/open", "/kanban/board", "/dashboard", "/search", "/s/team/list/open"} {
		if p := decodePage(t, halyardPage(h, path, "")); p.Title == "" || len(p.Blocks) == 0 {
			t.Errorf("%s = %+v, want a titled stub", path, p)
		}
	}
	for _, path := range []string{"/list/nope", "/kanban/nope", "/gantt/x", "/calendar/x", "/grid/x", "/sankey/x",
		"/form/x", "/form/x/TKT-1", "/dashboard/x", "/document/x", "/document/x/TKT-1", "/p/x", "/p/x/tab",
		"/list/../list/open", "/list//open"} {
		if rec := halyardPage(h, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d %s, want 404", path, rec.Code, rec.Body)
		}
	}
	rec := serveGet(h, halyardui.Prefix+"/shell")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"menu":"/_side"`) {
		t.Errorf("shell = %d %s, want the side page as menu", rec.Code, rec.Body)
	}
	if side := halyardPage(h, "/_side", ""); !strings.Contains(side.Body.String(), `"to":"/list/open"`) {
		t.Errorf("side page = %s, want an entry for the list", side.Body)
	}
}

// A stream with nothing to watch ends with 204.
func TestLocal_StaticStreamsEnd(t *testing.T) {
	h := openProject(t, oneTicket("one")).handler
	res := openStream(t, streamServer(t, h), "/search")
	if res.StatusCode != http.StatusNoContent {
		t.Errorf("stub stream = %d, want 204", res.StatusCode)
	}
}

// A stream of an entity page opens with the page as its first frame.
// rela's desktop backend does not run the store watcher, so a write sends
// no further frame here; the provider tests cover the frames after a
// change.
func TestLocal_StreamFirstFrameIsPage(t *testing.T) {
	h := openProject(t, oneTicket("one")).handler
	first := nextFrame(t, frames(t, openStream(t, streamServer(t, h), "/entity/ticket/TKT-1")))
	if first.Page == nil || entryTitle(t, first.Page) != "one" {
		t.Fatalf("first frame = %+v, want the page with title one", first)
	}
}
