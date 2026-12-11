package pages

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// The typed reads and writes of the nav pages. Each builds its path from
// parsed parts with url.PathEscape and sends it through [API.Do], so every
// call runs as the user and passes rela's ACL.

// apiPath is the /api/v1 path of the escaped segments, with q.
func apiPath(q url.Values, segs ...string) string {
	p := "/api/v1"
	var pSb20 strings.Builder
	for _, s := range segs {
		pSb20.WriteString("/" + url.PathEscape(s))
	}
	p += pSb20.String()
	return source.PathWith(p, q)
}

// spaceQuery is the query that selects space; empty for none.
func spaceQuery(space string) url.Values {
	if space == "" {
		return nil
	}
	return url.Values{"space": {space}}
}

func getJSON[T any](ctx context.Context, api API, path string) (*T, error) {
	var out T
	if err := api.Do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// sidebarPath is the GET path of the sidebar of space.
func sidebarPath(space string) string { return apiPath(spaceQuery(space), "_sidebar") }

// navStatusPath is the GET path of the sidebar badges of space.
func navStatusPath(space string) string { return apiPath(spaceQuery(space), "_nav_status") }

// navItemsPath is the GET path of the generated sidebar entries of space.
func navItemsPath(space string) string { return apiPath(spaceQuery(space), "_nav_items") }

// inboxSummaryPath is the GET path of the inbox counts; a live path.
const inboxSummaryPath = "/api/v1/_inbox/summary"

// meResponse is the part of GET /_me the side page shows.
type meResponse struct {
	User string `json:"user"`
	// CanConfigure reports that the user may change the configuration.
	CanConfigure bool   `json:"can_configure,omitempty"`
	Email        string `json:"email,omitempty"`
	Person       *struct {
		Type  string `json:"type"`
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"person,omitempty"`
	Links struct {
		SignOut   string `json:"sign_out,omitempty"`
		Account   string `json:"account,omitempty"`
		SwitchOrg string `json:"switch_org,omitempty"`
		Admin     string `json:"admin,omitempty"`
	} `json:"links"`
	CanRemoteSync   bool `json:"can_remote_sync"`
	CanEditSettings bool `json:"can_edit_settings"`
}

// gitStatus is GET /_git/status.
type gitStatus struct {
	Available    bool   `json:"available"`
	Branch       string `json:"branch,omitempty"`
	LocalChanges int    `json:"local_changes"`
	RemoteAhead  int    `json:"remote_ahead"`
	Syncing      bool   `json:"syncing"`
	Conflict     bool   `json:"conflict"`
	CanSync      bool   `json:"can_sync,omitempty"`
}

// nextAction is GET /_next_action.
type nextAction struct {
	Suggestion *struct {
		Source   string `json:"source"`
		Band     string `json:"band"`
		EntityID string `json:"entity_id,omitempty"`
		Message  string `json:"message"`
	} `json:"suggestion"`
}

// searchPath is the GET path of a free-text search.
func searchPath(q, typ, world string, limit, page int) string {
	v := url.Values{"q": {q}, "limit": {strconv.Itoa(limit)}}
	if typ != "" {
		v.Set("type", typ)
	}
	if world != "" {
		v.Set("world", world)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	return apiPath(v, "_search")
}

// entityRef is the type and id of an entity in a write body.
type actionRun struct {
	EntityID   string `json:"entity_id,omitempty"`
	EntityType string `json:"entity_type,omitempty"`
}

// actionResult is the part of a POST /_action answer a page uses.
type actionResult struct {
	Redirect string `json:"redirect,omitempty"`
	Message  string `json:"message,omitempty"`
}

// patchBody is the body of PATCH /{plural}/{id} for one property with its
// token.
type patchBody struct {
	Properties    map[string]any    `json:"properties"`
	Preconditions *v1.Preconditions `json:"preconditions,omitempty"`
}

func patchOf(props map[string]any, tokens map[string]string) patchBody {
	b := patchBody{Properties: props}
	if len(tokens) > 0 {
		b.Preconditions = &v1.Preconditions{Properties: tokens}
	}
	return b
}
