package sailconf

import (
	"encoding/hex"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
	"github.com/vloothuis-lieuwes/halyard/go"
)

// Area describes a live page, a destination for a selection, or a group instance.
type Area struct {
	ID           string            `yaml:"id"`
	Use          string            `yaml:"use"`
	Label        string            `yaml:"label"`
	View         string            `yaml:"view"`
	Entity       string            `yaml:"entity"`
	Select       string            `yaml:"select"`
	Span         map[string]int64  `yaml:"span"`
	Presentation map[string]string `yaml:"presentation"`
}

// RegionID encodes the whole qualified name. Punctuation never aliases a separator.
func RegionID(name string) string { return "area-" + hex.EncodeToString([]byte(name)) }

type PlacedArea struct {
	Area
	Name, Target, Path string
}

func (c *Config) Areas(id string) []PlacedArea {
	var out []PlacedArea
	for i, a := range c.Screens[id].Layout {
		path := fmt.Sprintf("screens.%s.layout[%d]", id, i)
		if a.Use == "" {
			out = append(out, PlacedArea{a, a.ID, a.Select, path})
			continue
		}
		for j, child := range c.Groups[a.Use] {
			target := child.Select
			if target != "" && !strings.Contains(target, ".") {
				target = a.ID + "." + target
			}
			out = append(out, PlacedArea{child, a.ID + "." + child.ID, target, fmt.Sprintf("%s (%s[%d])", path, "groups."+a.Use, j)})
		}
	}
	return out
}

var areaName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,62}$`)
var areaKeys = []string{"id", "use", "label", "view", "entity", "select", "span", "presentation"}
var sizes = []string{"slim", "compact", "medium", "expanded", "wide"}

func (c *Config) checkAreas(at string, areas []Area, raw any, cfg *uiconf.Config, group bool) []string {
	errs := uiconf.UnknownKeysInList(at, raw, areaKeys)
	if len(areas) == 0 || len(areas) > halyard.MaxRegions-2 {
		return append(errs, at+": expected 1 to 30 entries")
	}
	names := map[string]bool{}
	for i, a := range areas {
		p := fmt.Sprintf("%s[%d]", at, i)
		if !areaName.MatchString(a.ID) || names[a.ID] {
			errs = append(errs, p+".id: invalid or duplicate area "+a.ID)
		}
		names[a.ID] = true
		for k, v := range a.Span {
			if !slices.Contains(sizes, k) || v < 1 || v > 12 {
				errs = append(errs, p+".span."+k+": expected a size class and 1 to 12 units")
			}
		}
		for k, v := range a.Presentation {
			if !slices.Contains(sizes, k) || (v != "inline" && v != "drill") {
				errs = append(errs, p+".presentation."+k+": expected inline or drill for a size class")
			}
		}
		if a.Use != "" {
			if group || len(c.Groups[a.Use]) == 0 || a.Entity+a.View+a.Select != "" || a.Presentation != nil {
				errs = append(errs, p+".use: expected a group instance without a view or destination")
			}
			continue
		}
		if a.View == "" {
			if a.Entity == "" || a.Select != "" {
				errs = append(errs, p+".entity: empty areas need a destination entity type")
			}
			continue
		}
		kind, key, _ := strings.Cut(a.View, ":")
		var ok bool
		switch kind {
		case "list", "kanban", "dashboard", "gantt", "calendar", "grid", "sankey", "document":
			_, ok = cfg.ViewEntityType(kind, key)
		case "form":
			_, ok = cfg.FormEntityType(key)
		case "screen":
			sc, found := c.Screens[key]
			ok = found && sc.Layout == nil && sc.For == "" && sc.Replaces == ""
		}
		if !ok {
			errs = append(errs, p+".view: unknown or nested view "+a.View)
		}
	}
	return errs
}

func (c *Config) validateLayouts(raw map[string]any, cfg *uiconf.Config) []string {
	var errs []string
	for _, id := range slices.Sorted(maps.Keys(c.Groups)) {
		if !areaName.MatchString(id) {
			errs = append(errs, "groups."+id+": invalid group name")
		}
		errs = append(errs, c.checkAreas("groups."+id, c.Groups[id], asMap(raw["groups"])[id], cfg, true)...)
	}
	for _, id := range slices.Sorted(maps.Keys(c.Screens)) {
		sc := c.Screens[id]
		if sc.Layout == nil {
			continue
		}
		path := "screens." + id + ".layout"
		m := asMap(asMap(raw["screens"])[id])
		for _, key := range []string{"show", "tabs", "for", "replaces", "open"} {
			if _, ok := m[key]; ok {
				errs = append(errs, path+": incompatible with "+key)
			}
		}
		errs = append(errs, c.checkAreas(path, sc.Layout, m["layout"], cfg, false)...)
		all := c.Areas(id)
		if len(all) > halyard.MaxRegions-2 {
			errs = append(errs, path+": more than 30 expanded areas")
		}
		names := map[string]PlacedArea{}
		for _, a := range all {
			names[a.Name] = a
		}
		for _, a := range all {
			if a.Target == "" {
				continue
			}
			dest, ok := names[a.Target]
			if !ok || dest.Entity == "" || dest.Name == a.Name {
				errs = append(errs, a.Path+".select: expected another entity area, got "+a.Target)
				continue
			}
			kind, key, _ := strings.Cut(a.View, ":")
			if typ, ok := cfg.ViewEntityType(kind, key); ok && typ != "" && typ != dest.Entity {
				errs = append(errs, a.Path+".select: destination must accept "+typ)
			}
		}
	}
	return errs
}
