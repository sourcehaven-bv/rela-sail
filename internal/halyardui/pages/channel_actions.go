package pages

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

type channelWrite struct {
	fixed                     map[string]any
	op, subject, path, method string
	message                   *v1.ChannelMessageTypeSchema
	reply                     int64
}

func (c *channelPage) messageType(name string) *v1.ChannelMessageTypeSchema {
	for i := range c.descriptor.MessageTypes {
		mt := &c.descriptor.MessageTypes[i]
		if mt.Name == name {
			return mt
		}
	}
	return nil
}

// A channel's message properties are distinct from entity properties.
// Reuse scalar controls and leave the checks on message content to rela.
func (c *channelPage) inputs(mt *v1.ChannelMessageTypeSchema, initial map[string]any) ([]formInput, bool) {
	var inputs []formInput
	for _, f := range mt.Properties {
		if f.Type == "file" {
			if initial == nil {
				for i := range max(1, f.Max) {
					label := cmp.Or(f.Label, f.Name)
					if f.Max > 1 {
						label += " " + strconv.Itoa(i+1)
					}
					inputs = append(inputs, formInput{Name: fileSlot(f.Name, i), Label: label, Type: "file", Required: f.Required && i == 0})
				}
			}
			continue
		}
		raw := initial[f.Name]
		if f.Type == "object" {
			text := ""
			if raw != nil {
				text = valueText(raw)
			}
			inputs = append(inputs, formInput{Name: f.Name, Label: cmp.Or(f.Label, f.Name), Type: "longtext", Value: text, Required: f.Required, Help: T(c.in, "Enter a JSON array.")})
			continue
		}
		if f.Type == "ref" {
			if ref, ok := raw.(map[string]any); ok {
				if ref["restricted"] == true {
					continue
				}
				raw = ref["id"]
			}
		}
		prop := v1.PropertyDef{Type: f.Type, Label: f.Label, Values: f.Values, List: f.List, Required: f.Required}
		input, ok := fieldInput(c.in.Lang, nil, f.Name, prop, "", raw, nil, nil)
		if !ok {
			return nil, false
		}
		input.Name = f.Name
		input.MaxLength = f.Max
		if f.Type == "markdown" {
			input.Suggest = mentionSuggest(c.in.Target.Space)
		}
		inputs = append(inputs, input)
	}
	return inputs, true
}

func (c *channelPage) channelActions(ctx context.Context, p *halyard.Page) {
	page := halyard.Scope{Level: halyard.LevelPage}
	head := c.head
	if sess := head.Channel.Session; sess != nil {
		p.Title += " · " + cmp.Or(sess.Label, sess.State)
	}
	if head.Channel.Read != nil && head.Channel.Read.Unread > 0 {
		c.writes["read"] = channelWrite{op: "read", method: http.MethodPut, path: c.base + "/_read"}
		p.Actions = append(p.Actions, halyard.Action{ID: "read", Label: T(ctx, "Mark read"), Kind: halyard.KindSubmit, Scope: page})
	}
	for _, op := range head.Actions.Lifecycle {
		id := "lifecycle:" + op
		a := halyard.Action{ID: id, Label: T(ctx, humanize(op)), Kind: halyard.KindSubmit, Scope: page}
		for _, l := range c.descriptor.Lifecycle {
			if l.Name == op && l.Label != "" && l.Label != op {
				a.Label = l.Label
			}
		}
		if op == "delete" {
			a.Weight = "danger"
			a.Confirm = T(ctx, "Delete this channel?")
		}
		c.writes[id] = channelWrite{op: "lifecycle", method: http.MethodPost, path: c.base + "/_lifecycle/" + url.PathEscape(op)}
		p.Actions = append(p.Actions, a)
	}
	c.decisions(p, nil)
	for _, name := range head.Actions.Post {
		mt := c.messageType(name)
		if mt == nil {
			continue
		}
		inputs, ok := c.inputs(mt, nil)
		if !ok {
			continue
		}
		id := c.generationID("post:" + name)
		label := T(ctx, "Send") + " · " + cmp.Or(mt.Label, name)
		a := halyard.Action{ID: id, Label: label, Kind: halyard.KindSubmit, Scope: page}
		if name == c.composer {
			a.Weight = "main"
			a = pageForm(a, nil, inputs...)
		} else if len(inputs) > 0 {
			a = withForm(a, inputs...)
		} else {
			a.Confirm = label + "?"
		}
		if mt.DecisionButton != nil {
			applyDecision(&a, mt.DecisionButton)
		}
		c.writes[id] = channelWrite{op: "post", method: http.MethodPost, path: c.base + "/messages", message: mt}
		p.Actions = append(p.Actions, a)
	}
}

func (c *channelPage) messageActions(ctx context.Context, p *halyard.Page, b *halyard.Block, m v1.Message, messages []v1.Message) {
	if m.Removed != nil {
		return
	}
	base := c.base + "/messages/" + strconv.FormatInt(m.Seq, 10)
	if len(m.Files) > 0 {
		p.Actions = append(p.Actions, admOpen(b.ID+":files", T(ctx, "Files"), b.ID, c.path(url.Values{"channel": {c.key}, "files": {strconv.FormatInt(m.Seq, 10)}})))
	}
	if m.ReplyTo > 0 {
		p.Actions = append(p.Actions, admOpen(b.ID+":parent", "#"+strconv.FormatInt(m.ReplyTo, 10), b.ID, c.path(url.Values{"channel": {c.key}, "seq": {strconv.FormatInt(m.ReplyTo, 10)}})))
	}
	ids := c.choices(ctx, p, b, m, messages)
	ops := slices.Clone(m.Actions)
	if c.composer != "" && m.ReplyTo == 0 && c.messageType(c.composer).Reply {
		ops = append(ops, "@reply")
	}
	for _, op := range ops {
		id := b.ID + ":" + op
		if op == "@reply" {
			id = c.generationID(id)
		}
		w := channelWrite{op: op, subject: b.ID, path: base}
		label := T(ctx, humanize(op))
		var inputs []formInput
		danger := false
		switch op {
		case "@reply":
			label = T(ctx, "Reply")
			w.op, w.method, w.path, w.reply, w.message = "post", http.MethodPost, c.base+"/messages", m.Seq, c.messageType(c.composer)
			inputs, _ = c.inputs(w.message, nil)
		case "edit":
			w.method, w.message = http.MethodPatch, c.messageType(m.Type)
			if w.message == nil {
				continue
			}
			var ok bool
			if m.Props == nil {
				m.Props = map[string]any{}
			}
			inputs, ok = c.inputs(w.message, m.Props)
			if !ok || len(inputs) == 0 {
				continue
			}
		case "remove":
			inputs = []formInput{{Name: "reason", Label: T(ctx, "Reason"), Type: "text", Required: c.descriptor.RemoveReasonRequired}}
			fallthrough
		case "delete":
			w.method = http.MethodDelete
			danger = true
		case "release":
			w.method = http.MethodDelete
			w.path += "/_action"
		default:
			w.op = "action"
			w.method = http.MethodPost
			w.path += "/_action/" + url.PathEscape(op)
			if mt := c.messageType(m.Type); mt != nil {
				for _, a := range mt.Actions {
					if a.Name == op && a.Label != "" {
						label = a.Label
					}
				}
			}
		}
		a := admBlockSubmit(id, label, b.ID, inputs)
		if danger {
			a.Weight = "danger"
			a.Confirm = T(ctx, "Remove this message?")
		}
		if w.op == "action" || op == "release" {
			a.Confirm = label + "?"
		}
		ids = append(ids, id)
		c.writes[id] = w
		p.Actions = append(p.Actions, a)
	}
	admAllow(p, b, ids...)
}

func (c *channelPage) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	w, ok := c.writes[a.ID]
	if !ok || (w.subject != "" && s.Subject != w.subject) {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	body := map[string]any{}
	files := []source.MultipartFile{}
	var staged []string
	switch w.op {
	case "read":
		body["seq"] = c.head.Channel.LastSeq
	case "remove":
		body["reason"] = admValue(s, "reason")
	case "post", "edit":
		props := map[string]any{}
		for _, f := range w.message.Properties {
			raw, sent := s.Values[f.Name]
			if f.Type == "file" && w.op == "post" {
				for i := range max(1, f.Max) {
					field := fileSlot(f.Name, i)
					raw := s.Values[field]
					if isEmptyValue(raw) {
						continue
					}
					id := stringValue(raw)
					file, ok := uploads.get(principalOf(ctx), id)
					if !ok {
						return admInvalid(s, field, T(ctx, "The upload is not available. Upload the file again.")), nil
					}
					files = append(files, source.MultipartFile{Field: "file:" + f.Name, Name: file.name, Data: file.data})
					staged = append(staged, id)
				}
			}
			if !sent || f.Type == "file" {
				continue
			}
			if isEmptyValue(raw) {
				if w.op == "edit" {
					props[f.Name] = nil
				}
				continue
			}
			if f.Type == "object" {
				var rows []map[string]any
				if json.Unmarshal([]byte(stringValue(raw)), &rows) != nil || rows == nil {
					return admInvalid(s, f.Name, T(ctx, "Enter a JSON array.")), nil
				}
				props[f.Name] = rows
				continue
			}
			prop := v1.PropertyDef{Type: f.Type, Values: f.Values, List: f.List}
			value, err := wireValue(kindOf(nil, prop, ""), prop, raw)
			if err != nil {
				return errBadValue(c.in.Lang, s.Subject, f.Name, err), nil
			}
			props[f.Name] = value
		}
		if w.fixed != nil {
			for key, value := range w.fixed {
				props[key] = value
			}
		}
		body["props"] = props
		if w.op == "post" {
			body["type"] = w.message.Name
			if w.reply != 0 {
				body["reply_to"] = w.reply
			}
			if session := c.head.Channel.Session; session != nil {
				body["expect_generation"] = session.Generation
			}
		}
	}
	if len(files) > 0 {
		mp, ok := c.in.API.(formAPI)
		if !ok {
			return nil, errUploadGone
		}
		msg, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if err = mp.DoForm(ctx, w.method, w.path, map[string]string{"message": string(msg)}, files, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		for _, id := range staged {
			uploads.drop(principalOf(ctx), id)
		}
	} else if err := c.in.API.Do(ctx, w.method, w.path, body, nil); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	o := Stored(s.Subject, nil)
	if w.op == "lifecycle" && strings.HasSuffix(w.path, "/delete") {
		o.To = c.path(nil)
	}
	return o, nil
}

// A submit rebuilds the page. A form from an earlier session generation
// must no longer match even if both states offer the same transition.
func (c *channelPage) generationID(id string) string {
	if s := c.head.Channel.Session; s != nil {
		return id + ":" + strconv.FormatInt(s.Generation, 10)
	}
	return id
}

func fileSlot(name string, i int) string {
	return "file:" + name + ":" + strconv.Itoa(i)
}
