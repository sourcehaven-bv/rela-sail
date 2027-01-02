// Package pages maps rela onto Halyard pages: it turns the operator's config
// and rela's REST answers into pages, and Halyard submits into REST writes.
// It reads and writes only through the [Reader] and [Writer] it is given,
// computes no aggregate over rows and makes no access decision: every
// answer it maps was gated by rela for the user, and rela checks every
// write again.
package pages

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"

	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// Reader is what a page build reads from rela.
type Reader interface {
	Schema(ctx context.Context) (*v1.Schema, error)
	Entity(ctx context.Context, plural, id string, rd source.Read) (*v1.Entity, error)
}

// Writer is what a submit writes to rela.
type Writer interface {
	PatchEntity(ctx context.Context, plural, id string, p source.Patch) (*v1.Entity, error)
}

// API sends any request to rela's /api/v1 as the user (see
// [source.Source.Do]). Lens code builds typed reads on it in its own file.
type API interface {
	Do(ctx context.Context, method, path string, in, out any) error
}

// Backend is everything a route may use.
type Backend interface {
	Reader
	Writer
	API
}

// Built is a page, the GETs under /api/v1 whose changes change it, and
// what performs its actions.
type Built struct {
	Page *halyard.Page
	Live []uihost.LiveSub
	// Submit performs an action of Page, with what the build read. Nil for
	// a page without actions.
	Submit SubmitFunc
	// declared are the page's actions that declared a form, by id, as
	// declared, once the router placed their forms (see [placeForms]).
	declared map[string]halyard.Action
}

// maxPathBytes caps a Halyard path.
const maxPathBytes = 2048

// Target is a parsed Halyard path.
type Target struct {
	// Segs are the unescaped path segments after the space prefix.
	Segs []string
	// Space is the space a `/s/<space>/` prefix selects; empty for none.
	Space string
	Query url.Values
	// Read carries the `world` and `as_of` query parameters, forwarded on
	// every read the page makes.
	Read source.Read
}

// ParseTarget parses a Halyard path. A path with an empty, `.` or `..`
// segment, or over the length cap, is [server.ErrNotFound].
func ParseTarget(path string) (Target, error) {
	if path == "" || len(path) > maxPathBytes || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return Target{}, server.ErrNotFound
	}
	u, err := url.Parse(path)
	if err != nil || u.Fragment != "" {
		return Target{}, server.ErrNotFound
	}
	segs, ok := splitSegments(u.EscapedPath())
	if !ok {
		return Target{}, server.ErrNotFound
	}
	q := u.Query()
	t := Target{Query: q, Read: source.Read{World: q.Get("world"), AsOf: q.Get("as_of")}}
	if len(segs) >= 2 && segs[0] == "s" {
		t.Space, segs = segs[1], segs[2:]
	}
	t.Segs = segs
	return t, nil
}

func splitSegments(escaped string) ([]string, bool) {
	trimmed := strings.TrimSuffix(strings.TrimPrefix(escaped, "/"), "/")
	if trimmed == "" {
		return nil, true
	}
	raw := strings.Split(trimmed, "/")
	out := make([]string, len(raw))
	for i, r := range raw {
		s, err := url.PathUnescape(r)
		if err != nil || s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\x00") {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

// Input is what one route call works with.
type Input struct {
	Reads  Reader
	Writes Writer
	// API reaches the rest of rela's API, for reads and writes not in
	// Reader and Writer.
	API API
	// Config is the operator's config, read once for the operation.
	Config *v1.Config
	Target Target
	// Args are the values of the pattern's `{name}` segments; "..." holds
	// the rest of the path joined with "/".
	Args map[string]string
	// Lang is the language of the mapper's own text.
	Lang Lang
	// Sail is the operator's `ui.sail:` block; never nil.
	Sail *sailconf.Config
	// separateComments keeps text anchors on Details when the screen gives the conversation its own tab.
	separateComments bool
	relationTags     map[string]string
	// router builds other pages, for the action form page.
	router *Router
}

// SubmitFunc performs action a of submit s on the page it was built with.
type SubmitFunc func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error)

// Route is one entry of the route table.
type Route struct {
	// Pattern is a path like "entity/{type}/{id}". A segment "{name}"
	// matches any segment; a last segment "..." matches one or more.
	Pattern string
	Build   func(ctx context.Context, in Input) (Built, error)
	// Task marks a page that holds a form: actions open it as a task
	// (see [Router.taskIntents]).
	Task bool
}

// Router dispatches Halyard paths to routes.
type Router struct {
	be     Backend
	routes []Route
	sail   func() *sailconf.Config
}

// SetSail sets the source of the `ui.sail:` block, read on every build so
// a config reload takes effect. Nil fn reads an absent block.
func (r *Router) SetSail(fn func() *sailconf.Config) { r.sail = fn }

// sailConf is the current `ui.sail:` block; never nil.
func (r *Router) sailConf() *sailconf.Config {
	if r.sail != nil {
		if c := r.sail(); c != nil {
			return c
		}
	}
	return &sailconf.Config{}
}

// New returns the router over the full route table. Nil is rejected.
func New(be Backend) (*Router, error) {
	return NewWith(be, Routes())
}

// NewWith returns a router over routes. Nil is rejected.
func NewWith(be Backend, routes []Route) (*Router, error) {
	if be == nil {
		return nil, errors.New("pages.New: nil Backend")
	}
	return &Router{be: be, routes: routes}, nil
}

func (r *Router) match(cfg *v1.Config, t Target) (*Route, Input, bool) {
	for i := range r.routes {
		if args, ok := matchPattern(r.routes[i].Pattern, t.Segs); ok {
			return &r.routes[i], Input{Reads: r.be, Writes: r.be, API: r.be, Config: cfg, Target: t, Args: args, Sail: r.sailConf(), router: r}, true
		}
	}
	return nil, Input{}, false
}

func matchPattern(pattern string, segs []string) (map[string]string, bool) {
	parts := strings.Split(pattern, "/")
	args := map[string]string{}
	for i, p := range parts {
		if p == "..." {
			if i >= len(segs) || i != len(parts)-1 {
				return nil, false
			}
			args["..."] = strings.Join(segs[i:], "/")
			return args, true
		}
		if i >= len(segs) {
			return nil, false
		}
		switch {
		case strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}"):
			args[p[1:len(p)-1]] = segs[i]
		case p != segs[i]:
			return nil, false
		}
	}
	return args, len(parts) == len(segs)
}

// itemScreenTarget is t moved to the item screen of `ui.sail` when t is an
// entity page of a type that has one, so "Open as page" from the
// inspector opens the operator's screen.
func (r *Router) itemScreenTarget(t Target) Target {
	if len(t.Segs) != 3 || t.Segs[0] != "entity" {
		return t
	}
	sc := r.sailConf().ItemScreen(t.Segs[1])
	if sc == "" {
		return t
	}
	t.Segs = []string{"screen", sc, t.Segs[2]}
	return t
}

type viewerKey struct{}

// WithViewer marks a host-wide view-only session. This shapes controls only.
// Rela still authorizes each operation independently.
func WithViewer(ctx context.Context) context.Context {
	return context.WithValue(ctx, viewerKey{}, true)
}

func isViewer(ctx context.Context) bool { return ctx.Value(viewerKey{}) == true }

// Build builds the page at t. An unknown path is [server.ErrNotFound].
func (r *Router) Build(ctx context.Context, cfg *v1.Config, t Target) (Built, error) {
	ctx = WithConfigLang(ctx, cfg)
	b, err := r.buildRaw(ctx, cfg, t)
	if err != nil {
		return b, err
	}
	if isViewer(ctx) && b.Page != nil {
		// Keep navigation, search and filters. Some collection actions are
		// declared without any row (and therefore without row affordances).
		b.Page.Actions = slices.DeleteFunc(b.Page.Actions, func(a halyard.Action) bool {
			if a.Kind == halyard.KindSubmit {
				return true
			}
			if a.Kind != halyard.KindOpen {
				return false
			}
			target, err := ParseTarget(a.To)
			if err != nil {
				return false
			}
			route, _, ok := r.match(cfg, target)
			return ok && route.Task
		})
	}
	routeArea(r.sailConf(), t, b.Page)
	placeForms(ctx, t, &b)
	r.taskIntents(cfg, &b)
	if b.Page != nil && t.Query.Has(panelParam) {
		b.Page.Actions = append(b.Page.Actions, openAsPage(langOf(ctx), r.itemScreenTarget(t)))
	}
	b.Live = trimLive(b.Live, t.Read.AsOf != "")
	return b, nil
}

// buildRaw builds the page at t with its actions as declared: forms are
// not placed yet.
func (r *Router) buildRaw(ctx context.Context, cfg *v1.Config, t Target) (Built, error) {
	route, in, ok := r.match(cfg, t)
	if !ok {
		return Built{}, server.ErrNotFound
	}
	in.Lang = langOf(ctx)
	return route.Build(ctx, in)
}

// taskIntents opens each page holding a form as a task (core 6.5): an open
// action of b's page to a task route gets intent task and, without
// placeholders, prefetch on intent (core 10.3). An action that replaces
// the screen, such as a form's template choice, keeps intent replace.
func (r *Router) taskIntents(cfg *v1.Config, b *Built) {
	if b.Page == nil {
		return
	}
	for i := range b.Page.Actions {
		a := &b.Page.Actions[i]
		if a.Kind != halyard.KindOpen || a.To == "" || a.Region != "" {
			continue
		}
		t, err := ParseTarget(a.To)
		if err != nil {
			continue
		}
		route, _, ok := r.match(cfg, t)
		if !ok || !route.Task {
			continue
		}
		if a.Intent != "replace" {
			a.Intent = "task"
		}
		if a.Prefetch == "" && !strings.Contains(a.To, "{") {
			a.Prefetch = halyard.PrefetchIntent
		}
	}
}

// maxLive is how many subscriptions rela accepts on one stream (16, as on
// PUT /api/v1/_events/{conn}/subscriptions). A page that would watch more
// keeps the first; they are ordered by importance where it matters.
const maxLive = 16

// trimLive returns what a page may watch: nothing for a page of the past,
// which never changes, and at most maxLive subscriptions.
func trimLive(subs []uihost.LiveSub, past bool) []uihost.LiveSub {
	if past {
		return nil
	}
	if len(subs) > maxLive {
		return subs[:maxLive]
	}
	return subs
}

// Submit performs s against b, which was just built for the same user from
// the path s names. An action not on b's page is refused with
// unknown_action.
func Submit(ctx context.Context, b Built, s *halyard.Submit) (*halyard.Outcome, error) {
	a, refusal := server.Check(b.Page, s)
	if refusal != nil {
		return Refused(*refusal), nil
	}
	if b.Submit == nil {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
			Detail: T(ctx, "This action is not available.")}), nil
	}
	return b.Submit(ctx, a, s)
}
