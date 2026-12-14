// Command sail-convert gives an existing rela project a first `queries:`
// and `ui.sail:`, made from its lists, boards and entity pages (see
// package sailconvert).
//
//	sail-convert [-write] <project dir>
//
// Without -write it prints the converted file and changes nothing. With
// -write it replaces app.yaml, and renames data-entry.yaml to app.yaml when
// the project still has the old name. It changes nothing when the conversion
// fails; when only the last write fails, app.yaml can hold the old text.
// Either way it prints to stderr which lists, boards and pages stay
// as they are, and why.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/Sourcehaven-BV/rela-sail/internal/sailconvert"
)

func main() {
	write := flag.Bool("write", false, "write app.yaml in place, and rename data-entry.yaml to it")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: sail-convert [-write] <project dir>")
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *write, os.Stdout, os.Stderr); err != nil {
		// A YAML error can quote the file, so leave out control characters.
		msg := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\n' {
				return unicode.ReplacementChar
			}
			return r
		}, err.Error())
		fmt.Fprintln(os.Stderr, "sail-convert:", msg)
		os.Exit(1)
	}
}

func run(dir string, write bool, stdout, stderr io.Writer) error {
	path := filepath.Join(dir, "app.yaml")
	from := path
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		from = filepath.Join(dir, "data-entry.yaml")
		if _, err := os.Stat(from); err != nil {
			return fmt.Errorf("%s has neither app.yaml nor data-entry.yaml", dir)
		}
	}
	file, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	var src sailconvert.Source
	if err := yaml.Unmarshal(file, &src); err != nil {
		return fmt.Errorf("%s: %w", from, err)
	}
	if src.Schema, err = sailconvert.LoadSchema(os.DirFS(dir)); err != nil {
		return err
	}
	res, err := sailconvert.Convert(src)
	if err != nil {
		return err
	}
	out, err := res.Apply(file)
	if err != nil {
		return fmt.Errorf("%s: %w", from, err)
	}
	items := 0
	for _, s := range res.Screens {
		if s.For != "" {
			items++
		}
	}
	_, _ = fmt.Fprintf(stderr, "%d queries, %d screens (%d item screens)\n", len(res.Queries), len(res.Screens), items)
	for _, n := range res.Notes {
		_, _ = fmt.Fprintln(stderr, "note:", n)
	}
	if !write {
		_, err = stdout.Write(out)
		return err
	}
	return replace(dir, from, path, out, stderr)
}

// replace writes out to path and removes from, the file it was made of. It
// writes a temporary file first, so a failed write leaves the old text.
func replace(dir, from, path string, out []byte, stderr io.Writer) error {
	target, err := filepath.EvalSymlinks(from)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".sail-convert-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // gone after the rename
	_, err = tmp.Write(out)
	if err = errors.Join(err, tmp.Chmod(info.Mode().Perm()), tmp.Close()); err != nil {
		return err
	}
	if from != path {
		if err := rename(dir, from, path, stderr); err != nil {
			return err
		}
		if target, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), target)
}

// rename moves data-entry.yaml to app.yaml, with git when the project is a
// git checkout so history follows the file. It turns off the programs that the
// checkout's own git settings could run.
func rename(dir, from, path string, stderr io.Writer) error {
	if exec.Command("git", "-C", dir, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "mv", "data-entry.yaml", "app.yaml").Run() == nil {
		_, _ = fmt.Fprintln(stderr, "renamed data-entry.yaml to app.yaml (git mv)")
		return nil
	}
	if err := os.Rename(from, path); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(stderr, "renamed data-entry.yaml to app.yaml")
	return nil
}
