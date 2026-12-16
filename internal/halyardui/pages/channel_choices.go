package pages

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

// Answers are ordinary replies. Only offer shortcuts for the current
// question, on the newest page and while rela still offers the answer.
func (c *channelPage) choices(ctx context.Context, p *halyard.Page, b *halyard.Block, m v1.Message, messages []v1.Message) []string {
	mt := c.messageType(m.Type)
	ch := c.head.Channel
	if mt == nil || mt.Choices == nil || m.ReplyTo != 0 || ch.State != "open" || len(messages) == 0 || messages[len(messages)-1].Seq != ch.LastSeq {
		return nil
	}
	choice := mt.Choices
	answer := c.messageType(choice.Answer)
	if answer == nil || !slices.Contains(c.head.Actions.Post, choice.Answer) {
		return nil
	}
	if sess := ch.Session; sess != nil {
		active := sess.Cause == m.Seq
		for _, asked := range ch.Asked {
			if asked.Seq == m.Seq && asked.AnswerType == choice.Answer {
				active = asked.Answers == 0
				break
			}
		}
		if !active {
			return nil
		}
	}
	for _, r := range messages {
		if r.ReplyTo == m.Seq && r.Type == choice.Answer && r.Removed == nil {
			return nil
		}
	}
	var ids []string
	add := func(key, label string, inputs []formInput, fixed map[string]any) {
		id := c.generationID(b.ID + ":choice:" + strconv.FormatInt(m.Rev, 10) + ":" + key)
		a := admBlockSubmit(id, label, b.ID, inputs)
		if button := answer.DecisionButton; button != nil {
			applyDecision(&a, button)
		}
		p.Actions = append(p.Actions, a)
		ids = append(ids, id)
		c.writes[id] = channelWrite{op: "post", method: http.MethodPost, path: c.base + "/messages", subject: b.ID, message: answer, reply: m.Seq, fixed: fixed}
	}
	options, _ := m.Props[choice.From].([]any)
	seen := map[string]bool{}
	for i, item := range options {
		if choice.Label != "" {
			obj, _ := item.(map[string]any)
			item = obj[choice.Label]
		}
		label, _ := item.(string)
		if label == "" || strings.TrimSpace(label) != label || seen[label] || strings.IndexFunc(label, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) >= 0 {
			continue
		}
		seen[label] = true
		add(strconv.Itoa(i), label, nil, map[string]any{choice.Into: label})
	}
	if choice.Other {
		if inputs, ok := c.inputs(answer, nil); ok {
			add("other", T(ctx, "Other answer…"), inputs, nil)
		}
	}
	return ids
}

func applyDecision(a *halyard.Action, d *v1.ChannelDecisionButtonSchema) {
	switch d.Style {
	case "danger":
		a.Weight = "danger"
	case "primary":
		a.Weight = "main"
	}
	if d.Confirm != nil {
		a.Confirm = ""
		if *d.Confirm {
			a.Confirm = d.ConfirmText
			if a.Confirm == "" {
				a.Confirm = a.Label + "?"
			}
		}
	}
}
