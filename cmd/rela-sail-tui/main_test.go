package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/sourcehaven-bv/halyard-components/go/tuilens"
	"github.com/sourcehaven-bv/halyard/go/client"
	"github.com/sourcehaven-bv/halyard/go/client/tui"
)

func TestEndpoint(t *testing.T) {
	for _, raw := range []string{"https://example.org/team", "https://example.org/team/", "https://example.org/team/api/halyard/"} {
		got, err := endpoint(raw)
		if err != nil || got.String() != "https://example.org/team/api/halyard" {
			t.Errorf("%s: %v %v", raw, got, err)
		}
	}
	for _, raw := range []string{"file:///etc", "https://a:b@host", "https://host/?token=x", "/api"} {
		if _, err := endpoint(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	if run([]string{"-project", ".", "-server", "https://example.org"}) == nil {
		t.Fatal("accepted ambiguous connection")
	}
}

func TestLocalProject(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/client")); err != nil {
		t.Fatal(err)
	}
	r := tui.NewRenderers()
	tuilens.Register(r)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for range 2 {
		err := withProject(ctx, dir, tui.Config{Renderers: r, Token: "remote-only"}, func(ctx context.Context, cfg tui.Config) error {
			if cfg.Token != "" {
				return fmt.Errorf("local client inherited a token")
			}
			c, err := client.New(cfg.Server, cfg.HTTP, cfg.Token)
			if err != nil {
				return err
			}
			c.SetCaps(cfg.Renderers.Caps())
			if _, err = c.Shell(ctx); err != nil {
				return err
			}
			p, err := c.Page(ctx, "/entity/ticket/TKT-001")
			if err != nil {
				return err
			}
			if p.Title != "Check the compass" {
				return fmt.Errorf("unexpected title %q", p.Title)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestDesktopStreamCloses(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stopped := make(chan struct{})
	tr := desktopTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(stopped)
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "data: hello\n\n")
		<-r.Context().Done()
	})}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	buf := make([]byte, len("data: hello\n\n"))
	if _, err = io.ReadFull(res.Body, buf); err != nil || string(buf) != "data: hello\n\n" {
		t.Fatalf("stream: %s %v", buf, err)
	}
	res.Body.Close()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("handler did not stop when the stream was closed")
	}
}

func TestSummaryText(t *testing.T) {
	if got := summaryText("  Renée\n\x1b[31mvan\x1b[0m der Meer", 10); got != "Renée van\nder Meer" {
		t.Errorf("summary = %q", got)
	}
}
