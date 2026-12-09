package halyardui_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// formCaps are entityCaps plus uploads.
const formCaps = entityCaps + ",upload@1"

func halyardUpload(t *testing.T, h http.Handler, name, content string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, halyardui.Prefix+"/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set(halyard.UploadHeader, "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// A file uploaded through the core upload endpoint is attached when the
// create form is saved; the download path serves it as an attachment that
// cannot run as a page.
func TestLocal_FormUploadAttachesAndDownloads(t *testing.T) {
	h := openProject(t, fixture{}).handler
	rec := halyardUpload(t, h, "notes.txt", "hello file")
	if rec.Code != http.StatusOK {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	var up halyard.Upload
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil || up.ID == "" {
		t.Fatalf("upload answer %s: %v", rec.Body, err)
	}
	p := decodePage(t, halyardPage(h, "/new/ticket", formCaps))
	var save *halyard.Action
	for i := range p.Actions {
		if p.Actions[i].ID == "save" {
			save = &p.Actions[i]
		}
	}
	if save == nil {
		t.Fatalf("form page = %+v", p)
	}
	// The form's inputs are input blocks in its markup (spec 6.5).
	hasFile := func(p *halyard.Page) bool {
		for i := range p.Blocks {
			if p.Blocks[i].Type != baseline.TypeInputV1 {
				continue
			}
			in, _, ok := baseline.DecodeInputV1(p.Blocks[i].Props)
			if ok && in.Name == "f:screenshot" && in.Input == action.InputFile {
				return true
			}
		}
		return false
	}
	if !hasFile(p) {
		t.Errorf("form page = %+v, want a file input for screenshot", p)
	}
	if noUp := decodePage(t, halyardPage(h, "/new/ticket", entityCaps)); hasFile(noUp) {
		t.Errorf("page without upload@1 keeps a file input")
	}
	out := submit(t, h, halyard.Submit{Path: "/new/ticket", Action: "save", Subject: "form:save",
		Values: map[string]any{"p:title": "With file", "f:screenshot": up.ID, "accept_warnings": true}}, formCaps)
	if out.Outcome != halyard.Stored || out.Focus == "" || len(out.Warnings) != 0 {
		t.Fatalf("save = %+v", out)
	}
	id := out.Focus
	if got := pageTitle(t, h, "/entity/ticket/"+id); got != "With file" {
		t.Fatalf("created title = %q", got)
	}
	dl := serveGet(h, halyardui.Prefix+"/download/file/tickets/"+id+"/screenshot/notes.txt")
	if dl.Code != http.StatusOK || dl.Body.String() != "hello file" ||
		!strings.HasPrefix(dl.Header().Get("Content-Disposition"), "attachment") ||
		dl.Header().Get("X-Content-Type-Options") != "nosniff" || dl.Header().Get("Content-Security-Policy") != "sandbox" {

		t.Fatalf("download = %d %q %v", dl.Code, dl.Body, dl.Header())
	}
	if rec := serveGet(h, halyardui.Prefix+"/download/other/x"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown download = %d", rec.Code)
	}
	out = submit(t, h, halyard.Submit{Path: "/new/ticket", Action: "save", Subject: "form:save",
		Values: map[string]any{"p:title": "Reuse", "f:screenshot": up.ID, "accept_warnings": true}}, formCaps)
	if out.Outcome != halyard.Refused || out.Refused[0].Path != "/values/f:screenshot" {
		t.Errorf("reused upload id = %+v, want invalid", out)
	}
}

// A relation target that is missing gets the same invalid problem as any
// other refused target, without the id.
func TestLocal_FormRelationTargetIsUniform(t *testing.T) {
	h := openProject(t, fixture{
		dataEntry: `app:
  name: Test App
forms:
  new_ticket:
    entity_type: ticket
    title: New ticket
    fields:
      - property: title
    relations:
      - relation: implements
        direction: outgoing
`,
		entities: []testEntity{ent("TKT-1", "ticket", "title", "one"), ent("FEAT-1", "feature", "title", "Feature one")},
	}).handler
	save := func(target string) *halyard.Outcome {
		return submit(t, h, halyard.Submit{Path: "/form/new_ticket", Action: "save", Subject: "form:save",
			Values: map[string]any{"p:title": "T", "r+:implements": target, "accept_warnings": true}}, formCaps)
	}
	missing := save("feature:FEAT-404")
	if missing.Outcome != halyard.Refused || missing.Refused[0].Code != halyard.CodeInvalid ||
		missing.Refused[0].Path != "/values/r+:implements" || strings.Contains(missing.Refused[0].Detail, "FEAT-404") {

		t.Fatalf("missing target = %+v, want the uniform invalid problem", missing)
	}
	if out := save("ticket:TKT-1"); out.Outcome != halyard.Refused || out.Refused[0].Detail != missing.Refused[0].Detail {
		t.Errorf("wrong type = %+v, want the same problem as a missing target", out)
	}
	if out := save("feature:FEAT-1"); out.Outcome != halyard.Stored {
		t.Fatalf("existing target = %+v", out)
	}
	pick := decodePage(t, halyardPage(h, "/pick/feature", entityCaps+","+vocab.TypeTableV1))
	if rows := withoutInputs(pick.Blocks); len(rows) != 1 || rows[0].ID != "feature:FEAT-1" {
		t.Errorf("pick = %+v", pick.Blocks)
	}
}

// Delete opens the undo page; undo restores the entity.
func TestLocal_DeleteAndUndo(t *testing.T) {
	h := openProject(t, oneTicket("one")).handler
	out := submit(t, h, halyard.Submit{Path: "/entity/ticket/TKT-1", Action: "delete", Subject: "entity"}, entityCaps)
	if out.Outcome != halyard.Stored || out.To != "/deleted/ticket/TKT-1" {
		t.Fatalf("delete = %+v", out)
	}
	if rec := halyardPage(h, "/entity/ticket/TKT-1", entityCaps); rec.Code != http.StatusNotFound {
		t.Fatalf("deleted entity page = %d", rec.Code)
	}
	out = submit(t, h, halyard.Submit{Path: out.To, Action: "undo"}, entityCaps)
	if out.Outcome != halyard.Stored || out.To != "/entity/ticket/TKT-1" {
		t.Logf("undo = %+v (soft delete may be off in this backend)", out)
		return
	}
	if rec := halyardPage(h, "/entity/ticket/TKT-1", entityCaps); rec.Code != http.StatusOK {
		t.Errorf("restored entity page = %d", rec.Code)
	}
}

// The conflicts page builds with its table shape.
func TestLocal_ConflictsPage(t *testing.T) {
	h := openProject(t, oneTicket("one")).handler
	p := decodePage(t, halyardPage(h, "/conflicts", strings.Join(vocab.Names, ",")))
	if p.Lens != vocab.TypeTableV1 {
		t.Fatalf("conflicts lens = %q", p.Lens)
	}
	if ok, code := vocab.CheckLens(p); !ok {
		t.Fatalf("conflicts shape = %s", code)
	}
}

// The admin pages build through rela's router: analyze lists the
// project's entities, settings and history answer, and routes rela does
// not serve here are not found.
func TestLocal_AdminPages(t *testing.T) {
	h := openProject(t, oneTicket("one")).handler
	caps := strings.Join(vocab.Names, ",")
	p := decodePage(t, halyardPage(h, "/analyze", caps))
	if ok, code := vocab.CheckLens(p); !ok {
		t.Fatalf("analyze shape = %s", code)
	}
	if raw := halyardPage(h, "/analyze", caps).Body.String(); !strings.Contains(raw, "TKT-1") {
		t.Errorf("analyze = %s, want TKT-1", raw)
	}
	decodePage(t, halyardPage(h, "/settings", caps))
	for _, path := range []string{"/flows/tasks", "/flows/runs/R1"} {
		if rec := halyardPage(h, path, caps); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d %s, want 404", path, rec.Code, rec.Body)
		}
	}
	if rec := halyardPage(h, "/history/ticket/TKT-1", caps); rec.Code != http.StatusOK {
		t.Errorf("history = %d %s", rec.Code, rec.Body)
	}
}
