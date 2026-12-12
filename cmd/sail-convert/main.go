// Command sail-convert gives an existing rela project a first `queries:`
// and `ui.sail:`, made from its lists, boards and entity pages (see
// package sailconvert). It renames data-entry.yaml to app.yaml first when
// the project still has the old name.
//
//	sail-convert [-write] <project dir>
//
// Without -write it prints the converted file. It prints what it left out
// to stderr either way.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/Sourcehaven-BV/rela-sail/internal/sailconvert"
)

func main() {
	write := flag.Bool("write", false, "rename data-entry.yaml and write app.yaml in place")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: sail-convert [-write] <project dir>")
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *write); err != nil {
		fmt.Fprintln(os.Stderr, "sail-convert:", err)
		os.Exit(1)
	}
}

func run(dir string, write bool) error {
	path := filepath.Join(dir, "app.yaml")
	old := filepath.Join(dir, "data-entry.yaml")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if _, oerr := os.Stat(old); oerr != nil {
			return fmt.Errorf("%s has neither app.yaml nor data-entry.yaml", dir)
		}
		if !write {
			path = old
		} else if err := rename(dir, old, path); err != nil {
			return err
		}
	}
	file, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var src sailconvert.Source
	if err := yaml.Unmarshal(file, &src); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	res, err := sailconvert.Convert(src)
	if err != nil {
		return err
	}
	out, err := res.Apply(file)
	if err != nil {
		return err
	}
	items := 0
	for _, s := range res.Screens {
		if s.For != "" {
			items++
		}
	}
	fmt.Fprintf(os.Stderr, "%d queries, %d screens (%d item screens)\n", len(res.Queries), len(res.Screens), items)
	for _, n := range res.Notes {
		fmt.Fprintln(os.Stderr, "note:", n)
	}
	if !write {
		_, err = os.Stdout.Write(out)
		return err
	}
	return os.WriteFile(path, out, 0o644)
}

// rename moves data-entry.yaml to app.yaml, with git when the project is a
// git checkout so history follows the file.
func rename(dir, old, path string) error {
	cmd := exec.Command("git", "-C", dir, "mv", "data-entry.yaml", "app.yaml")
	if cmd.Run() == nil {
		fmt.Fprintln(os.Stderr, "renamed data-entry.yaml to app.yaml (git mv)")
		return nil
	}
	if err := os.Rename(old, path); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "renamed data-entry.yaml to app.yaml")
	return nil
}
