package pages

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	halyard "github.com/sourcehaven-bv/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// paletteHits is the number of items the command palette shows (core 10.5).
const paletteHits = 20

// Shell is the shell of the UI: the app name, the interface language, the
// menu and the flyout region. The menu is the side page (core 10.6), of
// the first space when spaces are configured; a page in another space
// names its own. With spaces configured, home is in the first space, so
// that the first screen already carries the `/s/<space>/` prefix. Home is
// the dashboard; [Router.Shell] puts the space's own home there.
func Shell(ctx context.Context, cfg *v1.Config) *halyard.Shell {
	ctx = WithConfigLang(ctx, cfg)
	// Lang is the language of the mapper's own text, so the client's own
	// text (Cancel, Close) matches it (core 10). TimeZone is app.time_zone;
	// without it the client uses the device's.
	s := &halyard.Shell{Halyard: halyard.Version, Title: "rela", Home: "/dashboard", Menu: sidePath(Target{}), CommandPath: sidePath(Target{}),
		Regions: regions(), Lang: string(langOf(ctx))}
	if cfg == nil {
		return s
	}
	s.TimeZone = cfg.App.TimeZone
	if cfg.App.Name != "" {
		s.Title = cfg.App.Name
	}
	space := ""
	if len(cfg.Spaces) > 0 {
		space = cfg.Spaces[0].ID
	}
	s.Home = inSpace(space, s.Home)
	s.Menu = sidePath(Target{Space: space})
	s.CommandPath = s.Menu
	// The command palette finds items through the search page (core 10.5).
	s.Search = queryWith(inSpace(space, "/search"), url.Values{"limit": {strconv.Itoa(paletteHits)}})
	return s
}

// EntryPath is the Halyard path of config entry id under prefix.
func EntryPath(prefix, id string) string {
	return "/" + prefix + "/" + url.PathEscape(id)
}

// Shell is [Shell] with home set to where the user's first space opens.
// rela's sidebar names that home for the user: the space's `home:` entry,
// else the first navigation entry the user can see, else the dashboard.
// It also names the space, which is another one when the user cannot see
// the first. A home this router does not serve, or a failed sidebar read,
// leaves the dashboard, so the shell never fails on it.
func (r *Router) Shell(ctx context.Context, cfg *v1.Config) *halyard.Shell {
	s := Shell(ctx, cfg)
	if cfg == nil || len(cfg.Spaces) == 0 {
		return s
	}
	sb, err := getJSON[v1.SidebarResponse](ctx, r.be, sidebarPath(cfg.Spaces[0].ID))
	if err != nil || sb.Space == "" {
		return s
	}
	space := sb.Space
	home := "/dashboard"
	for _, sp := range sb.Spaces {
		if sp.ID == space && strings.HasPrefix(sp.Home, "/") {
			home = sp.Home
		}
	}
	path := inSpace(space, home)
	if !r.serves(cfg, path) {
		path = inSpace(space, "/dashboard")
	}
	s.Home = path
	s.Menu = sidePath(Target{Space: space})
	s.CommandPath = s.Menu
	s.Search = queryWith(inSpace(space, "/search"), url.Values{"limit": {strconv.Itoa(paletteHits)}})
	return s
}

// serves reports whether path is a valid path that one of r's routes
// builds.
func (r *Router) serves(cfg *v1.Config, path string) bool {
	if !validPath(path) {
		return false
	}
	t, err := ParseTarget(path)
	if err != nil {
		return false
	}
	_, _, ok := r.match(cfg, t)
	return ok
}
