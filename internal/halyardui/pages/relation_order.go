package pages

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

// A relation order belongs to the anchor, independently of write access
// to the rows. Only the current response can authorize a position change.
type relationOrder struct {
	meta   *v1.RelationOrder
	plural string
}

func movableOrder(schema *v1.Schema, meta *v1.RelationOrder, t Target) *relationOrder {
	if meta == nil || !meta.Movable || meta.Anchor == "" || meta.Relation == "" || t.Read.AsOf != "" {
		return nil
	}
	plural := schema.Entities[meta.AnchorType].Plural
	if plural == "" {
		return nil
	}
	return &relationOrder{meta, plural}
}

func (o *relationOrder) move(ctx context.Context, api API, id, before, after string) (*halyard.Outcome, error) {
	m := o.meta
	addr := func(id string) string { return orStr(m.Addresses[id], id) }
	pos := map[string]string{}
	if before != "" {
		pos["before"] = addr(before)
	} else {
		pos["after"] = addr(after)
	}
	body := map[string]any{"position": pos}
	if m.Direction == "incoming" {
		body["direction"] = "incoming"
	}
	path := apiPath(nil, o.plural, m.Anchor, "relations", m.Relation, addr(id))
	if err := api.Do(ctx, http.MethodPatch, path, body, nil); err != nil {
		return WriteOutcome(langOf(ctx), id, err)
	}
	return Stored(id, nil), nil
}

const (
	cardEarlier = "order:earlier"
	cardLater   = "order:later"
)

// In addition to pointer drops, offer keyboard-accessible actions for moving
// within a lane, including on walls where there is no grouping field.
func (kb *boardBuild) orderLane(id string, cards []halyard.Block, classes map[string]halyard.Class) {
	if kb.sub.order == nil {
		return
	}
	kb.sub.last[id] = cards[len(cards)-1].ID
	for i, block := range cards {
		kb.sub.cardLane[block.ID] = id
		if len(cards) < 2 {
			continue
		}
		var pair [2]string
		cls := classes[block.Class]
		cls.Actions = []string{"open"}
		if i > 0 {
			pair[0] = cards[i-1].ID
			cls.Actions = append(cls.Actions, cardEarlier)
		}
		if i+1 < len(cards) {
			pair[1] = cards[i+1].ID
			cls.Actions = append(cls.Actions, cardLater)
		}
		kb.sub.neighbors[block.ID] = pair
		key := "order-" + block.Class
		if pair[0] == "" {
			key += "-first"
		} else if pair[1] == "" {
			key += "-last"
		}
		classes[key] = cls
		cards[i].Class = key
	}
}

func (kb *boardBuild) orderActions(p *halyard.Page) {
	if len(kb.sub.neighbors) == 0 {
		return
	}
	for _, a := range []struct{ id, label string }{{cardEarlier, "Move earlier"}, {cardLater, "Move later"}} {
		p.Actions = append(p.Actions, halyard.Action{ID: a.id, Label: T(kb.in, a.label), Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}}})
	}
}

// A default list sort would suppress relation order. Look for an
// orderable side, then let rela decide whether this reader sees the order.
func (l *listDef) orderedTab(in Input) bool {
	q := in.Target.Query
	if in.Config == nil || q.Get("anchor") == "" || q.Get("sort") != "" || l.named != nil {
		return false
	}
	for _, t := range in.Config.Pages[q.Get("scope_page")].Tabs {
		if t.ID != q.Get("scope_tab") || t.Scope == nil {
			continue
		}
		side := l.schema.Relations[t.Scope.Relation].Orderable
		if side == nil {
			return false
		}
		switch t.Scope.Direction {
		case "incoming":
			return side.Incoming
		case "outgoing":
			return side.Outgoing
		default:
			return side.Incoming || side.Outgoing
		}
	}
	return false
}

// A grouped read supplies counts and summaries but no relation order.
// Read the same scope without groups to order the visible IDs. If the
// reads disagree or the order is hidden, keep the board read-only for
// positioning. Moving a card between lanes remains independent.
func (b *boardDef) readCardOrder(ctx context.Context, in Input, rq url.Values, res *v1.ListResponse) string {
	if b.swim != "" || b.plainWall() || !b.orderedTab(in) || len(res.Data) < 2 {
		return ""
	}
	q := cloneQuery(rq)
	for _, key := range []string{"group_by", "per_group", "summary", "include", "comment_counts", "busy", "field_verdicts"} {
		q.Del(key)
	}
	q.Set("per_page", strconv.Itoa(groupReadSize))
	first := apiPath(q, b.plural)
	ranks := map[string]int{}
	missing := map[string]bool{}
	for _, g := range res.Meta.Groups {
		for _, id := range g.IDs {
			missing[id] = true
		}
	}
	var order *v1.RelationOrder
	for page := 1; page <= maxGroupPages; page++ {
		if page > 1 {
			q.Set("page", strconv.Itoa(page))
		}
		rows, err := getJSON[v1.ListResponse](ctx, in.API, apiPath(q, b.plural))
		if err != nil || rows.Meta.RelationOrder == nil {
			return ""
		}
		m := rows.Meta.RelationOrder
		if order == nil {
			order = m
		} else {
			if m.Anchor != order.Anchor || m.AnchorType != order.AnchorType || m.Relation != order.Relation || m.Direction != order.Direction || m.Movable != order.Movable {
				return ""
			}
			if order.Addresses == nil {
				order.Addresses = map[string]string{}
			}
			maps.Copy(order.Addresses, m.Addresses)
		}
		for _, e := range rows.Data {
			if ranks[e.ID] != 0 {
				return ""
			}
			ranks[e.ID] = len(ranks) + 1
			delete(missing, e.ID)
		}
		if len(missing) == 0 || !rows.Meta.HasMore {
			break
		}
	}
	if len(missing) != 0 {
		return ""
	}
	for _, g := range res.Meta.Groups {
		slices.SortStableFunc(g.IDs, func(a, b string) int { return cmp.Compare(ranks[a], ranks[b]) })
	}
	res.Meta.RelationOrder = order
	return first
}

// dropAt checks the destination before either write. A lane change and
// an edge position are different rela operations. If only the former
// succeeds, refresh the page and report the incomplete move.
func (bs *boardSubmit) dropAt(ctx context.Context, s *halyard.Submit, before string) (*halyard.Outcome, error) {
	id, lane := s.Subject, s.Target
	if _, ok := bs.lanes[lane]; !ok || bs.cardLane[id] == "" || (before != "" && bs.cardLane[before] != lane) {
		return unknownSubject(langOf(ctx), id), nil
	}
	after := ""
	if before == "" {
		after = bs.last[lane]
	}
	if bs.cardLane[id] == lane {
		if before == id || after == id || before == bs.neighbors[id][1] {
			return Stored(id, nil), nil
		}
		return bs.order.move(ctx, bs.api, id, before, after)
	}
	out, err := bs.move(ctx, s)
	if err != nil || out.Outcome != halyard.Stored || (after == "" && before == "") {
		return out, err
	}
	pos, err := bs.order.move(ctx, bs.api, id, before, after)
	if err != nil || pos.Outcome != halyard.Stored {
		out.Warnings = append(out.Warnings, halyard.Problem{Subject: id, Code: "order_failed", Detail: T(ctx, "The card moved to the lane, but its position could not be saved.")})
	}
	return out, nil
}

const sectionDrop = "order:drop"

type sectionPosition struct {
	target, last   string
	order          *relationOrder
	id, prev, next string
}

// Detail sections use the same parent and face addresses as collection views.
// Keep the original open and unlink actions when specializing the row class.
func (ec *entityCtx) sectionOrder(pb *pageBuild, index int, section v1.ViewSection, blocks []halyard.Block) {
	order := movableOrder(ec.schema, section.RelationOrder, ec.in.Target)
	if order == nil || ec.past || len(blocks) < 2 || section.IsGrouped || section.Incomplete || section.Truncated {
		return
	}
	prefix := "r:" + ec.sectionKey(index) + ":"
	ids := make([]string, len(blocks))
	for i, b := range blocks {
		if b.Type != vocab.TypeRecordV1 || b.Class == "" || !strings.HasPrefix(b.ID, prefix) {
			return
		}
		ids[i] = strings.TrimPrefix(b.ID, prefix)
	}
	if pb.ordered == nil {
		pb.ordered = map[string]sectionPosition{}
		for _, a := range []struct{ id, label string }{{cardEarlier, "Move earlier"}, {cardLater, "Move later"}} {
			pb.page.Actions = append(pb.page.Actions, halyard.Action{ID: a.id, Label: T(ec.in, a.label), Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelBlock}})
		}
	}
	target := ""
	if section.Heading != "" {
		target = "tab:" + ec.sectionKey(index)
		pb.page.Actions = append(pb.page.Actions, halyard.Action{ID: sectionDrop + ":" + target, Label: T(ec.in, "Move"), Kind: halyard.KindSubmit,
			Scope: halyard.Scope{Level: halyard.LevelGesture, Gesture: halyard.GestureDrop, Target: &halyard.Target{ID: target}}, Props: halyard.Props{"order": "manual"}})
	}
	for i := range blocks {
		b := &blocks[i]
		pos := sectionPosition{order: order, id: ids[i], target: target, last: ids[len(ids)-1]}
		cls := pb.page.Classes[b.Class]
		cls.Actions = slices.Clone(cls.Actions)
		if i > 0 {
			pos.prev = ids[i-1]
			b.Class += ":prev"
			cls.Actions = append(cls.Actions, cardEarlier)
		}
		if i+1 < len(blocks) {
			pos.next = ids[i+1]
			b.Class += ":next"
			cls.Actions = append(cls.Actions, cardLater)
		}
		if target != "" {
			b.Class += ":section" + strconv.Itoa(index)
			cls.Drop = []string{target}
		}
		pb.page.Classes[b.Class] = cls
		pb.ordered[b.ID] = pos
	}
}
