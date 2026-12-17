package pages

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	"github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"
)

func areaSpan(s map[string]int64) []halyard.Decoration {
	cols := &vocab.Cols{Slim: s["slim"], Compact: s["compact"], Medium: s["medium"], Expanded: s["expanded"], Wide: s["wide"]}
	if cols.Slim == 0 {
		cols.Slim = 12
	}
	return []halyard.Decoration{{Name: vocab.TypeColspanV1, Props: vocab.ColspanV1{Cols: cols}.Encode()}}
}

func areaGrid(id, parent, start, end string) halyard.Markup {
	return halyard.Markup{ID: id, Parent: parent, Kind: vocab.TypeGridV1, Start: start, End: end, Props: vocab.GridV1{Proportional: true, Cols: &vocab.Cols{Slim: 12}}.Encode()}
}

func areaPath(t Target, screen string, a sailconf.PlacedArea) string {
	if a.View == "" {
		return ""
	}
	kind, key, _ := strings.Cut(a.View, ":")
	q := readQuery(t.Read)
	q.Set("layout_screen", screen)
	q.Set("layout_area", a.Name)
	return queryWith(inSpace(t.Space, EntryPath(kind, key)), q)
}

func buildAreas(ctx context.Context, in Input, id string, sc sailconf.Screen) (Built, error) {
	t := in.Target
	areas := in.Sail.Areas(id)
	if len(areas) == 0 || len(areas) > halyard.MaxRegions-2 {
		return Built{}, server.ErrNotFound
	}
	p := withPanel(&halyard.Page{Title: orStr(sc.Title, id)}, t)
	selected, dest := t.Query.Get("selected"), t.Query.Get("area")
	root := "layout"
	p.Markup = []halyard.Markup{areaGrid(root, "", sailconf.RegionID(areas[0].Name), sailconf.RegionID(areas[len(areas)-1].Name))}
	for _, a := range areas {
		key := sailconf.RegionID(a.Name)
		label := orStr(a.Label, a.ID)
		pres := a.Presentation
		props := vocab.AreaV1{Label: label, Presentation: &vocab.Presentations{Slim: pres["slim"], Compact: pres["compact"], Medium: pres["medium"], Expanded: pres["expanded"], Wide: pres["wide"]}}
		path := areaPath(t, id, a)
		if path != "" {
			p.Actions = append(p.Actions, navAction("visit-"+key, label, key, path))
		}
		if selected != "" && a.Entity != "" && (dest == "" || dest == a.Name) {
			to := queryWith(inSpace(t.Space, entityHref(a.Entity, selected)), readQuery(t.Read))
			props.Initial = "selected-" + key
			p.Actions = append(p.Actions, inRegion(halyard.Action{ID: props.Initial, Kind: halyard.KindOpen, Scope: halyard.Scope{Level: halyard.LevelPage}, Label: label, To: to}, key, "1"))
			selected = ""
		}
		p.Regions = append(p.Regions, halyard.Region{ID: key, Type: vocab.TypeAreaV1, Path: path, Props: props.Encode()})
		p.Blocks = append(p.Blocks, halyard.Block{ID: key, Type: baseline.TypeEntryV1, Label: label, Props: baseline.EntryV1{}.Encode(), Decor: areaSpan(a.Span)})
	}
	if selected != "" {
		return Built{}, server.ErrNotFound
	}
	for _, a := range sc.Layout {
		if a.Use == "" {
			continue
		}
		children := in.Sail.Groups[a.Use]
		if len(children) == 0 {
			return Built{}, server.ErrNotFound
		}
		start := sailconf.RegionID(a.ID + "." + children[0].ID)
		end := sailconf.RegionID(a.ID + "." + children[len(children)-1].ID)
		g := areaGrid("group-"+sailconf.RegionID(a.ID), root, start, end)
		g.Decor = areaSpan(a.Span)
		p.Markup = append(p.Markup, g)
	}
	pageHeader(ctx, p, sc.Header)
	return Built{Page: p}, nil
}

// Only the configured source page can name a destination. Query parameters
// identify the instance. They never supply a region id or a destination URL.
func routeArea(c *sailconf.Config, t Target, p *halyard.Page) {
	screen, name := t.Query.Get("layout_screen"), t.Query.Get("layout_area")
	if screen == "" || name == "" || p == nil || len(t.Segs) != 2 {
		return
	}
	areas := c.Areas(screen)
	i := slices.IndexFunc(areas, func(a sailconf.PlacedArea) bool { return a.Name == name && a.View == strings.Join(t.Segs, ":") })
	if i < 0 {
		return
	}
	j := slices.IndexFunc(areas, func(a sailconf.PlacedArea) bool { return a.Name == areas[i].Target })
	for k := range p.Actions {
		a := &p.Actions[k]
		if a.Kind != halyard.KindOpen {
			continue
		}
		next, err := ParseTarget(a.To)
		if err != nil || next.Space != t.Space {
			continue
		}
		if j >= 0 && len(next.Segs) == 3 && next.Segs[0] == "entity" && next.Segs[1] == areas[j].Entity && a.Region == InspectorRegion {
			a.Region = sailconf.RegionID(areas[j].Name)
		} else if slices.Equal(next.Segs, t.Segs) {
			path, _, _ := strings.Cut(a.To, "?")
			q := next.Query
			if q == nil {
				q = url.Values{}
			}
			q.Set("layout_screen", screen)
			q.Set("layout_area", name)
			a.To = queryWith(path, q)
		}
	}
}
