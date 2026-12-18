package halyardui_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/frame"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// These tests run rela's server with the Halyard UI, as local_facts_test.go
// does, to cover what the UI must get right under rela's identity, ACL and
// live stream: they replace tests that lived in rela's internal/httpapi.

const aclSchema = `version: "1.0"
entities:
  ticket:
    label: Ticket
    id_prefix: TKT-
    properties:
      title: {type: string, required: true}
  document:
    label: Document
    id_prefix: DOC-
    properties:
      title: {type: string, required: true}
`

// aclFiles is a project with one ticket and one document. Under acl.yaml
// alice reads tickets only and carol may do everything; without it every
// caller may do everything.
func aclFiles(withACL bool) map[string]string {
	files := map[string]string{
		"schema.yaml":                   aclSchema,
		"app.yaml":                      "app: {name: Test App}\n",
		"entities/tickets/TKT-001.md":   "---\nid: TKT-001\ntype: ticket\ntitle: t\n---\n",
		"entities/documents/DOC-001.md": "---\nid: DOC-001\ntype: document\ntitle: d\n---\n",
	}
	if withACL {
		files["acl.yaml"] = `roles:
  viewer: {read: [ticket]}
  editor: {read: ["*"], create: ["*"], update: ["*"], delete: ["*"]}
assignments:
  alice: viewer
  carol: editor
`
	}
	return files
}

// pageRaw is the answer to the page at path for user.
func pageRaw(t *testing.T, base, user, path string) (int, string) {
	t.Helper()
	res := as(t, user, http.MethodGet, base+halyardui.Prefix+"/page?"+
		url.Values{"path": {path}, "caps": {entityCaps}}.Encode(), "")
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(b)
}

// submitAs posts s for user and decodes the outcome.
func submitAs(t *testing.T, base, user string, s halyard.Submit) *halyard.Outcome {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	res := as(t, user, http.MethodPost, base+halyardui.Prefix+"/submit?caps="+url.QueryEscape(entityCaps), string(b))
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("submit as %s = %d %s, want 200", user, res.StatusCode, body)
	}
	var o halyard.Outcome
	if err := json.Unmarshal(body, &o); err != nil {
		t.Fatal(err)
	}
	return &o
}

// fileTitle is the title in the file of id, to check that a refused write
// left the store alone.
func fileTitle(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "title: "); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// A hidden entity answers exactly as a missing one, on a page and on a
// submit.
func TestACL_HiddenEntityIsUniformNotFound(t *testing.T) {
	dir := t.TempDir()
	base, _ := aclServerIn(t, dir, aclFiles(true))
	if code, raw := pageRaw(t, base, "alice", "/entity/ticket/TKT-001"); code != http.StatusOK || !strings.Contains(raw, `"label":"t"`) {
		t.Fatalf("visible ticket page = %d %s", code, raw)
	}
	hiddenCode, hidden := pageRaw(t, base, "alice", "/entity/document/DOC-001")
	for _, path := range []string{"/entity/document/DOC-404", "/entity/nosuchtype/DOC-001", "/no/such/page"} {
		if code, missing := pageRaw(t, base, "alice", path); hiddenCode != http.StatusNotFound || code != hiddenCode || missing != hidden {
			t.Errorf("hidden = %d %s, %s = %d %s; want the same 404", hiddenCode, hidden, path, code, missing)
		}
	}
	set := func(path string) *halyard.Outcome {
		return submitAs(t, base, "alice", halyard.Submit{Path: path, Action: "set:title", Subject: "entity",
			Field: "title", Values: map[string]any{"value": "x"}})
	}
	h, miss := set("/entity/document/DOC-001"), set("/entity/document/DOC-404")
	if hj, mj := mustJSON(t, h), mustJSON(t, miss); hj != mj || len(h.Refused) == 0 || h.Refused[0].Code != halyard.CodeNotFound {
		t.Errorf("submit on hidden = %s, on missing = %s; want the same not_found", hj, mj)
	}
	if got := fileTitle(t, dir, "entities/documents/DOC-001.md"); got != "d" {
		t.Errorf("DOC-001 title = %q, want it unchanged", got)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A reader without update rights gets no submit actions, and a submit of
// one is refused without a write. An editor gets the field action.
func TestACL_ReadOnlyUserCannotWrite(t *testing.T) {
	dir := t.TempDir()
	base, _ := aclServerIn(t, dir, aclFiles(true))
	p, _ := pageAs(t, base, "alice", "/entity/ticket/TKT-001")
	if slices.ContainsFunc(p.Actions, func(a halyard.Action) bool { return a.Kind == halyard.KindSubmit }) || len(p.Classes) != 0 {
		t.Fatalf("read-only page = %+v, want no submit actions and no classes", p)
	}
	out := submitAs(t, base, "alice", halyard.Submit{Path: "/entity/ticket/TKT-001", Action: "set:title",
		Subject: "entity", Field: "title", Values: map[string]any{"value": "x"}})
	if out.Outcome != halyard.Refused || len(out.Refused) == 0 || out.Refused[0].Code != halyard.CodeUnknownAction {
		t.Fatalf("submit by a reader = %+v, want unknown_action", out)
	}
	if got := fileTitle(t, dir, "entities/tickets/TKT-001.md"); got != "t" {
		t.Fatalf("TKT-001 title = %q, want it unchanged", got)
	}
	if p, _ := pageAs(t, base, "carol", "/entity/ticket/TKT-001"); !slices.ContainsFunc(p.Actions,
		func(a halyard.Action) bool { return a.ID == "set:title" }) {

		t.Errorf("editor page actions = %+v, want set:title", p.Actions)
	}
}

// A browser submit from another origin, or a cookie request without an
// origin, is refused with 403 before the UI runs, and nothing is written.
func TestACL_CrossOriginSubmitIsForbidden(t *testing.T) {
	dir := t.TempDir()
	base, _ := aclServerIn(t, dir, aclFiles(true))
	for name, origin := range map[string]string{"cross-origin": "https://evil.example", "no origin": ""} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+halyardui.Prefix+"/submit", strings.NewReader(
			`{"path":"/entity/ticket/TKT-001","action":"set:title","subject":"entity","field":"title","values":{"value":"x"}}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Test-User", "carol")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", "session=abc")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusForbidden || !strings.Contains(string(body), "origin") {
			t.Errorf("%s submit = %d %s, want 403", name, res.StatusCode, body)
		}
	}
	if got := fileTitle(t, dir, "entities/tickets/TKT-001.md"); got != "t" {
		t.Fatalf("TKT-001 title = %q, want it unchanged", got)
	}
}

// A write through the Halyard UI is audited with the halyard tool, also for
// the API calls the UI makes on the caller's behalf.
func TestACL_AuditToolIsHalyard(t *testing.T) {
	dir := t.TempDir()
	base, _ := aclServerIn(t, dir, aclFiles(true))
	p, _ := pageAs(t, base, "carol", "/entity/ticket/TKT-001")
	var to string
	for _, a := range p.Actions {
		if a.ID == "set:title" {
			to = strings.ReplaceAll(a.To, "{id}", "entity")
		}
	}
	if to == "" {
		t.Fatalf("page has no title field action: %+v", p.Actions)
	}
	out := submitAs(t, base, "carol", halyard.Submit{Path: to, Action: "set:title", Subject: "form",
		Values: map[string]any{"value": "new"}, Preconditions: map[string]string{"title": p.Blocks[0].V["title"]}})
	if out.Outcome != halyard.Stored {
		t.Fatalf("submit = %+v, want stored", out)
	}
	tools := auditTools(t, filepath.Join(dir, ".rela", "audit"), "carol")
	if !slices.Contains(tools, "halyard") || slices.Contains(tools, "data-entry") {
		t.Fatalf("audit tools of carol = %v, want halyard only", tools)
	}
}

// auditTools are the tools of user's records in rela's audit directory.
func auditTools(t *testing.T, dir, user string) []string {
	t.Helper()
	var tools []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(b), "\n") {
			var r struct {
				Principal struct{ User, Tool string } `json:"principal"`
			}
			if json.Unmarshal([]byte(line), &r) == nil && r.Principal.User == user {
				tools = append(tools, r.Principal.Tool)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tools
}

// streamAs opens the Halyard stream of path for user; "" sends no user.
func streamAs(t *testing.T, base, user, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		base+halyardui.Prefix+"/stream?path="+url.QueryEscape(path), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	req.Header.Set("Origin", "http://"+req.URL.Host)
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

// patchTitle writes the title of TKT-001 through rela's API as user.
func patchTitle(t *testing.T, base, user, title string) {
	t.Helper()
	res := as(t, user, http.MethodPatch, base+"/api/v1/tickets/TKT-001", `{"properties":{"title":"`+title+`"}}`)
	if b, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK {
		t.Fatalf("patch = %d %s", res.StatusCode, b)
	}
}

// A write sends a frame on an open stream of the entity's page, and the
// frame carries the new value. A caller without a named user gets a live
// stream too.
func TestACL_StreamFrameAfterWrite(t *testing.T) {
	for name, user := range map[string]string{"named": "carol", "anonymous": ""} {
		t.Run(name, func(t *testing.T) {
			base, _ := aclServer(t, aclFiles(false))
			c := frames(t, streamAs(t, base, user, "/entity/ticket/TKT-001"))
			first := nextFrame(t, c)
			if first.Page == nil || entryTitle(t, first.Page) != "t" {
				t.Fatalf("first frame = %+v, want the page with title t", first)
			}
			patchTitle(t, base, "carol", "two")
			f := nextFrame(t, c)
			page, err := frame.ApplyFrame(first.Page, f)
			if err != nil {
				t.Fatalf("frame %+v does not apply: %v", f, err)
			}
			if entryTitle(t, page) != "two" || f.Position == first.Position {
				t.Fatalf("after the write the page = %+v, want title two at a new position", page)
			}
		})
	}
}

// One principal holds at most eight streams; another principal still gets
// one, and the ninth of the first is a 429 with a problem body.
func TestACL_StreamCapPerPrincipal(t *testing.T) {
	base, _ := aclServer(t, aclFiles(true))
	const path = "/entity/ticket/TKT-001"
	for range 8 {
		if f := nextFrame(t, frames(t, streamAs(t, base, "alice", path))); f.Page == nil {
			t.Fatalf("first frame = %+v, want a page", f)
		}
	}
	res := streamAs(t, base, "alice", path)
	if res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("ninth stream of alice = %d, want 429", res.StatusCode)
	}
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), halyard.CodeUnavailable) {
		t.Fatalf("ninth stream of alice = %d %s, want 429 with a problem", res.StatusCode, body)
	}
	if f := nextFrame(t, frames(t, streamAs(t, base, "carol", path))); f.Page == nil {
		t.Fatalf("carol's first frame = %+v, want a page", f)
	}
}

// A property the reader may not see has no trace on the item page or its
// edit form, though the reader may update the item; a submit of it is
// refused without a write.
func TestACL_HiddenPropertyHasNoInput(t *testing.T) {
	files := aclFiles(false)
	files["schema.yaml"] = strings.Replace(aclSchema, "      title: {type: string, required: true}\n",
		"      title: {type: string, required: true}\n      status: {type: string}\n", 1)
	files["entities/tickets/TKT-001.md"] = "---\nid: TKT-001\ntype: ticket\ntitle: t\nstatus: secret\n---\n"
	files["acl.yaml"] = `roles:
  clerk:
    read: ["*"]
    update: [ticket]
    visible: {ticket: [{field: title}]}
assignments:
  dave: clerk
`
	dir := t.TempDir()
	base, _ := aclServerIn(t, dir, files)
	for _, path := range []string{"/entity/ticket/TKT-001", "/edit/ticket/TKT-001"} {
		if code, raw := pageRaw(t, base, "dave", path); code != http.StatusOK || strings.Contains(raw, "status") ||
			strings.Contains(raw, "secret") {

			t.Errorf("%s as dave = %d %s, want no trace of status", path, code, raw)
		}
	}
	p, _ := pageAs(t, base, "dave", "/edit/ticket/TKT-001")
	out := submitAs(t, base, "dave", halyard.Submit{Path: "/edit/ticket/TKT-001", Action: "save", Subject: "form:save",
		Values: map[string]any{"p:title": "t", "p:status": "x"}, Preconditions: p.Markup[0].V})
	if out.Outcome == halyard.Stored {
		t.Errorf("save of the hidden status = %+v, want refused", out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "entities/tickets/TKT-001.md"))
	if err != nil || !strings.Contains(string(b), "status: secret") {
		t.Errorf("TKT-001 = %s %v, want status unchanged", b, err)
	}
}

func TestACL_ConversionPreview(t *testing.T) {
	files := factsFiles("")
	files["schema.yaml"] += `
conversions:
  promote:
    from: task
    to: project
    relations: {part_of: drop}
    fields:
      status: "{{source.status}}"
`
	files["acl.yaml"] = strings.Replace(factsACL, "update:", "convert: [task], update:", 1)
	base, _ := aclServer(t, files)
	const path = "/entity/task/TSK-1"
	p, before := pageAs(t, base, "alice", path)
	const action = "convert:promote"
	if !slices.ContainsFunc(p.Actions, func(a halyard.Action) bool { return a.ID == action && a.Kind == halyard.KindSubmit }) {
		t.Fatalf("no preview action: %s", before)
	}
	s := halyard.Submit{Path: path, Action: action}
	out := submitAs(t, base, "alice", s)
	if out.Outcome != halyard.Stored || out.To == "" {
		t.Fatalf("preview = %+v", out)
	}
	preview, raw := pageAs(t, base, "alice", out.To)
	if !strings.Contains(raw, "part_of") || !strings.Contains(raw, `"name":"p:title"`) {
		t.Fatalf("missing required input or dropped link: %s", raw)
	}
	if !slices.ContainsFunc(preview.Actions, func(a halyard.Action) bool { return a.ID == "convert" && a.Confirm != "" }) {
		t.Fatal("missing confirmation")
	}
	if status, _ := pageRaw(t, base, "bob", out.To); status != http.StatusNotFound {
		t.Fatalf("foreign preview = %d", status)
	}
	if deny := submitAs(t, base, "bob", s); deny.Outcome != halyard.Refused {
		t.Fatalf("denied conversion = %+v", deny)
	}
	if _, after := pageAs(t, base, "alice", path); before != after {
		t.Error("preview changed the source")
	}
}
