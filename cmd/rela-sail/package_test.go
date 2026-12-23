//go:build sqlite

package main

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"
)

func TestPack(t *testing.T) {
	oldPR, oldSHA := sailversion.PR, sailversion.Commit
	defer func() { sailversion.PR, sailversion.Commit = oldPR, oldSHA }()
	const sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	path := filepath.Join(t.TempDir(), "Demo.rela")
	args := []string{"--preview", "--project", "../../testdata/client", "--output", path, "--sail-pr", "123", "--sail-commit", sha}
	if err := pack(args); err != nil {
		t.Fatal(err)
	}
	if pack(args) == nil {
		t.Fatal("overwrote a document")
	}
	for _, pr := range []string{"", "456", "123"} {
		sailversion.PR = pr
		_, err := sailversion.Inspect(t.Context(), path)
		var mismatch *sailversion.Incompatible
		if !errors.As(err, &mismatch) {
			t.Fatalf("expected a runtime mismatch, got %v", err)
		}
	}
	sailversion.Commit = sha
	if _, err := sailversion.Inspect(t.Context(), path); err != nil {
		t.Fatal(err)
	}
}
