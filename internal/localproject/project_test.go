//go:build sqlite

package localproject

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
)

func TestDisposablePreview(t *testing.T) {
	dir := "../../testdata/client"
	path := filepath.Join(t.TempDir(), "example.rela")
	if err := localbackend.NewPreview(t.Context(), dir, dir, path, relaapp.Preview{PR: 3}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		p, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if p.Preview == nil || p.Preview.PR != 3 || p.project.Opened() == path {
			t.Fatal("preview was not isolated")
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, httptest.NewRequest("GET", "/api/halyard/page?path=/entity/ticket/TKT-001", nil))
		if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("Check the compass")) {
			t.Fatal(w.Code, w.Body.String())
		}
		copyPath := p.project.Opened()
		if err = p.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(copyPath); !os.IsNotExist(err) {
			t.Fatal("scratch not removed")
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("source preview changed")
	}
}

func TestPreviewArtifact(t *testing.T) {
	path := os.Getenv("SAIL_TEST_PREVIEW")
	if path == "" {
		t.Skip("set SAIL_TEST_PREVIEW to smoke test a packaged project")
	}
	p, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.Preview == nil {
		t.Fatal("not a preview")
	}
	route := os.Getenv("SAIL_TEST_ROUTE")
	if route == "" {
		route = "/"
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", "/api/halyard/page?path="+route, nil))
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(os.Getenv("SAIL_TEST_TEXT"))) {
		t.Fatal(w.Code, w.Body.String())
	}
}
