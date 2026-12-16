package pages

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"slices"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"
)

// offeredTargets intersects the readable targets with the ordered links
// from this page's item. A standalone board has no such restriction.
func (b *boardDef) offeredTargets(ctx context.Context, in Input, rows []v1.Entity) ([]v1.Entity, error) {
	rel := b.board.ColumnsFrom.OfferedBy
	anchor, page := in.Target.Query.Get("anchor"), in.Target.Query.Get("scope_page")
	if rel == "" || anchor == "" || page == "" {
		return rows, nil
	}
	if in.Config == nil {
		return nil, server.ErrNotFound
	}
	typ := in.Config.Pages[page].EntityType
	plural := b.schema.Entities[typ].Plural
	if plural == "" {
		return nil, server.ErrNotFound
	}
	source, err := in.Reads.Entity(ctx, plural, anchor, in.Target.Read)
	if err != nil {
		return nil, err
	}
	base := apiPath(nil, plural, rowAddr(source), "relations", rel)
	var edges []struct {
		ID   string         `json:"id"`
		Meta map[string]any `json:"meta"`
	}
	if err := in.API.Do(ctx, http.MethodGet, base, nil, &edges); err != nil {
		return nil, err
	}
	if source.Actions["update"] && in.Target.Read.AsOf == "" {
		b.offerPath = base
		if inverse := b.schema.Relations[rel].Inverse; inverse != nil && inverse.ID != "" {
			links := []v1.ResourceIdentifier{{Type: typ, ID: source.ID}}
			b.groupLinks = map[string]relationsUpdate{inverse.ID: {Data: &links}}
		}
	}
	// Scoped groups must be offered by the anchor in the same write.
	b.createGroup = b.createGroup && b.groupLinks != nil
	byID := map[string]v1.Entity{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	order := map[string]any{}
	var result []v1.Entity
	for _, edge := range edges {
		if r, ok := byID[edge.ID]; ok {
			order[r.ID] = edge.Meta["_order_out"]
			result = append(result, r)
			delete(byID, edge.ID)
		}
	}
	slices.SortStableFunc(result, func(a, b v1.Entity) int { return cmpOrder(order[a.ID], order[b.ID]) })
	return result, nil
}

// Each action captures a particular pair or version. If a live rebuild
// changes either, the old action cannot apply to the new arrangement.
type wallChange struct {
	lane, path, field, version, position, neighbor string
}

func (kb *boardBuild) wallActions(p *halyard.Page) {
	b := kb.b
	if b.board.Layout != "wall" || b.rel == "" || kb.in.Target.Read.AsOf != "" {
		return
	}
	kb.sub.wall = map[string]wallChange{}
	def := b.schema.Entities[b.target]
	if b.createGroup && def.Primary != "" {
		a := pageForm(halyard.Action{ID: actAddGroup, Label: T(kb.in, "Add group"), Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelPage}, Props: map[string]any{"lane": ""}}, nil,
			formInput{Name: "title", Label: T(kb.in, "Group name…"), Type: "text", Required: true})
		p.Actions = append(p.Actions, namedForm(a, T(kb.in, "Add group")))
	}
	for i, col := range b.board.Columns {
		e := col.entity
		if e == nil {
			continue
		}
		lane := laneID("", col.Value)
		add := func(label string, w wallChange, fields ...formInput) {
			w.lane = lane
			id := fmt.Sprintf("wall:%x", sha256.Sum256([]byte(fmt.Sprintf("%#v", w))))
			a := halyard.Action{ID: id, Label: label, Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: lane}}}
			if len(fields) > 0 {
				a = withForm(a, fields...)
			}
			p.Actions = append(p.Actions, a)
			kb.sub.wall[id] = w
		}
		if key := def.Primary; key != "" && allowed(e, "update") && fieldWritable(e, key) && !viewRedacted(e, key) {
			w := wallChange{path: apiPath(worldOnly(kb.in.Target.Read.World), def.Plural, rowAddr(e)), field: key}
			if e.Versions != nil {
				w.version = e.Versions.Properties[key]
			}
			add(T(kb.in, "Rename group"), w, formInput{Name: "title", Label: T(kb.in, "Title"), Type: "text", Required: true, Value: e.Properties[key]})
		}
		if b.offerPath == "" {
			continue
		}
		path := b.offerPath + "/" + admSeg(col.Value)
		if i > 0 {
			add(T(kb.in, "Move group earlier"), wallChange{path: path, position: "before", neighbor: b.board.Columns[i-1].Value})
		}
		if i+1 < len(b.board.Columns) {
			add(T(kb.in, "Move group later"), wallChange{path: path, position: "after", neighbor: b.board.Columns[i+1].Value})
		}
	}
}

func (w wallChange) submit(ctx context.Context, api API, s *halyard.Submit) (*halyard.Outcome, error) {
	if s.Subject != w.lane {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	var body any
	if w.field != "" {
		name := strings.TrimSpace(admValue(s, "title"))
		if name == "" {
			return admInvalid(s, "title", T(ctx, "A title is required.")), nil
		}
		tokens := map[string]string{}
		if w.version != "" {
			tokens[w.field] = w.version
		}
		body = patchOf(map[string]any{w.field: name}, tokens)
	} else {
		body = map[string]any{"position": map[string]string{w.position: w.neighbor}}
	}
	if err := api.Do(ctx, http.MethodPatch, w.path, body, nil); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, nil), nil
}

const actAddGroup = "addgroup"

// addGroup creates a lane entity. On a scoped wall its incoming offer is
// part of that same create, so the new group belongs to the page.
func (bs *boardSubmit) addGroup(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	def := bs.b.schema.Entities[bs.b.target]
	title := strings.TrimSpace(admValue(s, "title"))
	if title == "" {
		return admInvalid(s, "title", T(ctx, "A title is required.")), nil
	}
	body := createBody{Properties: map[string]any{def.Primary: title}, Relations: bs.b.groupLinks, World: bs.world}
	var res rowEntity
	if err := bs.api.Do(ctx, http.MethodPost, apiPath(nil, def.Plural), body, &res); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, res.Warnings), nil
}
