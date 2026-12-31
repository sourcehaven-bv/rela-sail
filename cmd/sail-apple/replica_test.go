//go:build sailapple && sqlite

package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/replica"
)

func openReplica(t *testing.T, path string) documentSession {
	t.Helper()
	p, err := localproject.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return documentSession{path: path, project: p}
}

func TestReplicaRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Tasks.rela")
	if err := createDocument(path, "tasks"); err != nil {
		t.Fatal(err)
	}
	s := openReplica(t, path)
	shape, _, err := graph(s)
	if err != nil {
		t.Fatal(err)
	}
	task := syncChange{address: address{ID: "TAS-ABCD", Type: "task"}, Fields: replica.Fields{"body": `"**Test**"`, "p:title": `"Test"`, "p:status": `"todo"`}}
	project := syncChange{address: address{ID: "PRJ-ABCD", Type: "project"}, Fields: replica.Fields{"body": `""`, "p:title": `"Trip"`}}
	link := syncChange{address: address{ID: project.ID, Type: "contains", To: task.ID}, Fields: replica.Fields{"body": `""`, "p:_order_out": "4"}}
	receive := func(ch syncChange, token string) {
		t.Helper()
		_, e := syncGraph(s, syncRequest{Op: "receive", Shape: shape, Records: []record{{ch.name(), token, ch}}})
		if e != nil {
			t.Fatal(e)
		}
	}
	receive(task, "1")
	receive(project, "1")
	receive(link, "1")
	_, rows, err := graph(s)
	if err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	if rows[link.name()].Fields["p:_order_out"] != "4" {
		t.Fatal(rows)
	}
	local := rows[task.name()]
	edit := local.syncChange
	edit.Fields = replica.Fields{"body": `"Local"`, "p:title": `"Test"`, "p:status": `"todo"`}
	if err = s.writeRow(shape, local, edit); err != nil {
		t.Fatal(err)
	}
	task.Fields["p:status"] = `"done"`
	receive(task, "2")
	status, err := syncGraph(s, syncRequest{Op: "status"})
	if err != nil || len(status.Conflicts) != 0 {
		t.Fatal(status, err)
	}
	_, rows, err = graph(s)
	v := rows[task.name()].Fields
	if err != nil || v["body"] != `"Local"` || v["p:status"] != `"done"` {
		t.Fatal(rows, err)
	}
	task.Fields["body"] = `"Remote"`
	receive(task, "3")
	status, err = syncGraph(s, syncRequest{Op: "status"})
	if err != nil || len(status.Conflicts) != 1 {
		t.Fatal(status, err)
	}
	f := status.Conflicts[0]
	if f.Title != "Test" || f.Labels["p:status"] != "Status" {
		t.Fatalf("missing conflict metadata: %+v", f)
	}
	if _, err = syncGraph(s, syncRequest{Op: "resolve", Shape: shape, Choice: &f, Keys: f.Keys}); err != nil {
		t.Fatal(err)
	}
	link.Fields = nil
	receive(link, "4")
	task.Fields = nil
	receive(task, "5")
	_, rows, err = graph(s)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
}

func TestConflictPresentation(t *testing.T) {
	schema := v1.Schema{Entities: map[string]v1.EntityType{"member": {Primary: "callsign", Properties: map[string]v1.PropertyDef{"callsign": {Label: "Radio name"}}}}}
	local := syncChange{address: address{Type: "member"}, Fields: replica.Fields{"p:callsign": "\"North\""}}
	deleted := syncChange{address: local.address}
	link := local
	link.To = "other"
	items := []conflict{{Local: local}, {Local: deleted, Remote: local}, {Local: link}}
	describeRows(items, schema)
	for _, f := range items[:2] {
		if f.Title != "North" || f.Labels["p:callsign"] != "Radio name" {
			t.Fatal(f)
		}
	}
	if items[2].Title != "" || items[2].Labels != nil {
		t.Fatal("relation borrowed entity metadata")
	}
}
