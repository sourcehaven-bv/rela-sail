package pages

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"strconv"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// ShellSide is the side page of screens whose page names none (core 10.2).
// The Halyard binding removes it for a client without side@1, which uses
// the shell `nav`; so `nav` keeps one entry per configured view.
const ShellSide = "/_side"

// paletteHits is the number of items the command palette shows (core 10.5).
const paletteHits = 20

// Shell is the shell of the UI: the app name, the interface language and
// one navigation entry per configured view, grouped by lens. A nil cfg gives an empty navigation.
// With spaces configured, home and navigation are in the first space, so
// that the first screen already carries the `/s/<space>/` prefix.
func Shell(ctx context.Context, cfg *v1.Config) *halyard.Shell {
	ctx = WithConfigLang(ctx, cfg)
	// Lang is the language of the mapper's own text, so the client's own
	// text (Cancel, Close) matches it (core 10). TimeZone is app.time_zone;
	// without it the client uses the device's.
	s := &halyard.Shell{Halyard: halyard.Version, Title: "rela", Home: "/dashboard", Nav: []halyard.NavItem{},
		Regions: sidebar(ShellSide), Lang: string(langOf(ctx))}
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
	s.Nav = append(s.Nav, halyard.NavItem{Label: T(ctx, "Dashboard"), Path: "/dashboard", Key: "d"})
	s.Nav = append(s.Nav, navOf(T(ctx, "Lists"), "list", cfg.Lists)...)
	s.Nav = append(s.Nav, navOf(T(ctx, "Boards"), "kanban", cfg.Kanbans)...)
	s.Nav = append(s.Nav, navOf(T(ctx, "Timelines"), "gantt", cfg.Gantts)...)
	s.Nav = append(s.Nav, navOf(T(ctx, "Calendars"), "calendar", cfg.Calendars)...)
	s.Nav = append(s.Nav, navOf(T(ctx, "Grids"), "grid", cfg.Grids)...)
	s.Nav = append(s.Nav, navOf(T(ctx, "Flows"), "sankey", cfg.Sankeys)...)
	s.Nav = append(s.Nav, navOf(T(ctx, "Dashboards"), "dashboard", cfg.Dashboards)...)
	s.Nav = append(s.Nav, navOf(T(ctx, "Documents"), "document", cfg.Documents)...)
	s.Nav = append(s.Nav, navOf(T(ctx, "Pages"), "p", cfg.Pages)...)
	s.Nav = append(s.Nav, halyard.NavItem{Label: T(ctx, "Search"), Path: "/search", Key: "s"})
	s.Nav = append(s.Nav, halyard.NavItem{Label: T(ctx, "Analysis"), Path: "/analyze", Key: "a"})
	if len(cfg.Channels) > 0 {
		s.Nav = append(s.Nav, halyard.NavItem{Label: T(ctx, "Inbox"), Path: "/inbox", Key: "i"})
	}
	navigation := cfg.Navigation
	if len(cfg.Spaces) > 0 {
		navigation = cfg.Spaces[0].Navigation
	}
	numberNav(s.Nav, navigation)
	markNav(s.Nav, navigation)
	for i := range s.Nav {
		s.Nav[i].Path = inSpace(space, s.Nav[i].Path)
	}
	// The command palette finds items through the search page (core 10.5).
	s.Search = queryWith(inSpace(space, "/search"), url.Values{"limit": {strconv.Itoa(paletteHits)}})
	return s
}

// numberNav gives the first nine top-level destinations of the sidebar
// navigation the keys 1 to 9, in sidebar order, on the nav entries with
// the same path (core 10.4). Dashboard, Search, Analysis and Inbox have
// the letters of the SPA's g-sequences: d, s, a and i.
func numberNav(nav []halyard.NavItem, navigation []uiconf.NavigationEntry) {
	next := '1'
	for _, e := range navigation {
		path := navEntryPath(e)
		if path == "" || next > '9' {
			continue
		}
		for i := range nav {
			if nav[i].Path == path && nav[i].Key == "" {
				nav[i].Key = string(next)
				next++
				break
			}
		}
	}
}

// markNav carries the sidebar navigation's `open: flyout` and `weight:
// main` to the nav entries with the same path: a flyout entry opens in the
// flyout region (core 10.2.3), a main entry stays in reach on a small
// screen (core 10). It is for a client that draws no sidebar region; the
// side page marks its own entries. Pile and settings entries have no nav
// entry, so they are main on the side page only.
func markNav(nav []halyard.NavItem, navigation []uiconf.NavigationEntry) {
	set := func(e uiconf.NavigationEntry) {
		path := navEntryPath(e)
		if path == "" {
			return
		}
		for i := range nav {
			if nav[i].Path != path {
				continue
			}
			switch {
			case e.Open == uiconf.NavOpenFlyout:
				nav[i].Region, nav[i].Weight = PeekRegion, ""
			case e.Weight == uiconf.NavWeightMain && nav[i].Region == "":
				nav[i].Weight = "main"
			}
			return
		}
	}
	for _, e := range navigation {
		set(e)
		for _, c := range e.Items {
			set(c)
		}
	}
}

// navEntryPath is the Halyard path of a sidebar navigation destination
// that the shell nav also lists, or empty for any other entry.
func navEntryPath(e uiconf.NavigationEntry) string {
	switch {
	case e.List != "":
		return EntryPath("list", e.List)
	case e.Kanban != "":
		return EntryPath("kanban", e.Kanban)
	case e.Gantt != "":
		return EntryPath("gantt", e.Gantt)
	case e.Calendar != "":
		return EntryPath("calendar", e.Calendar)
	case e.Grid != "":
		return EntryPath("grid", e.Grid)
	case e.Sankey != "":
		return EntryPath("sankey", e.Sankey)
	case e.Document != "":
		return EntryPath("document", e.Document)
	case e.Page != "":
		return EntryPath("p", e.Page)
	case e.Dashboard.IsSet() && !e.Dashboard.IsDefault():
		return EntryPath("dashboard", string(e.Dashboard))
	case e.Dashboard.IsDefault():
		return "/dashboard"
	case e.Search:
		return "/search"
	case e.Analysis:
		return "/analyze"
	}
	return ""
}

func navOf[T any](group, prefix string, m map[string]T) []halyard.NavItem {
	out := make([]halyard.NavItem, 0, len(m))
	for _, id := range slices.Sorted(maps.Keys(m)) {
		title, _ := titled(m, id)
		out = append(out, halyard.NavItem{Label: title, Path: EntryPath(prefix, id), Group: group})
	}
	return out
}

// EntryPath is the Halyard path of config entry id under prefix.
func EntryPath(prefix, id string) string {
	return "/" + prefix + "/" + url.PathEscape(id)
}
