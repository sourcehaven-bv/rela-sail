//go:build desktop

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
)

//go:embed welcome.html
var welcomeHTML string
var welcome = template.Must(template.New("welcome").Parse(welcomeHTML))

type desktop struct {
	ctx      context.Context
	confirm  func(string, string, string) bool
	pick     func(folder bool) (string, error)
	buffered bool
	problem  string
	mu       sync.Mutex
	project  *localproject.Project
	choosing bool
	closed   bool
}

func (d *desktop) load(selectPath func() (string, error)) (bool, error) {
	d.mu.Lock()
	if d.choosing || d.closed || d.project != nil {
		d.mu.Unlock()
		return false, errors.New("already opening a project")
	}
	d.choosing = true
	d.mu.Unlock()
	defer func() { d.mu.Lock(); d.choosing = false; d.mu.Unlock() }()
	path, err := selectPath()
	if err != nil || path == "" {
		return false, err
	}
	full := path
	if abs, err := filepath.Abs(path); err == nil {
		full = abs
	}
	if d.confirm == nil || !d.confirm("Open "+shown(filepath.Base(full))+"?", shown(full)+"\n\nThis project can run jobs and change local files. Only open projects you trust.", "Open") {
		return false, nil
	}
	p, err := localproject.Open(d.ctx, path)
	if err != nil {
		return false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return false, p.Close()
	}
	d.project = p
	return true, nil
}

// shown escapes characters that could disguise a path in a native prompt:
// controls, line separators and bidi or other format characters.
func shown(path string) string {
	var sb strings.Builder
	for _, r := range path {
		if unicode.IsGraphic(r) && !unicode.Is(unicode.Cf, r) {
			sb.WriteRune(r)
		} else {
			fmt.Fprintf(&sb, "\\u%04X", r)
		}
	}
	return sb.String()
}

func (d *desktop) close() {
	d.mu.Lock()
	d.closed = true
	p := d.project
	d.project = nil
	d.mu.Unlock()
	if p != nil {
		if err := p.Close(); err != nil {
			log.Printf("closing project: %v", err)
		}
	}
}

func (d *desktop) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	p, closed := d.project, d.closed
	d.mu.Unlock()
	if closed {
		http.Error(w, "Sail is closing", http.StatusServiceUnavailable)
		return
	}
	if p != nil {
		// The pinned WebView2 writer buffers the entire response. Use Halyard's
		// static response so it never buffers an unbounded event stream.
		if d.buffered && r.URL.Path == halyardui.Prefix+"/stream" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		p.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := welcome.Execute(w, d.problem); err != nil {
			log.Printf("welcome: %v", err)
		}
	case r.Method == http.MethodPost && (r.URL.Path == "/open/folder" || r.URL.Path == "/open/document"):
		d.choose(w, r.URL.Path == "/open/folder")
	default:
		http.NotFound(w, r)
	}
}

// A web request can ask for a dialog, never supply a path. Avoid holding
// the project lock while the native dialog is waiting for user input.
func (d *desktop) choose(w http.ResponseWriter, folder bool) {
	ok, err := d.load(func() (string, error) { return d.pick(folder) })
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	} else if !ok {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusOK)
	}
}
