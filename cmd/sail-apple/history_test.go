//go:build sailapple && sqlite

package main

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"testing"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/replica"
)

const historyID = "ABCDEF0123456789ABCDEF0123456789"

func historyWorkspace(t *testing.T) (func(command) note, func() note) {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() { _, _ = run(command{Op: "close"}) })
	call := func(c command) note {
		t.Helper()
		rows, err := run(c)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 && c.Op == "open" {
			return note{}
		}
		if len(rows) != 1 {
			t.Fatal("unexpected row count", len(rows))
		}
		return rows[0]
	}
	reopen := func() note { return call(command{Op: "open", Path: dir}) }
	reopen()
	return call, reopen
}

func storedCheckpoint(t *testing.T) checkpoint {
	t.Helper()
	var row v1.Entity
	if err := request(project, "GET", "/"+historyID, nil, &row); err != nil {
		t.Fatal(err)
	}
	var cp checkpoint
	if err := json.Unmarshal([]byte(row.Properties["checkpoint"].(string)), &cp); err != nil {
		t.Fatal(err)
	}
	if cp.Anchor == "" || cp.Legacy != nil {
		t.Fatal("missing anchor or redundant snapshot", cp)
	}
	return cp
}

func TestTaggedBase(t *testing.T) {
	call, reopen := historyWorkspace(t)
	ctx := context.Background()
	f := replica.Fields{"title": "Marina", "text": "old", "archive": "no"}
	call(command{Op: "receive", ID: historyID, Fields: f, Token: "1"})
	if len(storedCheckpoint(t).Delta) != 0 {
		t.Fatal("clean note has delta")
	}
	edited := maps.Clone(f)
	edited["text"] = "sent"
	call(command{Op: "save", ID: historyID, Expected: f, Fields: edited})
	if err := project.History().TagCurrent(ctx, historyID, syncTag, f); err == nil {
		t.Fatal("tagged a stale revision")
	}
	n := reopen()
	if !n.Pending || !maps.Equal(n.State.Base, f) {
		t.Fatal(n)
	}
	latest := maps.Clone(edited)
	latest["text"] = "newer"
	call(command{Op: "save", ID: historyID, Expected: edited, Fields: latest})
	call(command{Op: "ack", ID: historyID, Previous: "1", Fields: edited, Token: "2"})
	n = reopen()
	if !n.Pending || !maps.Equal(n.State.Base, edited) || !maps.Equal(storedCheckpoint(t).Delta, replica.Fields{"text": "sent"}) {
		t.Fatal(n)
	}
	remote := maps.Clone(edited)
	remote["title"] = "Harbor"
	call(command{Op: "receive", ID: historyID, Fields: remote, Token: "3"})
	n = reopen()
	if !n.Pending || n.Fields["title"] != "Harbor" || n.Fields["text"] != "newer" || !maps.Equal(n.State.Base, remote) {
		t.Fatal(n)
	}
	call(command{Op: "ack", ID: historyID, Previous: "3", Fields: n.Fields, Token: "4"})
	n = reopen()
	props, err := project.History().VersionByTag(ctx, historyID, syncTag)
	if err != nil || !maps.Equal(fieldsOf(props), n.Fields) || n.Pending || len(storedCheckpoint(t).Delta) != 0 {
		t.Fatal(n, err)
	}
}

func TestLegacyCheckpointMigration(t *testing.T) {
	for _, mode := range []string{"clean", "dirty", "conflict"} {
		t.Run(mode, func(t *testing.T) {
			call, reopen := historyWorkspace(t)
			local := replica.Fields{"title": "Marina", "text": "11:30", "archive": "no"}
			old := replica.State{Base: maps.Clone(local), Revision: "cloud"}
			if mode != "clean" {
				old.Base["text"] = "10:00"
			}
			if mode == "conflict" {
				old.Conflicts = []string{"text"}
			}
			raw, _ := json.Marshal(old)
			props := maps.Clone(local)
			props["checkpoint"] = string(raw)
			if err := request(project, "POST", "", map[string]any{"id": historyID, "properties": props}, nil); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				n := reopen()
				if !maps.Equal(n.Fields, local) || !maps.Equal(n.State.Base, old.Base) || n.State.Revision != "cloud" || !slices.Equal(n.State.Conflicts, old.Conflicts) || n.Pending != (mode == "dirty") {
					t.Fatal(n)
				}
				storedCheckpoint(t)
			}
			if mode == "conflict" {
				call(command{Op: "resolve", ID: historyID, Token: "cloud", Remote: []string{"text"}})
				n := reopen()
				if n.Pending || n.Fields["text"] != "10:00" || len(n.State.Conflicts) != 0 || len(storedCheckpoint(t).Delta) != 0 {
					t.Fatal(n)
				}
			}
		})
	}
}

func TestInterruptedTagMove(t *testing.T) {
	call, reopen := historyWorkspace(t)
	f := replica.Fields{"title": "Marina", "text": "old", "archive": "no"}
	call(command{Op: "receive", ID: historyID, Fields: f, Token: "1"})
	updated := maps.Clone(f)
	updated["text"] = "new"
	if err := apply(project, command{Op: "receive", ID: historyID, Fields: updated, Token: "2"}); err != nil {
		t.Fatal(err)
	}
	// Stop before run's follow-up read pins the new base.
	n := reopen()
	if n.Pending || !maps.Equal(n.State.Base, updated) {
		t.Fatal(n)
	}
	call(command{Op: "save", ID: historyID, Expected: updated, Fields: f})
	if err := project.History().TagCurrent(context.Background(), historyID, syncTag, f); err != nil {
		t.Fatal(err)
	}
	if _, err := read(project, historyID); err == nil {
		t.Fatal("accepted a moved tag over a dirty row")
	}
}
