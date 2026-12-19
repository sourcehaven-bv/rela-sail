//go:build sqlite

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"
	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
)

func pack(args []string) error {
	var meta relaapp.Preview
	f := flag.NewFlagSet("rela-sail package", flag.ContinueOnError)
	src := f.String("project", ".", "folder with schema.yaml and app.yaml")
	data := f.String("data", "", "synthetic fixture folder (default empty)")
	output := f.String("output", "", "new .rela file")
	preview := f.Bool("preview", false, "package a disposable preview")
	f.StringVar(&meta.Repository, "repo", "", "source repository")
	f.IntVar(&meta.PR, "pr", 0, "application pull request")
	f.StringVar(&meta.Commit, "commit", "", "application commit")
	f.IntVar(&meta.RuntimePR, "sail-pr", 0, "require a Sail PR build")
	f.StringVar(&meta.RuntimeCommit, "sail-commit", "", "pin the Sail PR head commit")
	f.StringVar(&meta.Instructions, "instructions", "", "testing instructions")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || !*preview || !strings.EqualFold(filepath.Ext(*output), ".rela") {
		return errors.New("usage: rela-sail package --preview --project DIR [--data FIXTURES] --output NAME.rela")
	}
	sha := regexp.MustCompile("^[0-9a-f]{40}$")
	if meta.PR < 0 || meta.RuntimePR < 0 || meta.Commit != "" && !sha.MatchString(meta.Commit) || meta.RuntimeCommit != "" && (meta.RuntimePR == 0 || !sha.MatchString(meta.RuntimeCommit)) {
		return errors.New("expected positive PR numbers and full lowercase commit hashes")
	}
	ctx := context.Background()
	if err := localbackend.NewPreview(ctx, *src, *data, *output, meta); err != nil {
		return err
	}
	if err := verify(ctx, *output); err != nil {
		_ = os.Remove(*output)
		return err
	}
	return nil
}

// Open a disposable copy when this packager satisfies the app's runtime
// requirements. A newer runtime can also be requested for a paired PR.
func verify(ctx context.Context, path string) error {
	p, err := localproject.OpenPreview(ctx, path)
	var mismatch *sailversion.Incompatible
	if errors.As(err, &mismatch) {
		fmt.Println("Packaged", path, mismatch.Error())
		return nil
	}
	if err != nil {
		return err
	}
	if err = p.Close(); err != nil {
		return err
	}
	fmt.Println("Verified preview", path)
	return nil
}
