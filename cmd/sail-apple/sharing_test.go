//go:build sailapple && sqlite

package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/replica"
)

func TestSharedDocuments(t *testing.T) {
	run := func(c documentCommand) documentReply {
		t.Helper()
		reply, err := handleDocument(c)
		if err != nil {
			t.Fatalf("%s: %v", c.Op, err)
		}
		return reply
	}
	deny := func(c documentCommand) {
		t.Helper()
		if _, err := handleDocument(c); err == nil {
			t.Fatalf("allowed %s", c.Op)
		}
	}
	source := filepath.Join(t.TempDir(), "Owner.rela")
	if err := createDocument(source, "tasks"); err != nil {
		t.Fatal(err)
	}
	run(documentCommand{Op: "open", Session: "owner", Path: source})
	defer run(documentCommand{Op: "close", Session: "owner"})
	def := run(documentCommand{Op: "definition", Session: "owner"}).Data
	path := filepath.Join(t.TempDir(), "Participant.rela")
	run(documentCommand{Op: "install-shared", Path: path, Body: def})
	deny(documentCommand{Op: "open", Path: path, Session: "invalid", Grant: "owner"})
	for _, grant := range []localbackend.SharedOpener{localbackend.SharedViewer, localbackend.SharedEditor} {
		t.Run(string(grant), func(t *testing.T) {
			run(documentCommand{Op: "open", Path: path, Session: "guest", Grant: grant})
			defer run(documentCommand{Op: "close", Session: "guest"})
			deny(documentCommand{Op: "open", Path: path, Session: "escalate"})
			deny(documentCommand{Op: "definition", Session: "guest"})
			s := documents.open["guest"]
			shape, _, err := graph(s)
			if err != nil {
				t.Fatal(err)
			}
			task := syncChange{address: address{ID: "TAS-ABCD", Type: "task"}, Fields: replica.Fields{"body": `""`, "p:title": `"Plan the route"`, "p:status": `"todo"`}}
			project := syncChange{address: address{ID: "PRJ-ABCD", Type: "project"}, Fields: replica.Fields{"body": `""`, "p:title": `"Trip"`}}
			edge := syncChange{address: address{ID: project.ID, Type: "contains", To: task.ID}, Fields: replica.Fields{"body": `""`, "p:_order_out": "1"}}
			req := syncRequest{Op: "receive", Shape: shape}
			for _, ch := range []syncChange{task, project, edge} {
				req.Records = append(req.Records, record{ch.name(), "1", ch})
			}
			data, _ := json.Marshal(req)
			run(documentCommand{Op: "sync", Session: "guest", Body: data})
			state, err := syncGraph(s, syncRequest{Op: "status"})
			if err != nil || len(state.Pending) != 0 {
				t.Fatal(state, err)
			}
			rec := httptest.NewRecorder()
			s.project.ServeHTTP(rec, httptest.NewRequest("GET", "https://localhost/api/halyard/page?path=/s/main/list/tasks", nil))
			body := rec.Body.String()
			if rec.Code != 200 || !strings.Contains(body, "Plan the route") {
				t.Fatalf("%d: %.700s", rec.Code, body)
			}
			for _, id := range []string{"new", "delete", "row:check"} {
				if strings.Contains(body, `"id":"`+id+`"`) != (grant == localbackend.SharedEditor) {
					t.Errorf("%s unexpected %s affordance", grant, id)
				}
			}
			if !strings.Contains(body, `"id":"filter"`) {
				t.Error("missing filter")
			}
			run(documentCommand{Op: "open", Session: "other", Path: path, Grant: grant})
			run(documentCommand{Op: "invalidate-share", Path: path})
			for _, key := range []string{"guest", "other"} {
				deny(documentCommand{Op: "sync", Session: key, Body: data})
			}
			run(documentCommand{Op: "definition", Session: "owner"})
		})
	}
}
