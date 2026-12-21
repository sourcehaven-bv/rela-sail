package pages

import (
	"strings"
	"testing"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

func TestInboxChannel(t *testing.T) {
	const base = "/api/v1/tickets/T-1/_channels/chat"
	const path = "/entity/ticket/T-1?channel=chat%2F&seq=7"
	head := &v1.ChannelHead{Channel: v1.Channel{Type: "chat", LastSeq: 9, Read: &v1.ChannelRead{Unread: 2}}}
	mt := v1.ChannelMessageTypeSchema{Name: "text", Persist: "log", Reply: true, Properties: []v1.ChannelPropertySchema{{Name: "body", Type: "markdown", Required: true}}}
	message := v1.Message{Seq: 7, Type: "text", At: "2026-12-16T12:00:00Z", Props: map[string]any{"body": "**hi**"}}
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		base:                       head,
		"/api/v1/_schema/channels": v1.ChannelSchema{ChannelTypes: []v1.ChannelTypeSchema{{Name: "chat", MessageTypes: []v1.ChannelMessageTypeSchema{mt}}}},
		base + "/messages?after=6": v1.MessagePage{Messages: []v1.Message{message}},
	}}
	b := build(t, api, &v1.Config{}, path)
	for _, id := range []string{"before", "after", "latest", "read"} {
		if act(b.Page, id) == nil {
			t.Errorf("missing %s", id)
		}
	}
	if act(b.Page, "post:text") != nil || act(b.Page, "message:7:@reply") != nil {
		t.Fatal("reader can post")
	}
	if len(b.Live) == 0 || b.Live[0].Path != base {
		t.Fatal(b.Live)
	}
	head.Actions.Post = []string{"text"}
	message.Actions = []string{"edit", "delete"}
	api.gets[base+"/messages?after=6"] = v1.MessagePage{Messages: []v1.Message{message}}
	b = build(t, api, &v1.Config{}, path)
	for _, id := range []string{"post:text", "message:7:edit", "message:7:delete", "message:7:@reply"} {
		if act(b.Page, id) == nil {
			t.Errorf("missing %s", id)
		}
	}
	out := submitOn(t, b, halyard.Submit{Action: "message:7:@reply", Subject: "message:7", Values: map[string]any{"body": "hello"}})
	if out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0].path != base+"/messages" || !strings.Contains(api.writes[0].body, `"reply_to":7`) {
		t.Fatal(out, api.writes)
	}
}

func TestChannelChoices(t *testing.T) {
	const base = "/api/v1/tickets/T-1/_channels/chat"
	const path = "/entity/ticket/T-1/channels?channel=chat%2F"
	head := &v1.ChannelHead{Channel: v1.Channel{Type: "chat", State: "open", LastSeq: 1, Session: &v1.ChannelSession{Generation: 5, Cause: 1}}}
	head.Actions.Post = []string{"answer"}
	ask := v1.ChannelMessageTypeSchema{Name: "ask", Choices: &v1.ChannelChoicesSchema{From: "options", Label: "name", Answer: "answer", Into: "value", Other: true}}
	answer := v1.ChannelMessageTypeSchema{Name: "answer", Persist: "log", Properties: []v1.ChannelPropertySchema{{Name: "value", Type: "string"}}}
	message := v1.Message{Seq: 1, Rev: 2, Type: "ask", At: "2026-12-16T12:00:00Z", Props: map[string]any{"options": []any{map[string]any{"name": "Yes"}, map[string]any{"name": "Yes"}}}}
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		base:                       head,
		"/api/v1/_schema/channels": v1.ChannelSchema{ChannelTypes: []v1.ChannelTypeSchema{{Name: "chat", MessageTypes: []v1.ChannelMessageTypeSchema{ask, answer}}}},
		base + "/messages":         v1.MessagePage{Messages: []v1.Message{message}},
	}}
	b := build(t, api, &v1.Config{}, path)
	const id = "message:1:choice:2:0:5"
	if a := act(b.Page, id); a == nil || a.Label != "Yes" || act(b.Page, "message:1:choice:2:1:5") != nil || act(b.Page, "message:1:choice:2:other:5") == nil {
		t.Fatal(b.Page.Actions)
	}
	out := submitOn(t, b, halyard.Submit{Action: id, Subject: "message:1"})
	if out.Outcome != halyard.Stored || len(api.writes) != 1 || api.writes[0].body != `{"expect_generation":5,"props":{"value":"Yes"},"reply_to":1,"type":"answer"}` {
		t.Fatal(out, api.writes)
	}
	head.Channel.Session.Generation++
	b = build(t, api, &v1.Config{}, path)
	if act(b.Page, id) != nil {
		t.Fatal("old answer still available")
	}
	head.Channel.Asked = []v1.ChannelAsked{{Seq: 1, AnswerType: "answer", Answers: 1}}
	b = build(t, api, &v1.Config{}, path)
	if act(b.Page, "message:1:choice:2:0:6") != nil {
		t.Fatal("already answered")
	}
}

func TestChannelFiles(t *testing.T) {
	const base = "/api/v1/tickets/T-1/_channels/chat/ops"
	api := &fakeAPI{schema: navSchema(), gets: map[string]any{
		base:                       v1.ChannelHead{Channel: v1.Channel{Type: "chat", Name: "ops"}},
		"/api/v1/_schema/channels": v1.ChannelSchema{},
		base + "/messages?after=1": v1.MessagePage{Messages: []v1.Message{{Seq: 2, Files: []v1.MessageFile{{ID: "xyz", Name: "one.txt"}}}, {Seq: 3, Files: []v1.MessageFile{{ID: "abc", Name: "two.txt"}}}}},
	}}
	b := build(t, api, &v1.Config{}, "/entity/ticket/T-1/channels?channel=chat%2Fops&files=2")
	dl := act(b.Page, "dl:file:0")
	if dl == nil || dl.Kind != vocab.TypeDownloadV1 || dl.Scope.Target == nil || dl.Scope.Target.ID != "file:0" || b.Page.Blocks[1].Label != "one.txt" ||
		!strings.Contains(valueText(dl.Props), "/channel/tickets/T-1/chat/ops/2/xyz") || dl.Props["name"] != "one.txt" {
		t.Fatal(b.Page.Actions)
	}
}
