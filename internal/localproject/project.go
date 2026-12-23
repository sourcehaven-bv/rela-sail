// Package localproject opens Sail through rela's desktop backend. Its handler
// is for in-process calls only, never a listening HTTP server.
package localproject

import (
	"context"
	"errors"
	"net/http"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

type Project struct {
	http.Handler
	project *relaapp.LocalProject
}

func (p *Project) Close() error { return p.project.Close() }

func Open(ctx context.Context, path string) (*Project, error) {
	if err := relaapp.PrepareProcess(); err != nil {
		return nil, err
	}
	p, err := relaapp.OpenLocal(ctx, localbackend.Opener{}, path)
	if err != nil {
		return nil, err
	}
	if p.NeedsSetup() {
		return nil, errors.Join(errors.New("set up app.yaml before opening this project"), p.Close())
	}
	if err = p.Start(ctx); err != nil {
		return nil, errors.Join(err, p.Close())
	}
	handler, err := p.Handler(halyardui.Builder())
	if err != nil {
		return nil, errors.Join(err, p.Close())
	}
	return &Project{Handler: handler, project: p}, nil
}
