// Package localproject opens Sail through rela's desktop backend. Its handler
// is for in-process calls only, never a listening HTTP server.
package localproject

import (
	"bytes"
	"context"
	"errors"
	"net/http"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"
	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
)

type Project struct {
	http.Handler
	project *relaapp.LocalProject
	Preview *relaapp.Preview
}

func (p *Project) Close() error {
	return p.project.Close()
}

func Open(ctx context.Context, path string) (*Project, error) { return open(ctx, path, false, nil) }
func OpenPreview(ctx context.Context, path string) (*Project, error) {
	return open(ctx, path, true, nil)
}

// OpenConfirmed keeps a native prompt tied to the inspected configuration.
// The backend also checks the preview metadata and app on the private copy.
func OpenConfirmed(ctx context.Context, path string, expected relaapp.ProjectInfo) (*Project, error) {
	return open(ctx, path, expected.Preview != nil, &expected)
}

func open(ctx context.Context, path string, previewOnly bool, expected *relaapp.ProjectInfo) (result *Project, err error) {
	return openWith(ctx, path, previewOnly, expected, localbackend.Opener{}, false)
}

// OpenShared opens a participant with an immutable grant and no background jobs.
func OpenShared(ctx context.Context, path string, expected relaapp.ProjectInfo, role localbackend.SharedOpener) (*Project, error) {
	if expected.Preview != nil {
		return nil, errors.New("cannot share previews")
	}
	p, err := openWith(ctx, path, false, &expected, role, true)
	if err == nil && role == localbackend.SharedViewer {
		h := p.Handler
		p.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.ServeHTTP(w, r.WithContext(pages.WithViewer(r.Context())))
		})
	}
	return p, err
}

func openWith(ctx context.Context, path string, previewOnly bool, expected *relaapp.ProjectInfo, opener relaapp.Opener, shared bool) (result *Project, err error) {
	info, err := sailversion.Inspect(ctx, path)
	if err != nil {
		return nil, err
	}
	if expected != nil && (!bytes.Equal(info.App, expected.App) ||
		(info.Preview != nil) != (expected.Preview != nil) ||
		info.Preview != nil && *info.Preview != *expected.Preview) {
		return nil, errors.New("project configuration changed while opening")
	}
	if previewOnly && info.Preview == nil {
		return nil, errors.New("expected a preview document")
	}
	var opts []relaapp.LocalOption
	if info.Preview != nil {
		opts = append(opts, relaapp.WithPreview(info))
	}
	if err = relaapp.PrepareProcess(); err != nil {
		return nil, err
	}
	p, err := relaapp.OpenLocal(ctx, opener, path, opts...)
	if err != nil {
		return nil, err
	}
	if p.NeedsSetup() {
		return nil, errors.Join(errors.New("set up app.yaml before opening this project"), p.Close())
	}
	if info.Preview == nil && !shared {
		if err = p.Start(ctx); err != nil {
			return nil, errors.Join(err, p.Close())
		}
	}
	handler, err := p.Handler(halyardui.ProjectBuilder(func() string {
		if info.Preview != nil || shared {
			return ""
		}
		return path
	}))
	if err != nil {
		return nil, errors.Join(err, p.Close())
	}
	return &Project{Handler: handler, project: p, Preview: info.Preview}, nil
}
