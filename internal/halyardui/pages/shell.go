package pages

import (
	"context"
	"net/url"
	"strconv"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// paletteHits is the number of items the command palette shows (core 10.5).
const paletteHits = 20

// Shell is the shell of the UI: the app name, the interface language, the
// menu and the flyout region. The menu is the side page (core 10.6), of
// the first space when spaces are configured; a page in another space
// names its own. With spaces configured, home is in the first space, so
// that the first screen already carries the `/s/<space>/` prefix.
func Shell(ctx context.Context, cfg *v1.Config) *halyard.Shell {
	ctx = WithConfigLang(ctx, cfg)
	// Lang is the language of the mapper's own text, so the client's own
	// text (Cancel, Close) matches it (core 10). TimeZone is app.time_zone;
	// without it the client uses the device's.
	s := &halyard.Shell{Halyard: halyard.Version, Title: "rela", Home: "/dashboard", Menu: sidePath(Target{}),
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
	// The command palette finds items through the search page (core 10.5).
	s.Search = queryWith(inSpace(space, "/search"), url.Values{"limit": {strconv.Itoa(paletteHits)}})
	return s
}

// EntryPath is the Halyard path of config entry id under prefix.
func EntryPath(prefix, id string) string {
	return "/" + prefix + "/" + url.PathEscape(id)
}
