//go:build sqlite

package designer

import (
	"encoding/json"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	h "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"
	"gopkg.in/yaml.v3"
)

// Only project the validated definitions. Never serve a local document or
// expose records, upload endpoints or a write action to a preview client.
func (e *Editor) preview(p *h.Page, key string) (*h.Page, error) {
	form, _ := e.current.result.form(key)
	if form == "" {
		return nil, server.ErrNotFound
	}
	var cfg v1.Config
	var schema v1.Schema
	raw, err := yaml.Marshal(e.current.result.app["forms"])
	if err != nil {
		return nil, err
	}
	if err = yaml.Unmarshal(raw, &cfg.Forms); err != nil {
		return nil, err
	}
	raw, err = json.Marshal(e.current.result.schema)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &schema); err != nil {
		return nil, err
	}
	return pages.PreviewForm(p, &cfg, &schema, form)
}
