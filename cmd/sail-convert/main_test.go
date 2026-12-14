package main

import (
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	schema  = "entities: {task: {}}\n"
	app     = "# ours\nlists:\n  open: {entity_type: task, title: Open}\n  \"b\\e[31m\": {entity_type: task, order: manual}\n"
	refused = "lists: {open: {entity_type: task}}\nui: {deck: {a: 1}}\n"
)

// projectDir makes a project of files, with schema.yaml, readable by its
// owner only.
func projectDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["schema.yaml"] = schema
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// contents maps each file in dir to its text.
func contents(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() == ".git" {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(filepath.Join(dir, p))
		out[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDryRun(t *testing.T) {
	dir := projectDir(t, map[string]string{"data-entry.yaml": app})
	var stdout, stderr strings.Builder
	if err := run(dir, false, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stdout.String(), app) || !strings.Contains(stdout.String(), "queries:\n  open:") {
		t.Errorf("stdout = %s", &stdout)
	}
	want := "1 queries, 1 screens (0 item screens)\n" +
		`note: list "b\x1b[31m": it has order: manual, which a query read ignores; left as it is` + "\n"
	if stderr.String() != want {
		t.Errorf("stderr = %q, want %q", &stderr, want)
	}
	if got := contents(t, dir); len(got) != 2 || got["data-entry.yaml"] != app {
		t.Errorf("a dry run left %v", got)
	}
}

func TestWrite(t *testing.T) {
	for _, name := range []string{"app.yaml", "data-entry.yaml"} {
		for _, git := range []bool{false, true} {
			dir := projectDir(t, map[string]string{name: app})
			if git {
				for _, args := range [][]string{{"init", "-q"}, {"add", "."}} {
					if b, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
						t.Skipf("git %v: %s", args, b)
					}
				}
			}
			var dry strings.Builder
			if err := run(dir, false, &dry, io.Discard); err != nil {
				t.Fatal(err)
			}
			if err := run(dir, true, io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}
			if got := contents(t, dir); len(got) != 2 || got["app.yaml"] != dry.String() {
				t.Errorf("%s, git %v: files = %v", name, git, got)
			}
			if info, err := os.Stat(filepath.Join(dir, "app.yaml")); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%s: mode = %v, %v", name, info.Mode(), err)
			}
		}
	}
}

func TestWriteThroughALink(t *testing.T) {
	dir := projectDir(t, map[string]string{"real.yaml": app})
	if err := os.Symlink("real.yaml", filepath.Join(dir, "data-entry.yaml")); err != nil {
		t.Skip(err)
	}
	if err := run(dir, true, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if to, err := os.Readlink(filepath.Join(dir, "app.yaml")); err != nil || to != "real.yaml" {
		t.Errorf("app.yaml links to %q, %v", to, err)
	}
	if got := contents(t, dir); !strings.Contains(got["real.yaml"], "queries:") {
		t.Errorf("files = %v", got)
	}
}

// A refused conversion leaves the files as they are.
func TestRefusalChangesNothing(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"cannot edit":   {"data-entry.yaml": refused},
		"already done":  {"app.yaml": app + "queries: {a: {entity_type: task}}\n"},
		"not YAML":      {"data-entry.yaml": "lists: ["},
		"no such files": {},
	} {
		dir := projectDir(t, files)
		before := contents(t, dir)
		if err := run(dir, true, io.Discard, io.Discard); err == nil {
			t.Errorf("%s: no error", name)
		}
		after := contents(t, dir)
		if len(after) != len(before) {
			t.Errorf("%s: files = %v", name, after)
		}
		for f, text := range before {
			if after[f] != text {
				t.Errorf("%s: %s changed", name, f)
			}
		}
	}
}
