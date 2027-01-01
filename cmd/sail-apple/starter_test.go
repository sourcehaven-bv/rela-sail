//go:build sailapple && sqlite

package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	halyard "github.com/sourcehaven-bv/halyard/go"
)

func TestStarterCatalog(t *testing.T) {
	reply, err := handleDocument(documentCommand{Op: "templates"})
	if err != nil || !bytes.Contains(reply.Data, []byte("Include an example project")) || bytes.Contains(reply.Data, []byte("PRJ-")) {
		t.Fatalf("%s %v", reply.Data, err)
	}
	for _, test := range []struct {
		example, joining bool
		want             int
	}{{false, false, 0}, {true, false, 7}, {true, true, 0}} {
		path := filepath.Join(t.TempDir(), "App.rela")
		_, err = handleDocument(documentCommand{Op: "create", Template: "tasks", Path: path, Example: test.example, Joining: test.joining})
		if err != nil {
			t.Fatal(err)
		}
		s := openReplica(t, path)
		_, rows, err := graph(s)
		if err != nil || len(rows) != test.want {
			t.Fatalf("rows %d want %d: %v", len(rows), test.want, err)
		}
	}
}
func TestStarterAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "App.rela")
	r := seedRow{ID: "CON-ABCD", Type: "contact", Properties: map[string]any{"title": "Casey"}, Dates: map[string]int{"birthday": 1}}
	today := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	if seedDocument(path, "contacts", []seedRow{r, {Type: "missing", ID: "BAD"}}, today) == nil {
		t.Fatal("invalid seed accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("published partial graph")
	}
	if err := seedDocument(path, "contacts", []seedRow{r}, today); err != nil {
		t.Fatal(err)
	}
	if seedDocument(path, "contacts", []seedRow{r}, today) == nil {
		t.Fatal("replaced existing document")
	}
	_, rows, err := graph(openReplica(t, path))
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %d: %v", len(rows), err)
	}
	for _, row := range rows {
		if row.Fields["p:birthday"] != `"2027-01-01"` {
			t.Fatal(row)
		}
	}
}

func TestNotesLists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Notes.rela")
	rows := []seedRow{
		{ID: "NOT-AAAA", Type: "note", Properties: map[string]any{"title": "Ordinary"}},
		{ID: "NOT-BBBB", Type: "note", Properties: map[string]any{"title": "Important", "pinned": true, "archived": false}},
		{ID: "NOT-CCCC", Type: "note", Properties: map[string]any{"title": "Old", "pinned": true, "archived": true}},
	}
	if err := seedDocument(path, "notes", rows, time.Now()); err != nil {
		t.Fatal(err)
	}
	s := openReplica(t, path)
	for list, want := range map[string][]string{"notes": {"Important", "Ordinary"}, "pinned": {"Important"}, "archive": {"Old"}} {
		w := httptest.NewRecorder()
		s.project.ServeHTTP(w, httptest.NewRequest("GET", "/api/halyard/page?path=/s/main/list/"+list, nil))
		var page halyard.Page
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatalf("%s: %d %s", list, w.Code, w.Body)
		}
		var got []string
		for _, b := range page.Blocks {
			if b.Label == "Ordinary" || b.Label == "Important" || b.Label == "Old" {
				got = append(got, b.Label)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s got %v, want %v", list, got, want)
		}
	}
}
