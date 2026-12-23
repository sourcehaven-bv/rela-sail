//go:build desktop && sqlite

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
)

func request(d *desktop, method, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	w := httptest.NewRecorder()
	d.ServeHTTP(w, r)
	return w
}

func TestPicker(t *testing.T) {
	for _, kind := range []string{"folder", "document"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS("../../testdata/client")); err != nil {
				t.Fatal(err)
			}
			path := dir
			if kind == "document" {
				path = filepath.Join(t.TempDir(), "example.rela")
				if err := localbackend.NewDocument(t.Context(), dir, path); err != nil {
					t.Fatal(err)
				}
			}
			picks := 0
			d := &desktop{ctx: t.Context(), buffered: true, pick: func(folder bool) (string, error) {
				picks++
				if folder != (kind == "folder") {
					t.Fatal("wrong dialog")
				}
				return path, nil
			}}
			defer d.close()
			d.confirm = func(string, string, string) bool { return false }
			if got := request(d, "POST", "/open/"+kind); got.Code != 204 || d.project != nil {
				t.Fatal("cancelled project opened")
			}
			d.confirm = func(string, string, string) bool { return true }
			if got := request(d, "POST", "/open/"+kind+"?path=/ignored"); got.Code != 200 {
				t.Fatalf("open: %d %s", got.Code, got.Body)
			}
			got := request(d, "GET", "/api/halyard/page?path=/entity/ticket/TKT-001")
			var page struct{ Title string }
			if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &page) != nil || page.Title != "Check the compass" {
				t.Fatalf("page: %d %s", got.Code, got.Body)
			}
			if got := request(d, "GET", "/api/halyard/stream"); got.Code != 204 {
				t.Fatal(got.Code)
			}
			request(d, "POST", "/open/"+kind)
			if picks != 2 {
				t.Fatal("picker still available after loading")
			}
			d.close()
			if got := request(d, "GET", "/"); got.Code != 503 {
				t.Fatal("closed project still served")
			}
		})
	}
}

func TestCancelAndRetry(t *testing.T) {
	d := &desktop{ctx: t.Context(), problem: "<script>alert(1)</script>", pick: func(bool) (string, error) { return "", nil }}
	if got := request(d, "GET", "/"); got.Code != 200 || strings.Contains(got.Body.String(), d.problem) {
		t.Fatal("unsafe or missing welcome screen")
	}
	if got := request(d, "GET", "/open/folder"); got.Code != 404 {
		t.Fatal("GET must not open a dialog")
	}
	for range 2 {
		if got := request(d, "POST", "/open/folder"); got.Code != http.StatusNoContent {
			t.Fatal(got.Code)
		}
	}
}

func TestShownEscapesDisguisingCharacters(t *testing.T) {
	for in, want := range map[string]string{
		"/home/a/project":              "/home/a/project",
		"/tmp/evil\u202Eler.rela":      `/tmp/evil\u202Eler.rela`,
		"/tmp/a\u2028b\u0085c\nd\x1be": `/tmp/a\u2028b\u0085c\u000Ad\u001Be`,
		"/tmp/zero\u200Bwidth":         `/tmp/zero\u200Bwidth`,
		"/tmp/caf\u00e9 \u00fc":        "/tmp/caf\u00e9 \u00fc",
	} {
		if got := shown(in); got != want {
			t.Errorf("shown(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLaunchArgumentNeedsConfirmation(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/client")); err != nil {
		t.Fatal(err)
	}
	var title, message string
	d := &desktop{ctx: t.Context(), confirm: func(ti, m, _ string) bool { title, message = ti, m; return false }}
	defer d.close()
	ok, err := d.load(func() (string, error) { return dir, nil })
	if ok || err != nil || d.project != nil {
		t.Fatalf("cancelled launch argument opened: %v %v", ok, err)
	}
	if !strings.Contains(title, filepath.Base(dir)) || !strings.Contains(message, dir) {
		t.Fatalf("prompt does not name the project: %q %q", title, message)
	}
	d.confirm = nil
	if ok, err := d.load(func() (string, error) { return dir, nil }); ok || err != nil || d.project != nil {
		t.Fatal("launch argument opened without a confirmer")
	}
}
