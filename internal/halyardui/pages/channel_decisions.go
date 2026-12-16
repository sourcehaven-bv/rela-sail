package pages

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

// decisions draws only transitions rela admits for this caller. A channel
// already has its general post actions. Inbox rows also need the transitions
// that have no preset. Keep the preset fields out of the editable form.
func (c *channelPage) decisions(p *halyard.Page, row *halyard.Block) {
	session := c.head.Channel.Session
	if session == nil || session.Final || session.Stranded || c.head.Channel.State != "open" {
		return
	}
	allowed := c.head.Actions
	var ids []string
	add := func(mt *v1.ChannelMessageTypeSchema, key, label string, fixed map[string]any, compose bool, button *v1.ChannelDecisionButtonSchema) {
		var fields []formInput
		if compose {
			var ok bool
			fields, ok = c.inputs(mt, nil)
			if !ok {
				return
			}
			fields = slices.DeleteFunc(fields, func(f formInput) bool { _, set := fixed[f.Name]; return set })
		}
		// Rebuilding a submit must not reinterpret a click on a prior preset.
		data, _ := json.Marshal([]any{c.base, key, session.Generation, label, fixed})
		id := fmt.Sprintf("decision:%x", sha256.Sum256(data))
		a := halyard.Action{ID: id, Label: label, Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelPage}}
		w := channelWrite{op: "post", method: http.MethodPost, path: c.base + "/messages", message: mt, fixed: fixed}
		if row != nil {
			w.subject = row.ID
			a = admBlockSubmit(id, label, row.ID, fields)
		} else if len(fields) > 0 {
			a = withForm(a, fields...)
		}
		if len(fields) == 0 {
			a.Confirm = label + "?"
		}
		if button != nil {
			applyDecision(&a, button)
		}
		c.writes[id] = w
		ids = append(ids, id)
		p.Actions = append(p.Actions, a)
	}
	for _, tr := range session.Transitions {
		b := tr.Button
		mt := c.messageType(tr.MessageType)
		ref := v1.ChannelEntryRef{MessageType: tr.MessageType, Entry: tr.Entry}
		if b == nil || mt == nil || !slices.Contains(allowed.Transitions, tr.MessageType) || !slices.Contains(allowed.Post, tr.MessageType) || !slices.Contains(allowed.Entries, ref) {
			continue
		}
		add(mt, mt.Name+":"+strconv.Itoa(tr.Entry), b.Label, b.Props, b.Compose, &v1.ChannelDecisionButtonSchema{Confirm: b.Confirm, ConfirmText: b.ConfirmText, Style: b.Style})
	}
	if row == nil {
		return
	}
	for _, name := range allowed.Transitions {
		if mt := c.messageType(name); mt != nil && slices.Contains(allowed.Post, name) {
			add(mt, name, cmp.Or(mt.Label, name), nil, true, mt.DecisionButton)
		}
	}
	admAllow(p, row, ids...)
}

// inboxDecisions reuses the thread submit handler without a head read per
// waiting row. The Inbox response already includes the caller's actions.
func inboxDecisions(ctx context.Context, in Input, p *halyard.Page, schema *v1.Schema, entries []v1.InboxEntry) map[string]*channelPage {
	out := map[string]*channelPage{}
	if len(entries) == 0 {
		return out
	}
	desc, err := getJSON[v1.ChannelSchema](ctx, in.API, apiPath(nil, "_schema", "channels"))
	if err != nil {
		return out
	}
	for i, e := range entries {
		ch := e.Channel
		plural := schema.Entities[ch.EntityType].Plural
		if plural == "" || ch.State != "open" {
			continue
		}
		segs := []string{plural, ch.Anchor, "_channels", ch.Type}
		if ch.Name != "" {
			segs = append(segs, ch.Name)
		}
		c := &channelPage{in: in, writes: map[string]channelWrite{}, base: apiPath(nil, segs...), head: &v1.ChannelHead{
			Channel: v1.Channel{State: ch.State, Session: &v1.ChannelSession{Generation: e.Session.Generation, Transitions: e.Session.Transitions}},
			Actions: v1.ChannelActions{Post: e.Actions.Post, Transitions: e.Actions.Transitions, Entries: e.Actions.Entries},
		}}
		for _, d := range desc.ChannelTypes {
			if d.Name == ch.Type {
				c.descriptor = d
				break
			}
		}
		row := &p.Blocks[i]
		c.decisions(p, row)
		out[row.ID] = c
	}
	return out
}
