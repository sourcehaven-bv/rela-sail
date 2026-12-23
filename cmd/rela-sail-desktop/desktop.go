//go:build desktop

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
)

//go:embed welcome.html
var welcomeHTML string
var welcome = template.Must(template.New("welcome").Parse(welcomeHTML))

type desktop struct {
	ctx                            context.Context
	pick                           func(bool) (string, error)
	confirm                        func(string, string, string) bool
	browse                         func(string) error
	buffered                       bool
	mu                             sync.Mutex
	problem, update, path, history string
	recent                         []recent
	project                        *localproject.Project
	choosing, closed               bool
}

func (d *desktop) failure(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.problem, d.update = err.Error(), ""
	var mismatch *sailversion.Incompatible
	if errors.As(err, &mismatch) {
		d.problem = mismatch.Message
		d.update = mismatch.URL
	}
}

// Serialize picker, Finder, recent-file and reset requests without holding a
// lock across native dialogs. The existing project stays live until success.
func (d *desktop) load(selectPath func() (string, error), reset bool) (bool, error) {
	d.mu.Lock()
	previous := d.project
	if d.closed || d.choosing || reset != (previous != nil) || reset && previous.Preview == nil {
		d.mu.Unlock()
		return false, errors.New("close the current project before opening another")
	}
	d.choosing = true
	d.mu.Unlock()
	defer func() { d.mu.Lock(); d.choosing = false; d.mu.Unlock() }()
	path, err := selectPath()
	if err != nil || path == "" {
		return false, err
	}
	if d.confirm == nil {
		return false, errors.New("project confirmation unavailable")
	}
	info, err := sailversion.Inspect(d.ctx, path)
	if err != nil {
		return false, err
	}
	full := path
	if abs, err := filepath.Abs(path); err == nil {
		full = abs
	}
	title, action := "Open "+shown(filepath.Base(full))+"?", "Open"
	message := "This project can run jobs and change local files. Only open projects you trust."
	if info.Preview != nil {
		message = "Only open previews from a source you trust. Changes go to a temporary copy. Sail does not verify the publisher."
	}
	if reset {
		if info.Preview == nil || *info.Preview != *previous.Preview {
			return false, errors.New("the original preview has changed")
		}
		title, action = "Reset preview?", "Reset"
		message = "Discard your changes and reopen the preview from disk. Only continue if you trust the file."
	}
	if !d.confirm(title, shown(full)+"\n\n"+message, action) {
		return false, nil
	}
	p, err := localproject.OpenConfirmed(d.ctx, path, info)
	if err != nil {
		return false, err
	}
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return false, p.Close()
	}
	d.project, d.path = p, path
	d.remember(path, p.Preview != nil)
	d.mu.Unlock()
	if previous != nil {
		go closeProject(previous)
	}
	return true, nil
}

func closeProject(p *localproject.Project) {
	if p != nil {
		if err := p.Close(); err != nil {
			log.Printf("closing project: %v", err)
		}
	}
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

// displayed returns preview metadata for the banner. The document author
// controls it, so drop characters that reorder or hide text and bound its
// length.
func displayed(p *relaapp.Preview) *relaapp.Preview {
	if p == nil {
		return nil
	}
	c := *p
	c.Repository = plain(c.Repository, false, 200)
	c.Commit = plain(c.Commit, false, 64)
	c.RuntimeCommit = plain(c.RuntimeCommit, false, 64)
	c.Instructions = plain(c.Instructions, true, 2000)
	return &c
}

func plain(s string, lines bool, limit int) string {
	var sb strings.Builder
	n := 0
	for _, r := range s {
		if n == limit {
			sb.WriteRune('…')
			break
		}
		switch {
		case r == '\n' && lines:
		case r == '\t' || r == '\n' || r == 0x2028 || r == 0x2029 || r == 0x85:
			r = ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			continue
		}
		sb.WriteRune(r)
		n++
	}
	return sb.String()
}

func (d *desktop) close() {
	d.mu.Lock()
	d.closed = true
	p := d.project
	d.project = nil
	d.mu.Unlock()
	closeProject(p)
}

func (d *desktop) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	p, closed, path, problem, update, items := d.project, d.closed, d.path, d.problem, d.update, d.recent
	d.mu.Unlock()
	if closed {
		http.Error(w, "Sail is closing", 503)
		return
	}
	route := r.URL.Path
	if p != nil {
		if route == "/_sail/preview" && r.Method == "GET" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(displayed(p.Preview))
			return
		}
		if p.Preview != nil {
			if route == "/_sail/reset" && r.Method == "POST" {
				ok, err := d.load(func() (string, error) { return path, nil }, true)
				respond(w, ok, err)
				return
			}
			// No remote images or network integrations in a preview.
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; font-src 'self' data:; worker-src 'self' blob:; object-src 'none'; base-uri 'none'; form-action 'self'")
			if strings.HasPrefix(route, "/api/") && !strings.HasPrefix(route, halyardui.Prefix+"/") {
				http.NotFound(w, r)
				return
			}
		}
		// WebView2 buffers the entire stream. Request static Halyard pages.
		if d.buffered && route == halyardui.Prefix+"/stream" {
			w.WriteHeader(204)
			return
		}
		p.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case r.Method == "GET" && route == "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := welcome.Execute(w, struct {
			Problem, Update, Version string
			Recent                   []recent
		}{problem, update, sailversion.Version, items}); err != nil {
			log.Printf("welcome: %v", err)
		}
	case r.Method == "POST" && route == "/open/update" && update != "" && d.browse != nil:
		respond(w, false, d.browse(update))
	case r.Method == "POST" && (route == "/open/folder" || route == "/open/document" || strings.HasPrefix(route, "/open/recent/")):
		ok, err := d.load(func() (string, error) {
			if id, found := strings.CutPrefix(route, "/open/recent/"); found {
				i, e := strconv.Atoi(id)
				if e != nil || i < 0 || i >= len(items) {
					return "", errors.New("invalid selection")
				}
				return items[i].Path, nil
			}
			return d.pick(route == "/open/folder")
		}, false)
		if err != nil {
			d.failure(err)
			w.WriteHeader(200)
			return
		}
		respond(w, ok, nil)
	default:
		http.NotFound(w, r)
	}
}
func respond(w http.ResponseWriter, ok bool, err error) {
	if err != nil {
		http.Error(w, err.Error(), 400)
	} else if !ok {
		w.WriteHeader(204)
	} else {
		w.WriteHeader(200)
	}
}
