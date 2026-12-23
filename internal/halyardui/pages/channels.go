package pages

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/server"
)

type channelPage struct {
	writes                         map[string]channelWrite
	composer                       string
	in                             Input
	plural, typ, anchor, key, base string
	head                           *v1.ChannelHead
	descriptor                     v1.ChannelTypeSchema
}

func (c *channelPage) path(q url.Values) string {
	return viewPath(c.in.Target, q, "entity", c.typ, c.anchor, "channels")
}

func buildChannels(ctx context.Context, in Input) (Built, error) {
	if in.Target.Read.AsOf != "" {
		return Built{}, server.ErrNotFound
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	typ, anchor := in.Args["type"], in.Args["id"]
	plural := schema.Entities[typ].Plural
	if plural == "" {
		return Built{}, server.ErrNotFound
	}
	c := &channelPage{in: in, plural: plural, typ: typ, anchor: anchor, key: in.Target.Query.Get("channel"), base: apiPath(nil, plural, anchor, "_channels")}
	if c.key == "" {
		return c.index(ctx)
	}
	kind, name, _ := strings.Cut(c.key, "/")
	if kind == "" || strings.Contains(name, "/") || kind == "." || kind == ".." || name == "." || name == ".." {
		return Built{}, server.ErrNotFound
	}
	c.base += "/" + url.PathEscape(kind)
	if name != "" {
		c.base += "/" + url.PathEscape(name)
	}
	c.head, err = getJSON[v1.ChannelHead](ctx, in.API, c.base)
	if err != nil {
		return Built{}, ReadError(err)
	}
	desc, err := getJSON[v1.ChannelSchema](ctx, in.API, apiPath(nil, "_schema", "channels"))
	if err != nil {
		return Built{}, ReadError(err)
	}
	for _, d := range desc.ChannelTypes {
		if d.Name == kind {
			c.descriptor = d
			break
		}
	}
	if seq, err := strconv.ParseInt(in.Target.Query.Get("files"), 10, 64); err == nil && seq > 0 {
		return c.files(ctx, seq)
	}
	return c.thread(ctx)
}

func (c *channelPage) index(ctx context.Context) (Built, error) {
	q := url.Values{}
	state := c.in.Target.Query.Get("state")
	if state != "" {
		q.Set("state", state)
	}
	path := apiPath(q, c.plural, c.anchor, "_channels")
	list, err := getJSON[v1.ChannelList](ctx, c.in.API, path)
	if err != nil {
		return Built{}, ReadError(err)
	}
	p := &halyard.Page{Title: T(ctx, "Channels") + " · " + c.anchor, Actions: []halyard.Action{pageNav("entity", c.anchor, EntityPath(c.in, c.typ, c.anchor))}}
	for _, s := range []string{"open", "closed", "archived"} {
		if s != cmp.Or(state, "open") {
			p.Actions = append(p.Actions, pageNav("state:"+s, T(ctx, humanize(s)), c.path(url.Values{"state": {s}})))
		}
	}
	create := map[string]string{}
	for _, group := range list.Types {
		label := cmp.Or(group.Label, group.Type)
		if group.Create && group.Cardinality == "many" {
			id := "create:" + group.Type
			create[id] = group.Type
			p.Actions = append(p.Actions, withForm(halyard.Action{ID: id, Label: T(ctx, "Create") + " · " + label, Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit}, formInput{Name: "title", Label: T(ctx, "Title"), Type: "text", Required: true}))
		}
		channels := group.Channels
		if len(channels) == 0 && group.Cardinality == "one" && (state == "" || state == "open") {
			channels = []v1.Channel{{Type: group.Type}}
		}
		for _, ch := range channels {
			id := "channel:" + strconv.Itoa(len(p.Blocks))
			info := ch.State
			if ch.Session != nil {
				info += " · " + cmp.Or(ch.Session.Label, ch.Session.State)
			}
			if ch.Read != nil && ch.Read.Unread > 0 {
				info += " · " + T(ctx, "Unread") + " " + strconv.Itoa(ch.Read.Unread)
			}
			title := label
			if ch.Name != "" {
				title += " · " + cmp.Or(ch.Title, ch.Name)
			}
			p.Blocks = append(p.Blocks, admEntry(id, title, info))
			p.Actions = append(p.Actions, admOpen("open:"+id, T(ctx, "Open"), id, c.path(url.Values{"channel": {group.Type + "/" + ch.Name}})))
		}
	}
	if len(p.Blocks) == 0 {
		p.Blocks = append(p.Blocks, noteBlock("empty", T(ctx, "No channels here.")))
	}
	return Built{Page: p, Live: []uihost.LiveSub{{Key: "channels", Path: path}}, Submit: func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		typ, ok := create[a.ID]
		if !ok {
			return unknownSubject(langOf(ctx), s.Subject), nil
		}
		var ch v1.Channel
		if err := c.in.API.Do(ctx, http.MethodPost, c.base+"/"+url.PathEscape(typ), map[string]string{"title": admValue(s, "title")}, &ch); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored, To: c.path(url.Values{"channel": {typ + "/" + ch.Name}})}, nil
	}}, nil
}

func (c *channelPage) thread(ctx context.Context) (Built, error) {
	t := c.in.Target
	query := url.Values{}
	focus, _ := strconv.ParseInt(t.Query.Get("seq"), 10, 64)
	switch {
	case focus > 0:
		query.Set("after", strconv.FormatInt(focus-1, 10))
	case t.Query.Get("before") != "":
		query.Set("before", t.Query.Get("before"))
	case t.Query.Get("after") != "":
		query.Set("after", t.Query.Get("after"))
	}
	return c.drawThread(ctx, query, focus)
}

func (c *channelPage) drawThread(ctx context.Context, q url.Values, focus int64) (Built, error) {
	path := c.base + "/messages"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	data, err := getJSON[v1.MessagePage](ctx, c.in.API, path)
	if err != nil {
		return Built{}, ReadError(err)
	}
	ch := c.head.Channel
	p := &halyard.Page{Title: cmp.Or(ch.Title, c.descriptor.Label, ch.Type) + " · " + c.anchor, Lens: vocab.TypeThreadV1, Blocks: []halyard.Block{}}
	p.Actions = []halyard.Action{pageNav("channels", T(ctx, "Channels"), c.path(nil)), pageNav("entity", c.anchor, EntityPath(c.in, c.typ, c.anchor))}
	self := url.Values{"channel": {c.key}}
	if len(q) > 0 {
		p.Actions = append(p.Actions, pageNav("latest", T(ctx, "Latest messages"), c.path(self)))
	}
	slices.SortFunc(data.Messages, func(a, b v1.Message) int { return cmp.Compare(a.Seq, b.Seq) })
	c.writes = map[string]channelWrite{}
	for _, name := range c.head.Actions.Post {
		if mt := c.messageType(name); mt != nil && mt.Persist == "log" && len(mt.Properties) == 1 && mt.Properties[0].Type == "markdown" && !slices.Contains(c.head.Actions.Transitions, name) {
			c.composer = name
			break
		}
	}
	for _, m := range data.Messages {
		b := c.channelMessage(ctx, m)
		if m.Seq == focus {
			b.Decor = toneDecor(vocab.ToneActive)
		}
		c.messageActions(ctx, p, &b, m, data.Messages)
		p.Blocks = append(p.Blocks, b)
	}
	if len(data.Messages) > 0 {
		first, last := data.Messages[0].Seq, data.Messages[len(data.Messages)-1].Seq
		for _, cursor := range []struct {
			id, label string
			seq       int64
			show      bool
		}{{"before", "Older messages", first, first > 1}, {"after", "Newer messages", last, last < ch.LastSeq}} {
			if !cursor.show {
				continue
			}
			v := maps.Clone(self)
			v.Set(cursor.id, strconv.FormatInt(cursor.seq, 10))
			p.Actions = append(p.Actions, pageNav(cursor.id, T(ctx, cursor.label), c.path(v)))
		}
	}
	if len(q) == 0 {
		for i, e := range c.head.Ephemeral {
			b := c.channelMessage(ctx, v1.Message{Type: e.Type, Author: &e.Author, At: e.At, Props: e.Props})
			b.ID = "live:" + strconv.Itoa(i)
			b.Label = e.Type
			p.Blocks = append(p.Blocks, b)
		}
		for i, e := range c.head.TypingNow {
			b := c.channelMessage(ctx, v1.Message{Author: &e.Author, At: e.Since, Props: map[string]any{"text": T(ctx, "Typing…")}})
			b.ID = "typing:" + strconv.Itoa(i)
			b.Label = T(ctx, "Typing…")
			p.Blocks = append(p.Blocks, b)
		}
	}
	c.channelActions(ctx, p)
	return Built{Page: p, Live: []uihost.LiveSub{{Key: "channel", Path: c.base}}, Submit: c.submit}, nil
}

func (c *channelPage) channelMessage(ctx context.Context, m v1.Message) halyard.Block {
	author := T(ctx, "System")
	if m.Author != nil {
		author = cmp.Or(m.Author.User, m.Author.Tool, author)
	}
	var body []string
	if m.ReplyTo > 0 {
		body = append(body, fmt.Sprintf("↳ #%d", m.ReplyTo))
	}
	if m.Removed != nil {
		body = append(body, T(ctx, "Message removed"), m.Removed.Reason)
	} else {
		for _, key := range slices.Sorted(maps.Keys(m.Props)) {
			v := m.Props[key]
			if ref, ok := v.(map[string]any); ok {
				if ref["restricted"] == true {
					v = T(ctx, "Restricted")
				} else {
					v = cmp.Or(stringValue(ref["title"]), stringValue(ref["id"]), valueText(v))
				}
			}
			text := valueText(v)
			if len(m.Props) > 1 {
				text = humanize(key) + " · " + text
			}
			body = append(body, text)
		}
		for _, file := range m.Files {
			body = append(body, file.Name)
		}
		if m.Action != nil {
			body = append(body, m.Action.Name+" · "+m.Action.Status)
		}
	}
	text := strings.Join(body, "\n\n")
	msg := vocab.MessageV1{Author: vocab.Person{Name: author}, At: m.At, Text: text, Edited: m.EditedAt != "", Reactions: []vocab.Reaction{}}
	if mt := c.messageType(m.Type); mt != nil && len(mt.Properties) == 1 && mt.Properties[0].Type == "markdown" && m.Removed == nil && len(m.Files) == 0 && m.Action == nil {
		msg.Markdown = text
	}
	id := strconv.FormatInt(m.Seq, 10)
	return halyard.Block{ID: "message:" + id, Type: vocab.TypeMessageV1, Label: "#" + id + " · " + m.Type, Props: msg.Encode()}
}

// files reads from the requested sequence so a new post cannot move the
// attachment off the current page. Never substitute a later message.
func (c *channelPage) files(ctx context.Context, seq int64) (Built, error) {
	data, err := getJSON[v1.MessagePage](ctx, c.in.API, c.base+"/messages?after="+strconv.FormatInt(seq-1, 10))
	if err != nil {
		return Built{}, ReadError(err)
	}
	id := strconv.FormatInt(seq, 10)
	p := &halyard.Page{Title: T(ctx, "Files") + " · #" + id, Actions: []halyard.Action{pageNav("back", T(ctx, "Back"), c.path(url.Values{"channel": {c.key}, "seq": {id}}))}}
	p.Lens, p.Subject, p.Props = vocab.TypeItemV1, "files", vocab.ItemV1{}.Encode()
	p.Blocks = []halyard.Block{admHeader("files", p.Title, rec{})}
	for _, m := range data.Messages {
		if m.Seq != seq || m.Removed != nil {
			continue
		}
		for i, f := range m.Files {
			bid := "file:" + strconv.Itoa(i)
			p.Blocks = append(p.Blocks, admEntry(bid, f.Name, sizeText(f.Size)))
			path := DownloadPrefix + "channel/" + url.PathEscape(c.plural) + "/" + url.PathEscape(c.anchor) + "/" + strings.TrimPrefix(c.base, apiPath(nil, c.plural, c.anchor, "_channels")+"/") + "/" + id + "/" + url.PathEscape(f.ID)
			if a, ok := vocab.Download("dl:"+bid, T(ctx, "Download"), vocab.DownloadV1{Path: path}); ok {
				a.Scope = halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: bid}}
				p.Actions = append(p.Actions, a)
			}
		}
	}
	if len(p.Blocks) == 1 {
		return Built{}, server.ErrNotFound
	}
	return Built{Page: p}, nil
}
