//go:build sailapple && sqlite

package main

import (
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/replica"
)

func TestLocal(t *testing.T) {
	dir := t.TempDir()
	defer run(command{Op: "close"})
	call := func(c command) []note {
		t.Helper()
		notes, err := run(c)
		if err != nil {
			t.Fatal(err)
		}
		return notes
	}
	call(command{Op: "open", Path: dir})
	const id = "ABCDEF0123456789ABCDEF0123456789"
	f := replica.Fields{"title": "Test", "text": "Hello", "archive": "no"}
	saved := call(command{Op: "save", ID: id, Fields: f})
	if len(saved) != 1 || !saved[0].Pending {
		t.Fatal(saved)
	}
	call(command{Op: "ack", ID: id, Fields: f, Token: "v1"})
	rows := call(command{Op: "open", Path: dir})
	if rows[0].Pending || rows[0].State.Revision != "v1" {
		t.Fatal(rows)
	}
}
