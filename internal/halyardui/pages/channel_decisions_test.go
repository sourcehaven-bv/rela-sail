package pages

import (
	"strings"
	"testing"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

func TestWaitingDecisions(t *testing.T) {
	ch := v1.InboxChannel{Anchor: "T-1", EntityType: "ticket", Type: "review", Name: "ops", State: "open"}
	entries := []v1.ChannelSessionTransition{
		{MessageType: "answer", Entry: 0, Button: &v1.ChannelSessionButton{Label: "Approve", Props: map[string]any{"result": "approved"}, Style: "primary"}},
		{MessageType: "answer", Entry: 1, Button: &v1.ChannelSessionButton{Label: "Reject", Props: map[string]any{"result": "rejected"}}},
	}
	allowed := v1.InboxActions{Post: []string{"answer"}, Transitions: []string{"answer"}, Entries: []v1.ChannelEntryRef{{MessageType: "answer", Entry: 0}}}
	entry := v1.InboxEntry{Channel: ch, Session: v1.InboxSession{Cause: 3, Generation: 7, Transitions: entries}, Actions: allowed, LastSeq: 9,
		Message: &v1.Message{Seq: 3, Type: "plan", Props: map[string]any{"text": "Ready?"}}}
	inbox := &v1.Inbox{Entries: []v1.InboxEntry{entry}, NextCursor: "a+b", UnreadChannels: []v1.InboxUnread{{Channel: ch, LastSeq: 9}}}
	mt := v1.ChannelMessageTypeSchema{Name: "answer", Label: "Answer", Properties: []v1.ChannelPropertySchema{{Name: "result", Type: "string"}}}
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		"/api/v1/_inbox":              inbox,
		"/api/v1/_inbox?cursor=a%2Bb": v1.Inbox{},
		"/api/v1/_schema/channels":    v1.ChannelSchema{ChannelTypes: []v1.ChannelTypeSchema{{Name: "review", MessageTypes: []v1.ChannelMessageTypeSchema{mt}}}},
	}}
	b := build(t, api, &v1.Config{}, "/s/x/inbox")
	if a := act(b.Page, "open:waiting:0"); a == nil || !strings.HasSuffix(a.To, "&seq=3") {
		t.Fatal(a)
	}
	if !strings.Contains(valueText(b.Page.Blocks[0].Props), "Ready?") {
		t.Fatal(b.Page.Blocks)
	}
	if a := act(b.Page, "more"); a == nil || a.To != "/s/x/inbox?cursor=a%2Bb" {
		t.Fatal(a)
	}
	var approve string
	for _, a := range b.Page.Actions {
		switch a.Label {
		case "Approve":
			approve = a.ID
			if a.Confirm == "" || a.Weight != "main" {
				t.Fatal(a)
			}
		case "Reject":
			t.Fatal("unavailable entry offered")
		}
	}
	if approve == "" || act(b.Page, "read") == nil {
		t.Fatal(b.Page.Actions)
	}
	out := submitOn(t, b, halyard.Submit{Action: approve, Subject: "waiting:0"})
	if out.Outcome != halyard.Stored || out.To != "/s/x/inbox" || len(api.writes) != 1 || api.writes[0].path != "/api/v1/tickets/T-1/_channels/review/ops/messages" || api.writes[0].body != `{"expect_generation":7,"props":{"result":"approved"},"type":"answer"}` {
		t.Fatal(out, api.writes)
	}
	inbox.Entries[0].Channel.Anchor = "T-2"
	b = build(t, api, &v1.Config{}, "/s/x/inbox")
	if act(b.Page, approve) != nil {
		t.Fatal("decision followed row index")
	}
	inbox.Entries[0] = entry
	inbox.Entries[0].Session.Generation++
	b = build(t, api, &v1.Config{}, "/s/x/inbox")
	if act(b.Page, approve) != nil {
		t.Fatal("decision followed session change")
	}
	b = build(t, api, &v1.Config{}, "/s/x/inbox?cursor=a%2Bb")
	if len(b.Live) != 0 || act(b.Page, "first") == nil {
		t.Fatal(b.Live, b.Page.Actions)
	}
}
