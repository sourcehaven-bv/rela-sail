//go:build sqlite

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Sourcehaven-BV/rela-sail/internal/designer"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

func TestDesignerStaysInProcess(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "book.rela"), filepath.Join(dir, "copy.rela")
	_, err := designer.Build(designer.Request{Destination: src, Body: []byte(`[{"kind":"addEntity","entity":"book","label":"Book"}]`)})
	if err != nil {
		t.Fatal(err)
	}
	h, err := localDesigner(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	c := http.Client{Transport: desktopTransport{h}}
	r, err := c.Get("http://localhost" + halyardui.Prefix + "/shell")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatal(r.Status)
	}
	if _, err = os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("copy created before review")
	}
	if err := run([]string{"-server", "https://example.org", "-design-output", dst}); err == nil {
		t.Fatal("remote designer accepted")
	}
}
