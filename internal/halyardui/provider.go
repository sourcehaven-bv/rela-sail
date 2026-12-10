package halyardui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

// provider is the Halyard provider of the UI. Each operation reads the
// configuration once and builds pages through the router, which reads rela
// only through Host.API with the operation's context.
type provider struct {
	state  func() uihost.Snapshot
	router *pages.Router
	live   liveBridge
	// principal keys the principal of a request's context; tokens the
	// pages hand out (uploads, proposals, drafts) are bound to it. Nil:
	// every caller shares one key.
	principal func(context.Context) (string, error)
}

// withPrincipal puts the principal key of ctx on ctx for the pages.
func (p *provider) withPrincipal(ctx context.Context) context.Context {
	if p.principal == nil {
		return ctx
	}
	key, err := p.principal(ctx)
	if err != nil {
		return ctx
	}
	return pages.WithPrincipal(ctx, key)
}

// AuthorizeUpload runs before the upload body is read (core 11.1). rela's
// /api/ edge has already bound the identity; this refuses a request
// without a principal key and one over the staging limits.
func (p *provider) AuthorizeUpload(ctx context.Context, r *http.Request) error {
	if p.principal == nil {
		return server.ErrForbidden
	}
	if _, err := p.principal(ctx); err != nil {
		return server.ErrForbidden
	}
	return pages.AuthorizeUpload(p.withPrincipal(ctx), r.ContentLength)
}

// Upload takes a file for a file input (core 11.1); see [pages.Upload].
func (p *provider) Upload(ctx context.Context, name, contentType string, body io.Reader, size int64) (string, error) {
	if p.principal == nil {
		return "", server.ErrForbidden
	}
	if _, err := p.principal(ctx); err != nil {
		return "", server.ErrForbidden
	}
	return pages.Upload(p.withPrincipal(ctx), name, contentType, body, size)
}

func newProvider(state func() uihost.Snapshot, router *pages.Router, live liveBridge) (*provider, error) {
	if state == nil || router == nil || live.watch == nil || live.hub == nil {
		return nil, errors.New("halyardui: provider needs state, router, watch and hub")
	}
	return &provider{state: state, router: router, live: live}, nil
}

func (p *provider) config(ctx context.Context) (*v1.Config, error) {
	snap := p.state()
	if snap.APIConfig == nil {
		return &v1.Config{}, nil
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/_config", http.NoBody)
	if err != nil {
		return nil, err
	}
	cfg := snap.APIConfig(r)
	return &cfg, nil
}

// fallbackLabels are the code fallbacks' labels in the interface language
// of the request on ctx. The binding runs the fallback on the request's
// context, which the page builders' language does not reach, so it is
// resolved here the same way. Without a config the labels are English.
func (p *provider) fallbackLabels(ctx context.Context) vocab.Labels {
	cfg, err := p.config(ctx)
	if err != nil {
		return vocab.English
	}
	return pages.FallbackLabels(pages.WithConfigLang(ctx, cfg))
}

// hostLang is the interface language of a request for the web client's
// HTML page, resolved as for the shell: app.language, else the
// Accept-Language among app.languages.
func (p *provider) hostLang(r *http.Request) string {
	cfg, err := p.config(r.Context())
	if err != nil {
		return ""
	}
	return string(pages.ResolveLang(cfg, r.Header.Get("Accept-Language")))
}

func (p *provider) Shell(ctx context.Context) (*halyard.Shell, error) {
	ctx = p.withPrincipal(ctx)
	cfg, err := p.config(ctx)
	if err != nil {
		return nil, err
	}
	return p.router.Shell(ctx, cfg), nil
}

// Page builds the page at path. On a stream it answers from the live slot
// after the first build, because the stream's own context is too old to
// read rela again; the live bridge builds with fresh round contexts.
func (p *provider) Page(ctx context.Context, path string, caps manifest.Caps) (*halyard.Page, error) {
	s := slotFrom(ctx)
	if s != nil {
		if page, ok, err := s.next(); ok {
			return page, err
		}
	}
	built, err := p.build(ctx, path, caps)
	if err != nil {
		return nil, err
	}
	if s != nil {
		s.start(caps, built.Live, built.Page)
	}
	return built.Page, nil
}

func (p *provider) build(ctx context.Context, path string, caps manifest.Caps) (pages.Built, error) {
	ctx = p.withPrincipal(ctx)
	t, err := pages.ParseTarget(path)
	if err != nil {
		return pages.Built{}, err
	}
	cfg, err := p.config(ctx)
	if err != nil {
		return pages.Built{}, err
	}
	ctx = pages.WithConfigLang(ctx, cfg)
	built, err := p.router.Build(ctx, cfg, t)
	if err != nil {
		return pages.Built{}, err
	}
	pages.SetSide(built.Page, t)
	if err := finish(built.Page, path, caps); err != nil {
		return pages.Built{}, err
	}
	return built, nil
}

// finish restricts page to caps and stamps the version, path and position.
// The position is a hash of the rest of the page, so an unchanged page
// keeps its position across builds.
func finish(page *halyard.Page, path string, caps manifest.Caps) error {
	restrict(page, caps)
	page.Halyard, page.Path, page.Position = halyard.Version, path, ""
	b, err := json.Marshal(page)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	page.Position = "p" + hex.EncodeToString(sum[:12])
	return nil
}

// Submit builds the page the submit was made on for the same user and
// performs it there. A page that is gone refuses with a gone frame.
func (p *provider) Submit(ctx context.Context, s *halyard.Submit, caps manifest.Caps) (*halyard.Outcome, error) {
	ctx = p.withPrincipal(ctx)
	t, err := pages.ParseTarget(s.Path)
	if err != nil {
		return gone(s.Subject, err), nil
	}
	cfg, err := p.config(ctx)
	if err != nil {
		return nil, err
	}
	ctx = pages.WithConfigLang(ctx, cfg)
	built, err := p.router.Build(ctx, cfg, t)
	if errors.Is(err, server.ErrNotFound) || errors.Is(err, server.ErrForbidden) {
		return gone(s.Subject, err), nil
	}
	if err != nil {
		return nil, err
	}
	if err := finish(built.Page, s.Path, caps); err != nil {
		return nil, err
	}
	return pages.Submit(ctx, built, s)
}

func gone(subject string, err error) *halyard.Outcome {
	prob := halyard.Problem{Code: halyard.CodeNotFound, Detail: "No such page."}
	if errors.Is(err, server.ErrForbidden) {
		prob = halyard.Problem{Code: halyard.CodeForbidden, Detail: "You do not have access to this page."}
	}
	out := pages.Refused(halyard.Problem{Code: prob.Code, Subject: subject, Detail: prob.Detail})
	out.Frame = &halyard.Frame{Gone: &prob}
	return out
}

// errNoSlot is the error of Topics for a stream without a built slot.
var errNoSlot = errors.New("halyardui: Topics without a built stream slot")

// Topics starts the live bridge for the stream in ctx and returns the
// stream's own topic. It waits for the first round, which picks up a write
// made since the first build; the binding checks the slot again once it
// subscribed. A page with nothing live is [server.ErrStatic], so the
// stream ends. A refused or failed watch fails the stream. An anonymous
// caller is live like a named one: Host.Watch accepts every caller that
// rela's own event stream accepts.
func (p *provider) Topics(ctx context.Context, path string) ([]string, error) {
	s := slotFrom(ctx)
	if s == nil {
		return nil, errNoSlot
	}
	subs, caps, ok := s.watchArgs()
	if !ok {
		return nil, errNoSlot
	}
	if len(subs) == 0 {
		return nil, server.ErrStatic
	}
	started := make(chan error, 1)
	// A round context comes from the watch, not the request, so it carries
	// the stream's Accept-Language over to keep every frame in one language.
	accept := pages.AcceptLanguage(ctx)
	build := func(rctx context.Context) (pages.Built, error) {
		return p.build(pages.WithAcceptLanguage(rctx, accept), path, caps)
	}
	go p.live.run(ctx, s, subs, build, started)
	select {
	case err := <-started:
		if errors.Is(err, uihost.ErrWatchRefused) {
			return nil, server.ErrStatic
		}
		if err != nil {
			return nil, err
		}
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return []string{s.topic}, nil
}
