package pages

import (
	"context"
	"net/http"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// draftRow is ticketRow of an entity with a draft and a published face,
// read as its draft: rela names the face in the row's self link.
func draftRow(id, status string, flag bool) v1.Entity {
	e := ticketRow(id, status, flag)
	e.Self = "/api/v1/tickets/" + id + "@draft"
	return e
}

// bareRefused answers face_required to every write path in paths, as rela
// does for a bare id of a faced type.
func bareRefused(paths ...string) map[string]*source.APIError {
	out := map[string]*source.APIError{}
	for _, p := range paths {
		out[p] = &source.APIError{Status: http.StatusUnprocessableEntity, Code: "face_required", Title: "Address one face"}
	}
	return out
}

// TestList_TwoFacesWrite pins that a list's row writes name the face the
// row shows: a toggle, a delete and its undo, a configured action, an
// assign, and the bulk delete and run.
func TestList_TwoFacesWrite(t *testing.T) {
	rest := "/api/v1/tickets?field_verdicts=flag&list_id=t&per_page=2&sort=title"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		rest: v1.ListResponse{Data: []v1.Entity{draftRow("T-1", "open", true), draftRow("T-2", "doing", false)}},
	}, fail: bareRefused("PATCH /api/v1/tickets/T-1", "DELETE /api/v1/tickets/T-1", "DELETE /api/v1/tickets/T-2")}
	b := build(t, api, listCfg(), "/list/t")
	out := submitOn(t, b, halyard.Submit{Action: "set:flag", Subject: "T-1", Field: "flag",
		Values: map[string]any{"value": false}, Preconditions: map[string]string{"flag": "v-T-1"}})
	if out.Outcome != halyard.Stored || api.writes[len(api.writes)-1].path != "/api/v1/tickets/T-1@draft" {
		t.Errorf("toggle = %+v %+v", out, api.writes)
	}
	out = submitOn(t, b, halyard.Submit{Action: "delete", Subject: "T-2"})
	if out.Outcome != halyard.Stored || !strings.Contains(out.To, "deleted=T-2%40draft") {
		t.Errorf("delete = %+v", out)
	}
	out = submitOn(t, b, halyard.Submit{Action: "run:close", Subject: "T-1"})
	if last := api.writes[len(api.writes)-1]; out.Outcome != halyard.Stored || !strings.Contains(last.body, `"entity_id":"T-1@draft"`) {
		t.Errorf("run = %+v %+v", out, last)
	}
	out = submitOn(t, b, halyard.Submit{Action: "delete", Subjects: []string{"T-1", "T-2"}})
	if n := len(api.writes); out.Outcome != halyard.Stored || out.Warnings != nil ||
		api.writes[n-2].path != "/api/v1/tickets/T-1@draft" || api.writes[n-1].path != "/api/v1/tickets/T-2@draft" {

		t.Errorf("bulk delete = %+v %+v", out, api.writes)
	}
	ls := listSubmitOf(t, api, listCfg(), "/list/t")
	if _, err := ls.assign(context.Background(), []string{"T-1"}, "T-1"); err != nil {
		t.Fatal(err)
	}
	if last := api.writes[len(api.writes)-1]; last.path != "/api/v1/_assign" || !strings.Contains(last.body, `"entities":["T-1@draft"]`) {
		t.Errorf("assign = %+v", last)
	}
}

// TestKanban_TwoFacesMove pins that a card move names the face the card
// shows, on a status board and on a columns_from board.
func TestKanban_TwoFacesMove(t *testing.T) {
	ctx := context.Background()
	row := draftRow("T-1", "open", false)
	api := &fakeAPI{schema: navSchema(), fail: bareRefused("PATCH /api/v1/tickets/T-1")}
	bs := &boardSubmit{api: api, b: &boardDef{listDef: listDef{plural: "tickets"}, col: "status"},
		rows: map[string]*rowEntity{"T-1": &row}, lanes: map[string][2]string{"lane:done": {"done", ""}}}
	out, err := bs.move(ctx, &halyard.Submit{Subject: "T-1", Target: "lane:done", Preconditions: map[string]string{"status": "s-T-1"}})
	if err != nil || out.Outcome != halyard.Stored || api.writes[0].path != "/api/v1/tickets/T-1@draft" {
		t.Errorf("status move = %+v %v %+v", out, err, api.writes)
	}
	bs.b.col, bs.b.rel, bs.b.target = "", "in_sprint", "sprint"
	bs.lanes["lane:S1"] = [2]string{"S1", ""}
	out, err = bs.move(ctx, &halyard.Submit{Subject: "T-1", Target: "lane:S1"})
	if err != nil || out.Outcome != halyard.Stored || api.writes[1].path != "/api/v1/tickets/T-1@draft" {
		t.Errorf("relation move = %+v %v %+v", out, err, api.writes)
	}
}
