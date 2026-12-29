//go:build sailapple && sqlite

package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesign(t *testing.T) {
	dir := t.TempDir()
	// Simulate a sandboxed app with an inaccessible inherited temporary root.
	t.Setenv("TMPDIR", filepath.Join(dir, "unavailable"))
	path := filepath.Join(dir, "Books.rela")
	run := func(src, dst string, changes ...change) string {
		body, _ := json.Marshal(changes)
		r, err := handleDocument(documentCommand{Op: "design", TemporaryDirectory: dir, Path: src, Destination: dst, Body: body})
		if err != nil {
			t.Fatal(err)
		}
		return string(r.Data)
	}
	run("", path, change{Kind: "addEntity", Entity: "book", Label: "Book"}, change{Kind: "addField", Entity: "book", Field: "published", Label: "Published", Type: "date"})
	out := filepath.Join(dir, "Library.rela")
	run(path, out, change{Kind: "addEntity", Entity: "author", Label: "Author"}, change{Kind: "addField", Entity: "book", Field: "status", Label: "Status", Type: "enum", Options: "new,read"}, change{Kind: "removeField", Entity: "book", Field: "published"})
	if strings.Contains(run(out, ""), "published") || !strings.Contains(run(path, ""), "published") {
		t.Fatal("incorrect snapshot")
	}
	run(out, "", change{Kind: "removeEntity", Entity: "author"})
	for _, x := range []change{{Kind: "removeField", Entity: "book", Field: "title"}, {Kind: "addField", Entity: "book", Field: "status", Type: "enum", Label: "Status", Options: "new,new"}} {
		body, _ := json.Marshal([]change{x})
		if _, err := handleDocument(documentCommand{Op: "design", TemporaryDirectory: dir, Path: path, Body: body}); err == nil {
			t.Fatal("accepted invalid change")
		}
	}
}

func TestDesignStarters(t *testing.T) {
	for key, entity := range map[string]string{"tasks": "task", "notes": "note", "recipes": "recipe", "contacts": "contact", "inventory": "item"} {
		t.Run(key, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "Original.rela")
			if err := createDocument(path, key); err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal([]change{{Kind: "addField", Entity: entity, Field: "reviewed", Label: "Reviewed", Type: "date"}})
			if _, err := handleDocument(documentCommand{Op: "design", Path: path, Body: body}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDesignRejectReferencedField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Tasks.rela")
	if err := createDocument(path, "tasks"); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal([]change{{Kind: "removeField", Entity: "task", Field: "deadline"}})
	if _, err := handleDocument(documentCommand{Op: "design", Path: path, Body: body}); err == nil {
		t.Fatal("calendar still refers to task.deadline")
	}
}

func TestDesignRelations(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Tasks.rela")
	if err := createDocument(path, "tasks"); err != nil {
		t.Fatal(err)
	}
	run := func(src, dst string, changes ...change) (string, error) {
		body, _ := json.Marshal(changes)
		reply, err := handleDocument(documentCommand{Op: "design", Path: src, Destination: dst, Body: body})
		return string(reply.Data), err
	}
	link := func(key, target string) change {
		return change{Kind: "addRelation", Entity: "task", Label: "Depends on", Relation: &relationChange{Key: key, Target: target, Inverse: "Needed by", Many: true}}
	}
	out := filepath.Join(dir, "Linked.rela")
	if _, err := run(path, out, link("depends_on", "task")); err != nil {
		t.Fatal(err)
	}
	for _, x := range []change{link("depends_on", "project"), link("contains", "task"), link("part_of", "task"), link("bad key", "task"), link("missing", "unknown"), {Kind: "removeEntity", Entity: "project"}} {
		if _, err := run(out, "", x); err == nil {
			t.Errorf("accepted invalid change %+v", x)
		}
	}
	data, err := run(out, "")
	if err != nil || !strings.Contains(data, "Needed by") || !strings.Contains(data, "Depends on") {
		t.Fatalf("missing relationship %s: %v", data, err)
	}
	if original, err := run(path, ""); err != nil || strings.Contains(original, "depends_on") {
		t.Fatal("original changed", err)
	}
}
