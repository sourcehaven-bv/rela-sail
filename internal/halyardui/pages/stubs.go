package pages

import (
	"context"
	"encoding/json"

	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// Routes is the route table: one route per lens path of the design. The
// lens slices own one route file each (routes_nav.go, routes_entity.go,
// routes_views.go); routes that still draw a stub use [configStub].
func Routes() []Route {
	var r []Route
	r = append(r, navRoutes()...)
	r = append(r, entityRoutes()...)
	r = append(r, viewRoutes()...)
	r = append(r, adminRoutes()...)
	r = append(r, jobRoutes()...)
	return r
}

// titled reports whether id is a key of m and its title, the id when the
// config sets none.
func titled[T any](m map[string]T, id string) (string, bool) {
	v, ok := m[id]
	if !ok {
		return "", false
	}
	var head struct {
		Title string `json:"title"`
		Label string `json:"label"`
	}
	if b, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(b, &head)
	}
	switch {
	case head.Title != "":
		return head.Title, true
	case head.Label != "":
		return head.Label, true
	}
	return id, true
}

// configStub is a route whose config entry must exist; it draws a stub.
func configStub(pattern, lens string, lookup func(*v1.Config, string) (string, bool)) Route {
	return Route{Pattern: pattern, Build: func(_ context.Context, in Input) (Built, error) {
		if in.Config == nil {
			return Built{}, server.ErrNotFound
		}
		title, ok := lookup(in.Config, in.Args["id"])
		if !ok {
			return Built{}, server.ErrNotFound
		}
		return Built{Page: stubPage(in.Lang, title, lens)}, nil
	}}
}

func valueText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}
