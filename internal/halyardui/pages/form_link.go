package pages

import (
	"cmp"
	"context"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// Linked starting targets of a create form.
//
// A create form's query may carry `rel` values, each
// "<relation>|<in|out>|<type>:<id>": a target the new entity starts linked
// to over relation, incoming or outgoing as seen from the new entity. The
// entity page's Create menu sets one (B-24). A duplicate (`copy`) starts
// with every relation of its source (C-11). The form shows each as a chosen target,
// which the user can still drop, and rela checks every target on save.

// relPrefillKey is the query key of a linked starting target.
const relPrefillKey = "rel"

// maxLinked caps the linked starting targets a form reads.
const maxLinked = 50

// linkKey keys [formCtx.linked].
func linkKey(relation string, incoming bool) string {
	if incoming {
		return relation + "|in"
	}
	return relation + "|out"
}

// relPrefill is the `rel` value that links a new entity to entity typ/id
// over relation, incoming as seen from the new entity when incoming.
func relPrefill(_ *v1.Schema, relation string, incoming bool, typ, id string) string {
	return linkKey(relation, incoming) + "|" + typ + ":" + id
}

// parseRelPrefill decodes a `rel` value.
func parseRelPrefill(v string) (string, relTarget, bool) {
	rel, rest, ok1 := strings.Cut(v, "|")
	dir, val, ok2 := strings.Cut(rest, "|")
	t, ok3 := parseRelValue(val)
	if !ok1 || !ok2 || !ok3 || rel == "" || (dir != "in" && dir != "out") {
		return "", relTarget{}, false
	}
	t.Direction = "outgoing"
	if dir == "in" {
		t.Direction = "incoming"
	}
	return rel + "|" + dir, t, true
}

// loadLinked reads the `rel` values of a create form and the titles of
// their targets. A malformed value or an unknown relation is ignored.
func (fc *formCtx) loadLinked(ctx context.Context, vals []string) {
	for i, v := range vals {
		if i == maxLinked {
			break
		}
		key, t, ok := parseRelPrefill(v)
		rel, _, _ := strings.Cut(key, "|")
		if _, known := fc.schema.Relations[rel]; !ok || !known {
			continue
		}
		fc.linked[key] = append(fc.linked[key], t)
		fc.readTitle(ctx, t)
	}
}

// readTitle reads the title of target t when the form has none yet. A
// failed read leaves the id as the label.
func (fc *formCtx) readTitle(ctx context.Context, t relTarget) {
	if fc.titles[t.ID] != "" || len(fc.titles) >= maxLinked*4 {
		return
	}
	def, ok := fc.schema.Entities[t.Type]
	if !ok || def.Plural == "" {
		return
	}
	if e, err := readEntity(ctx, fc.in.API, def.Plural, t.ID, source.Read{}); err == nil && e.Title != "" {
		fc.titles[t.ID] = e.Title
	}
}

// relationLabel is the label of relation r as the form's entity sees it:
// the inverse label for an incoming relation.
func (fc *formCtx) relationLabel(r formRelation) string {
	rt := fc.schema.Relations[r.relation]
	if r.direction == "incoming" && rt.Inverse != nil && rt.Inverse.Label != "" {
		return rt.Inverse.Label
	}
	return cmp.Or(rt.Label, humanize(r.relation))
}

// relationOfKey maps a key of GET /relations, a relation name or an
// inverse id, to the relation; "" for none.
func relationOfKey(schema *v1.Schema, key string) string {
	if _, ok := schema.Relations[key]; ok {
		return key
	}
	for name, rt := range schema.Relations {
		if rt.Inverse != nil && rt.Inverse.ID == key {
			return name
		}
	}
	return ""
}

// relationSide is the label of relation rel from its source (incoming
// false) or from its target.
func relationSide(schema *v1.Schema, rel string, incoming bool) string {
	rt := schema.Relations[rel]
	if incoming && rt.Inverse != nil && rt.Inverse.Label != "" {
		return rt.Inverse.Label
	}
	return cmp.Or(rt.Label, humanize(rel))
}
