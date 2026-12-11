package pages

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// faceRequired is rela's answer to a write on a bare id of an entity with
// more than one face.
func faceRequired(url.Values, map[string]any) (any, error) {
	return nil, &source.APIError{Status: http.StatusUnprocessableEntity, Code: "face_required", Title: "Address one face"}
}

// twoFaceFake is the entity fake for TKT-1 with a draft and a published
// face: the bare address reads the draft, and every write on the bare
// address is face_required.
func twoFaceFake() *entityFakeAPI {
	f := newFakeAPI()
	e := testEntity()
	e.Self = "/api/v1/tickets/TKT-1@draft"
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) { return testView(e), nil }
	f.handlers["GET /api/v1/tickets/TKT-1"] = func(url.Values, map[string]any) (any, error) { return e, nil }
	f.handlers["GET /api/v1/tickets/TKT-1/_presence"] = faceRequired
	f.handlers["GET /api/v1/tickets/TKT-1@draft/_presence"] = func(url.Values, map[string]any) (any, error) {
		return v1.PresenceResponse{Viewers: []v1.PresenceViewer{{User: "ann", Tool: "web"}}}, nil
	}
	for _, m := range []string{"PATCH", "DELETE"} {
		f.handlers[m+" /api/v1/tickets/TKT-1"] = faceRequired
		f.handlers[m+" /api/v1/tickets/TKT-1@draft"] = func(url.Values, map[string]any) (any, error) { return nil, nil }
	}
	return f
}

// TestEntityPage_TwoFacesWrite pins that the entity page's writes name the
// face it shows: an edit, a delete (and its undo page), a configured action
// and the presence read, which resolves as a write does.
func TestEntityPage_TwoFacesWrite(t *testing.T) {
	f := twoFaceFake()
	f.handlers["POST /api/v1/_action/triage"] = func(_ url.Values, body map[string]any) (any, error) {
		if body["entity_id"] != "TKT-1@draft" {
			return faceRequired(nil, nil)
		}
		return actionResponse{}, nil
	}
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	if f.last("GET", "/api/v1/tickets/TKT-1@draft/_presence") == nil {
		t.Error("presence did not read the draft")
	}
	out := submit(t, ctx, b, halyard.Submit{Action: "body", Subject: bodyBlock,
		Values: map[string]any{"content": "new"}, Preconditions: map[string]string{"content": "vc"}})
	if out.Outcome != halyard.Stored || f.last("PATCH", "/api/v1/tickets/TKT-1@draft") == nil {
		t.Errorf("edit = %+v", out)
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: "act:triage"}); out.Outcome != halyard.Stored {
		t.Errorf("configured action = %+v", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "delete", Subject: entityBlock})
	if out.Outcome != halyard.Stored || out.To != "/deleted/ticket/TKT-1@draft" {
		t.Errorf("delete = %+v", out)
	}
}

// TestForm_EditTwoFaces pins that the edit form of a bare address saves to
// the face it read.
func TestForm_EditTwoFaces(t *testing.T) {
	f := twoFaceFake()
	f.handlers["GET /api/v1/tickets/TKT-1@draft/relations"] = func(url.Values, map[string]any) (any, error) {
		return map[string][]relTarget{}, nil
	}
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := formBuild(t, f, testConfig(), ctx, "/edit/ticket/TKT-1")
	out := submit(t, ctx, b, halyard.Submit{Action: "save", Subject: formID("save"),
		Values: map[string]any{"p:title": "Uno", "p:status": "open"}})
	if out.Outcome != halyard.Stored || f.last("PATCH", "/api/v1/tickets/TKT-1@draft") == nil {
		t.Errorf("edit form save = %+v", out)
	}
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); c != nil && !strings.HasPrefix(c.path, "/api/v1/tickets/TKT-1@") {
		t.Errorf("edit form wrote the bare address: %s", c.path)
	}
}
