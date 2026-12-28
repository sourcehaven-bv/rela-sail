//go:build sailapple && sqlite

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDocumentWindows(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Tasks.rela")
	if err := createDocument(path, "tasks"); err != nil {
		t.Fatal(err)
	}
	run := func(c documentCommand, wantError bool) {
		t.Helper()
		if _, err := handleDocument(c); (err != nil) != wantError {
			t.Fatalf("%s %q: error = %v, wantError = %t", c.Op, c.Route, err, wantError)
		}
	}
	for _, id := range []string{"a", "b"} {
		run(documentCommand{Op: "open", Session: id, Path: path}, false)
		defer run(documentCommand{Op: "close", Session: id}, false)
	}
	for _, route := range []string{"/", "/api/halyard/%2e%2e/private", "https://example.org/api/halyard/shell"} {
		run(documentCommand{Op: "start", Session: "a", Request: "r", Method: "GET", Route: route}, true)
	}
	copyCmd := documentCommand{Op: "copy", Path: path, Destination: filepath.Join(dir, "Copy.rela")}
	run(documentCommand{Op: "close", Session: "a"}, false)
	run(copyCmd, true)
	run(documentCommand{Op: "start", Session: "b", Request: "r", Method: "GET", Route: "/api/halyard/shell"}, false)
	run(documentCommand{Op: "cancel", Session: "a", Request: "r"}, false)
	if documents.requests["r"] == nil {
		t.Fatal("wrong session canceled a request")
	}
	run(documentCommand{Op: "close", Session: "b"}, false)
	if documents.requests["r"] != nil {
		t.Fatal("request leaked after close")
	}
	run(copyCmd, false)
	run(copyCmd, true)
	if err := os.WriteFile(path+"-wal", []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	copyCmd.Destination += ".new"
	run(copyCmd, true)
}

func TestStarterDocuments(t *testing.T) {
	for _, key := range []string{"tasks", "recipes", "contacts", "inventory", "notes"} {
		t.Run(key, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "App.rela")
			if err := createDocument(path, key); err != nil {
				t.Fatal(err)
			}
			if _, err := handleDocument(documentCommand{Op: "open", Session: key, Path: path}); err != nil {
				t.Fatal(err)
			}
			if _, err := handleDocument(documentCommand{Op: "close", Session: key}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
