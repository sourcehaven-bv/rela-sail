package pages

import (
	"context"
	"net/http"
	"net/url"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// assignValues is rela's resolved assign block of a list: the create
// prefill of quick entry.
type assignValues struct {
	EntityType string                     `json:"entity_type"`
	Properties map[string]any             `json:"properties"`
	Relations  map[string]relationsUpdate `json:"relations"`
}

// buildQuick is quick entry: the `quick_entry.form` create form, prefilled
// with the assign defaults of `quick_entry.list`. A save opens a fresh
// form, as the SPA does on the web.
func buildQuick(ctx context.Context, in Input) (Built, error) {
	if in.Config == nil || in.Config.App.QuickEntry == nil {
		return Built{}, server.ErrNotFound
	}
	qe := in.Config.App.QuickEntry
	d, ok := configForm(in.Config, qe.Form)
	if !ok || d.edit {
		return Built{}, server.ErrNotFound
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	prefill := map[string]any{}
	if qe.List != "" {
		var a assignValues
		path := source.PathWith(apiV1+"_assign", url.Values{"list": {qe.List}})
		if err := in.API.Do(ctx, http.MethodGet, path, nil, &a); err == nil {
			for k, v := range a.Properties {
				prefill[inProp+k] = v
			}
			for rel, u := range a.Relations {
				peers := u.Add
				if u.Data != nil {
					peers = *u.Data
				}
				if len(peers) > 0 {
					t := relTarget{Type: peers[0].Type, ID: peers[0].ID}
					prefill[inRel+rel] = relValue(t)
					prefill[inRelAdd+rel] = relValue(t)
				}
			}
		}
	}
	d.title, d.renews = T(ctx, "Quick entry"), true
	b, err := buildFormDef(ctx, in, schema, d, "", prefill)
	if err != nil {
		return Built{}, err
	}
	inner := b.Submit
	b.Submit = func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		o, err := inner(ctx, a, s)
		if o != nil && o.Outcome == "stored" && o.Focus != "" {
			o.Warnings = append(o.Warnings, halyard.Problem{Code: "info", Detail: T(ctx, "Saved.")})
			o.To, o.Intent, o.Dismiss = inSpace(in.Target.Space, "/quick"), "replace", false
		}
		return o, err
	}
	return b, nil
}
