package halyardui_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

// An open entity stream of a local project gets a new frame when the
// entity changes outside the UI: in its file on disk, or through rela's API
// as another user.
//
// Skipped until rela's pkg/localbackend calls App.StartWatching: without
// it the change feed never starts, so Host.Watch never wakes in local mode.
func TestLocal_StreamFollowsOutsideChanges(t *testing.T) {
	t.Skip("rela's local backend does not start the change feed")
	for name, change := range map[string]func(t *testing.T, p *project, srv string){
		"file": func(t *testing.T, p *project, _ string) {
			t.Helper()
			path := filepath.Join(p.root, "entities", "tickets", "TKT-1.md")
			if err := os.WriteFile(path, []byte("---\nid: TKT-1\ntype: ticket\ntitle: \"two\"\n---\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"api": func(t *testing.T, _ *project, srv string) {
			t.Helper()
			t.Setenv("RELA_DEV_USER", "bob")
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch, srv+"/api/v1/tickets/TKT-1",
				strings.NewReader(`{"properties":{"title":"two"}}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", srv)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			if b, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK {
				t.Fatalf("patch as bob = %d %s", res.StatusCode, b)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := openProject(t, oneTicket("one"))
			srv := streamServer(t, p.handler)
			c := frames(t, openStream(t, srv, "/entity/ticket/TKT-1"))
			if f := nextFrame(t, c); f.Page == nil || entryTitle(t, f.Page) != "one" {
				t.Fatalf("first frame = %+v, want the page with title one", f)
			}
			change(t, p, srv.URL)
			if f := frameWithin(t, c, 10*time.Second); f.Page == nil || entryTitle(t, f.Page) != "two" {
				t.Fatalf("frame after the change = %+v, want the page with title two", f)
			}
		})
	}
}

// frameWithin is the next frame of c, or a failure after d.
func frameWithin(t *testing.T, c <-chan *halyard.Frame, d time.Duration) *halyard.Frame {
	t.Helper()
	select {
	case f, ok := <-c:
		if !ok {
			t.Fatal("stream ended")
		}
		return f
	case <-time.After(d):
		t.Fatalf("no frame within %s", d)
	}
	return nil
}
