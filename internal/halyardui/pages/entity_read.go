package pages

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// apiV1 is the prefix of every rela API path the entity pages read.
const apiV1 = "/api/v1/"

// readQuery is the query of a read: the world and the read instant.
func readQuery(rd source.Read) url.Values {
	q := url.Values{}
	if rd.World != "" {
		q.Set("world", rd.World)
	}
	if rd.AsOf != "" {
		q.Set("as_of", rd.AsOf)
	}
	return q
}

// viewPath is the GET path of the entity view of type typ and address id.
func entityViewPath(typ, id string, rd source.Read) string {
	return source.PathWith(apiV1+"_views/"+url.PathEscape(typ)+"/"+url.PathEscape(id), readQuery(rd))
}

// presencePath is the GET path of the viewers of an entity. It takes no
// as_of: presence is about now.
func presencePath(plural, id string) string {
	return apiV1 + url.PathEscape(plural) + "/" + url.PathEscape(id) + "/_presence"
}

func commentsPath(typ, id string) string {
	return apiV1 + "_comments/" + url.PathEscape(typ) + "/" + url.PathEscape(id)
}

// readView reads the entity view: the entry with its edit state and the
// configured sections.
func readView(ctx context.Context, api API, typ, id string, rd source.Read) (*v1.ViewResponse, error) {
	var out v1.ViewResponse
	if err := api.Do(ctx, http.MethodGet, entityViewPath(typ, id, rd), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// readPresence reads who else has the entity open. A refusal or failure
// gives no viewers: presence is a hint, never a reason to fail the page.
func readPresence(ctx context.Context, api API, plural, id string) v1.PresenceResponse {
	var out v1.PresenceResponse
	if err := api.Do(ctx, http.MethodGet, presencePath(plural, id), nil, &out); err != nil {
		return v1.PresenceResponse{}
	}
	return out
}

// command is one configured command rela offers for a page.
type command struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Confirm string `json:"confirm,omitempty"`
	Context string `json:"context"`
}

// readCommands reads the commands rela offers on an entity page of typ.
// A refusal gives none.
func readCommands(ctx context.Context, api API, typ string) []command {
	q := url.Values{"page_type": {"entity"}, "entity_type": {typ}}
	var out []command
	if err := api.Do(ctx, http.MethodGet, source.PathWith(apiV1+"_commands", q), nil, &out); err != nil {
		return nil
	}
	return out
}

// transform is one registered export format.
type transform struct {
	Name     string `json:"name"`
	Produces string `json:"produces"`
}

// readTransforms reads the export formats. A refusal gives none.
func readTransforms(ctx context.Context, api API) []transform {
	var out []transform
	if err := api.Do(ctx, http.MethodGet, apiV1+"_transforms", nil, &out); err != nil {
		return nil
	}
	return out
}

// position is the place of an entity in a list scope.
type position struct {
	Prev    *positionRef `json:"prev"`
	Next    *positionRef `json:"next"`
	Current int          `json:"current"`
	Total   int          `json:"total"`
}

type positionRef struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Address string `json:"address,omitempty"`
}

// scopeDescriptor is rela's description of a list scope for /_position.
type scopeDescriptor struct {
	ScopePage  string `json:"scope_page,omitempty"`
	ScopeTab   string `json:"scope_tab,omitempty"`
	Anchor     string `json:"anchor,omitempty"`
	Source     string `json:"source"`
	Type       string `json:"type,omitempty"`
	Sort       string `json:"sort,omitempty"`
	Q          string `json:"q,omitempty"`
	QueryScope string `json:"query_scope,omitempty"`
	ListID     string `json:"list_id,omitempty"`
	// Filters are the list's static filters as filter[...] params.
	Filters map[string]string `json:"filters,omitempty"`
	Pile    string            `json:"pile,omitempty"`
}

// readPosition reads the position of id in scope. Any refusal gives nil:
// the page then shows no prev and next.
func readPosition(ctx context.Context, api API, id string, scope scopeDescriptor, world string) *position {
	b, err := json.Marshal(scope)
	if err != nil {
		return nil
	}
	q := url.Values{"id": {id}, "scope": {string(b)}}
	if world != "" {
		q.Set("world", world)
	}
	var out position
	if err := api.Do(ctx, http.MethodGet, source.PathWith(apiV1+"_position", q), nil, &out); err != nil {
		return nil
	}
	return &out
}

// optional reports whether err is an answer rela gives for a feature that
// is off or a read the user may not make: the caller then shows nothing.
func optional(err error) bool {
	p := source.AsAPIError(err)
	return p != nil && (p.Status == http.StatusNotFound || p.Status == http.StatusForbidden ||
		p.Status == http.StatusNotImplemented || p.Status == http.StatusBadRequest)
}

// errNoPlural is the error of an entity type without a plural.
var errNoPlural = errors.New("pages: entity type has no plural")
