// Command rela-sail-tui opens a remote Sail server or a local rela project.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/tuilens"
	"github.com/vloothuis-lieuwes/halyard/go/client/tui"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "rela-sail-tui:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("rela-sail-tui", flag.ContinueOnError)
	server := flags.String("server", "", "Sail server URL (optional HALYARD_TOKEN)")
	project := flags.String("project", "", "local project folder or .rela document (desktop access)")
	start := flags.String("open", "", "page path to open initially")
	palette := flags.String("palette", "", "recognition colours: standard or safe")
	images := flags.Bool("images", true, "display images instead of alt text")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*server == "") == (*project == "") {
		return errors.New("specify either --server URL or --project PATH")
	}
	display := tuilens.DetectDisplay(os.Stdin, os.Stdout, os.Environ())
	display.HideRecordKeys = true
	opts := []tuilens.Option{tuilens.WithDisplay(display)}
	if *palette != "" {
		p, err := tuilens.ParsePalette(*palette)
		if err != nil {
			return err
		}
		opts = append(opts, tuilens.WithPalette(p))
	}
	r := tui.NewRenderers()
	tuilens.Register(r, opts...)
	cfg := tui.Config{Start: *start, NoImages: !*images, Renderers: r, HTTP: tui.HTTPClient()}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if *project != "" {
		return withProject(ctx, *project, cfg, tui.Run)
	}
	base, err := endpoint(*server)
	if err != nil {
		return err
	}
	cfg.Server = base.String()
	cfg.Token = os.Getenv("HALYARD_TOKEN")
	cfg.HTTP.Transport = originTransport{cfg.HTTP.Transport, base.Scheme + "://" + base.Host}
	return tui.Run(ctx, cfg)
}

func endpoint(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("expected a server URL without credentials, query or fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, halyardui.Prefix) {
		u = u.JoinPath(halyardui.Prefix)
	}
	return u, nil
}

// rela checks Origin on requests made by native clients too.
type originTransport struct {
	next   http.RoundTripper
	origin string
}

func (t originTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Origin", t.origin)
	return t.next.RoundTrip(r)
}
