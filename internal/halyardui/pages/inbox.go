package pages

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// The inbox page (S11): /inbox as a `table@1` page over GET /_inbox, in
// three groups as the SPA shows them: what waits for the user, mentions
// and unread channels. Unread channels can be marked read. Live on /_inbox.

func sourceAPIError(err error) *source.APIError { return source.AsAPIError(err) }

func buildInbox(ctx context.Context, in Input) (Built, error) {
	t := in.Target
	path := "/api/v1/_inbox"
	cursor := t.Query.Get("cursor")
	if cursor != "" {
		path += "?" + url.Values{"cursor": {cursor}}.Encode()
	}
	inbox, err := getJSON[v1.Inbox](ctx, in.API, path)
	if p := sourceAPIError(err); p != nil && p.Status == http.StatusNotFound {
		// rela answers 404 when realtime (and so every channel) is off. The
		// page says so instead of failing, like the SPA's empty inbox.
		pg := &halyard.Page{Title: T(ctx, "Inbox"), Blocks: []halyard.Block{
			noteBlock("off", T(ctx, "The inbox is empty: this server has no channels.")),
		}}
		return Built{Page: withSide(pg, t)}, nil
	}
	if err != nil {
		return Built{}, ReadError(err)
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	p := &halyard.Page{Title: T(ctx, "Inbox"), Lens: vocab.TypeTableV1, Blocks: []halyard.Block{},
		Props: vocab.TableV1{Columns: []vocab.Column{
			{Field: "entity", Label: T(ctx, "Entity")}, {Field: "channel", Label: T(ctx, "Channel")}, {Field: "detail", Label: T(ctx, "Detail")},
		}}.Encode()}
	if inbox.NextCursor != "" {
		p.Actions = append(p.Actions, pageNav("more", T(ctx, "Next"), viewPath(t, url.Values{"cursor": {inbox.NextCursor}}, "inbox")))
	}
	if cursor != "" {
		p.Actions = append(p.Actions, pageNav("first", T(ctx, "Inbox"), viewPath(t, nil, "inbox")))
	}
	reads := map[string]channelRef{}
	open := func(id string, c v1.InboxChannel, seq int64) {
		to := entityHref(c.EntityType, c.Anchor)
		if id := in.Sail.ItemScreen(c.EntityType); id != "" {
			for _, tab := range in.Sail.Screens[id].Tabs {
				if tab.Item == "channels" {
					to = viewPath(Target{}, nil, "screen", id, c.Anchor, tab.ID)
					break
				}
			}
		}
		to += "?channel=" + url.QueryEscape(channelKey(c))
		if seq > 0 {
			to += "&seq=" + strconv.FormatInt(seq, 10)
		}
		p.Actions = append(p.Actions, navAction("open:"+id, T(ctx, "Open"), id, inSpace(t.Space, to)))
	}
	row := func(id string, c v1.InboxChannel, detail, tone string) {
		r := rec{Tone: tone, Fields: []baseline.Field{
			{Field: "entity", Label: T(ctx, "Entity"), Value: orStr(c.AnchorTitle, c.Anchor)},
			{Field: "channel", Label: T(ctx, "Channel"), Value: orStr(c.Title, orStr(c.Name, c.Type))},
			{Field: "detail", Label: T(ctx, "Detail"), Value: detail},
		}}
		p.Blocks = append(p.Blocks, halyard.Block{ID: id, Type: vocab.TypeRecordV1,
			Label: orStr(c.AnchorTitle, c.Anchor), Props: r.props(), Decor: r.decor()})
	}
	group := func(id, label string, first int, count int) {
		if first >= len(p.Blocks) {
			return
		}
		p.Markup = append(p.Markup, halyard.Markup{ID: id, Kind: vocab.TypeGroupV1, Label: label,
			Start: p.Blocks[first].ID, End: p.Blocks[len(p.Blocks)-1].ID, Props: vocab.GroupV1{Count: int64(count)}.Encode()})
	}
	first := len(p.Blocks)
	for i, e := range inbox.Entries {
		id := "waiting:" + strconv.Itoa(i)
		detail := orStr(e.Session.Label, e.Session.State)
		if e.Message != nil {
			b := (&channelPage{}).channelMessage(ctx, *e.Message)
			if text := stringValue(b.Props["text"]); text != "" {
				detail += " · " + clipRunes(text, 320)
			}
		}
		row(id, e.Channel, detail, vocab.ToneWarning)
		seq := e.Session.Cause
		if seq == 0 {
			seq = e.LastSeq
		}
		open(id, e.Channel, seq)
	}
	decisions := inboxDecisions(ctx, in, p, schema, inbox.Entries)
	group("waiting", T(ctx, "Waiting for you"), first, countOr(inbox.Count, len(inbox.Entries)))
	first = len(p.Blocks)
	for i, m := range inbox.Mentions {
		id := "mention:" + strconv.Itoa(i)
		by := orStr(m.Author.User, T(ctx, "someone"))
		detail := Tf(ctx, "Mentioned by %s", by)
		if m.Kind == "reply" {
			detail = T(ctx, "Reply") + " · " + by
		}
		row(id, m.Channel, detail, vocab.ToneActive)
		open(id, m.Channel, m.Seq)
	}
	group("mentions", T(ctx, "Mentions"), first, countOr(inbox.MentionCount, len(inbox.Mentions)))
	first = len(p.Blocks)
	for i, u := range inbox.UnreadChannels {
		id := "unread:" + strconv.Itoa(i)
		row(id, u.Channel, T(ctx, "Unread")+" · "+strconv.Itoa(u.Unread), "")
		open(id, u.Channel, u.Seq)
		if d, ok := schema.Entities[u.Channel.EntityType]; ok && d.Plural != "" {
			reads[id] = channelRef{plural: d.Plural, c: u.Channel, seq: u.LastSeq}
		}
	}
	group("unread", T(ctx, "Unread"), first, countOr(inbox.UnreadCount, len(inbox.UnreadChannels)))
	if len(p.Blocks) == 0 {
		p.Blocks = append(p.Blocks, noteBlock("empty", T(ctx, "Nothing waits for you.")))
	}
	if inbox.Degraded {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "degraded", Detail: T(ctx, "Some channels could not be read.")})
	}
	if len(reads) > 0 {
		if p.Classes == nil {
			p.Classes = map[string]halyard.Class{}
		}
		p.Classes["unread"] = halyard.Class{Actions: []string{"read"}}
		for i := range p.Blocks {
			if _, ok := reads[p.Blocks[i].ID]; ok {
				p.Blocks[i].Class = "unread"
			}
		}
		p.Actions = append(p.Actions, halyard.Action{ID: "read", Label: T(ctx, "Mark read"), Kind: halyard.KindSubmit,
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"class": "unread"}}}})
	}
	submit := func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		if c := decisions[s.Subject]; c != nil {
			o, err := c.submit(ctx, a, s)
			if err == nil && o != nil && o.Outcome == halyard.Stored {
				// A decision may remove this row while the compose task is open.
				o.To, o.Intent = viewPath(t, nil, "inbox"), "replace"
			}
			return o, err
		}
		r, ok := reads[s.Subject]
		if a.ID != "read" || !ok {
			return unknownSubject(langOf(ctx), s.Subject), nil
		}
		segs := []string{r.plural, r.c.Anchor, "_channels", r.c.Type}
		if r.c.Name != "" {
			segs = append(segs, r.c.Name)
		}
		segs = append(segs, "_read")
		body := map[string]int64{"seq": r.seq}
		if err := in.API.Do(ctx, http.MethodPut, apiPath(nil, segs...), body, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return Stored(s.Subject, nil), nil
	}
	b := Built{Page: withSide(p, t), Submit: submit}
	if cursor == "" {
		b.Live = []uihost.LiveSub{{Key: "inbox", Path: path}}
	}
	return b, nil
}

// channelRef is a channel an inbox row can mark read.
type channelRef struct {
	plural string
	c      v1.InboxChannel
	seq    int64
}

// channelKey is the channel's key in an entity page query, as the SPA
// writes it: "<type>/<name>", the name empty for cardinality one.
func channelKey(c v1.InboxChannel) string { return c.Type + "/" + c.Name }

func countOr(n *int, def int) int {
	if n != nil {
		return *n
	}
	return def
}
