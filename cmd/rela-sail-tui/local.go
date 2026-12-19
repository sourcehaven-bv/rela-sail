package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
	"github.com/vloothuis-lieuwes/halyard/go/client/tui"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// Use rela's desktop lifecycle. Only this process may reach its handler.
func withProject(ctx context.Context, path string, cfg tui.Config, run func(context.Context, tui.Config) error) (err error) {
	if err = relaapp.PrepareProcess(); err != nil {
		return err
	}
	p, err := relaapp.OpenLocal(ctx, localbackend.Opener{}, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	if p.NeedsSetup() {
		return errors.New("set up app.yaml before opening this project")
	}
	if err = p.Start(ctx); err != nil {
		return err
	}
	handler, err := p.Handler(halyardui.Builder())
	if err != nil {
		return err
	}
	cfg.Server = "http://localhost" + halyardui.Prefix
	cfg.Token = ""
	cfg.HTTP = tui.HTTPClient()
	cfg.HTTP.Transport = desktopTransport{handler}
	return run(ctx, cfg)
}

// relaapp requires direct, in-process calls. Stream responses through a pipe
// so the client can consume events before ServeHTTP returns.
type desktopTransport struct{ handler http.Handler }

func (t desktopTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "http" || req.URL.Host != "localhost" {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, errors.New("unexpected local endpoint")
	}
	ctx, cancel := context.WithCancel(req.Context())
	reader, writer := io.Pipe()
	body := &desktopBody{reader, cancel}
	w := &desktopWriter{header: make(http.Header), pipe: writer, ready: make(chan struct{})}
	r := req.Clone(ctx)
	r.RequestURI = r.URL.RequestURI()
	r.URL.Scheme, r.URL.Host = "", ""
	go func() {
		if r.Body != nil {
			defer r.Body.Close()
		}
		stop := context.AfterFunc(ctx, func() { writer.CloseWithError(ctx.Err()) })
		defer stop()
		defer writer.Close()
		t.handler.ServeHTTP(w, r)
		w.Flush()
	}()
	select {
	case <-ctx.Done():
		body.Close()
		return nil, ctx.Err()
	case <-w.ready:
		return &http.Response{StatusCode: w.status, Status: strconv.Itoa(w.status) + " " + http.StatusText(w.status), Header: w.sent, Body: body, ContentLength: -1, Request: req}, nil
	}
}

type desktopBody struct {
	*io.PipeReader
	cancel context.CancelFunc
}

func (b *desktopBody) Close() error { b.cancel(); return b.PipeReader.Close() }

type desktopWriter struct {
	header, sent http.Header
	status       int
	ready        chan struct{}
	pipe         *io.PipeWriter
}

func (w *desktopWriter) Header() http.Header { return w.header }
func (w *desktopWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.sent = w.header.Clone()
	w.status = code
	close(w.ready)
}
func (w *desktopWriter) Flush()                      { w.WriteHeader(http.StatusOK) }
func (w *desktopWriter) Write(p []byte) (int, error) { w.Flush(); return w.pipe.Write(p) }
