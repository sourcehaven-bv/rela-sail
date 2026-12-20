package main

import (
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/client/tui"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
)

func TestCompactRecords(t *testing.T) {
	b := &halyard.Block{ID: "entity", Label: "Current task"}
	kind := baseline.Field{Field: "_kind", Label: "Kind", Value: "Task"}
	it := tui.Item[vocab.RecordV1]{Block: b, Width: 60, Titled: true, Props: vocab.RecordV1{Fields: []baseline.Field{kind}}}
	if got := sailRecord(it); strings.Contains(got, b.Label) || !strings.Contains(got, "Task") || b.Label != "Current task" {
		t.Fatal(got)
	}
	it.Titled = false
	b.ID, b.Label = "r:owner:1", "Demo User"
	it.Props.Fields = []baseline.Field{{Label: "First", Value: "Demo"}, {Label: "Last", Value: "User"}, kind}
	if got := sailRecord(it); strings.Contains(got, "First") || !strings.Contains(got, b.Label) {
		t.Fatal(got)
	}
	it.Props.Fields = append(it.Props.Fields, baseline.Field{Label: "Role", Value: "Editor"})
	if got := sailRecord(it); !strings.Contains(got, "Editor") {
		t.Fatal(got)
	}
}
