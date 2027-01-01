// Package halyardui is a rela web UI built on the Halyard contract: the
// server builds every page from the operator's config and rela's REST
// answers, and generic Halyard clients render them. It plugs into rela's
// router as a [uihost.UI] and serves the Halyard HTTP binding at [Prefix]
// on the /api/ mux, so identity binding and the ACL run before it. It reads
// and writes the project only through uihost.Host.API and Host.Watch, and
// imports only rela's public packages.
package halyardui

import (
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"time"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"

	"github.com/sourcehaven-bv/halyard/go/server"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// Prefix is the path under which the UI serves the Halyard HTTP binding.
const Prefix = "/api/halyard"

// heartbeat is the interval of a stream's SSE comments.
const heartbeat = 15 * time.Second

// maxStreams is the global backstop: it caps the streams one server holds
// open at once, shared by all principals.
const maxStreams = 1024

// maxStreamsPerPrincipal caps the streams one principal holds open at once,
// so one principal cannot take every slot of [maxStreams]. All callers
// without a named user share one principal's cap.
const maxStreamsPerPrincipal = 8

// Builder returns the [uihost.Builder] of the Halyard UI.
func Builder() uihost.Builder { return ProjectBuilder(func() string { return "" }) }

// ProjectBuilder scopes personal view options to the opened project.
func ProjectBuilder(project func() string) uihost.Builder {
	return func(h uihost.Host) uihost.UI {
		ui, err := New(h)
		if path := project(); err == nil && path != "" {
			if root, e := filepath.Abs(path); e == nil {
				handler := ui.api
				ui.api = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					handler.ServeHTTP(w, r.WithContext(pages.WithListOptions(r.Context(), root)))
				})
			}
		}
		// coverage-ignore-start: panic-invariant: the server sets every Host field
		if err != nil {
			panic(err)
		}
		// coverage-ignore-end
		return ui
	}
}

// UI is the Halyard UI for one server. It implements [uihost.UI].
type UI struct {
	api  http.Handler
	root http.Handler
}

// New builds the UI over h. Nil: h.API, h.Watch, h.State and h.StreamKey
// are rejected, because the first page or stream would fail without them.
func New(h uihost.Host) (*UI, error) {
	if h.API == nil || h.Watch == nil || h.State == nil || h.StreamKey == nil {
		return nil, errors.New("halyardui.New: Host.API, Host.Watch, Host.State and Host.StreamKey are required")
	}
	src, err := source.New(h.API)
	if err != nil {
		return nil, err
	}
	router, err := pages.New(pages.WithLook(src, h.Look, h.Edit))
	if err != nil {
		return nil, err
	}
	hub := &server.Hub{}
	sail := func() *sailconf.Config {
		c, err := sailconf.Of(h.State().Config)
		if err != nil {
			slog.Error("app.yaml: ui.sail cannot be read; its screens are off", "err", err)
			return nil
		}
		return c
	}
	router.SetSail(sail)
	if schema := h.State().Schema; schema != nil {
		for _, msg := range sail().UnknownNames(schema()) {
			slog.Error("app.yaml names something the schema lacks; pages leave it out", "problem", msg)
		}
	}
	p, err := newProvider(h.State, router, newLiveBridge(h.Watch, hub))
	if err != nil {
		return nil, err
	}
	p.principal = h.StreamKey
	binding, err := server.Handler(p, serverOptions(hub, heartbeat, slog.Default(), p.fallbackLabels))
	if err != nil {
		return nil, err
	}
	return &UI{
		api: guard(withDownloads(binding, h.API), newStreamLimits(maxStreamsPerPrincipal, maxStreams),
			h.StreamKey, 2*heartbeat),
		root: webRoot(distFS(), p.hostLang),
	}, nil
}

// Mount registers nothing: [UI.Root] serves the web client.
func (u *UI) Mount(*http.ServeMux) {}

// MountAPI registers the Halyard binding on the router's /api/ mux.
func (u *UI) MountAPI(mux *http.ServeMux) {
	mux.Handle(Prefix+"/", u.api)
}

// Root serves the embedded web client; see webRoot.
func (u *UI) Root() http.Handler { return u.root }

// EditorBundle returns nil: the Halyard UI has no <rela-editor> bundle.
func (u *UI) EditorBundle() (js, css []byte) { return nil, nil }

// DesignerHandler mounts a single local draft without the project's API.
// Existing projects must only use the in-process transport.
func DesignerHandler(p server.Provider) (http.Handler, error) {
	binding, err := server.Handler(p, serverOptions(&server.Hub{}, heartbeat, slog.Default(), nil))
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle(Prefix+"/", http.StripPrefix(Prefix, binding))
	mux.Handle("/", webRoot(distFS(), nil))
	return mux, nil
}
