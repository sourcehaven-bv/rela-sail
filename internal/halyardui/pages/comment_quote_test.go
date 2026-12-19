package pages

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// quoteFake is the entity fake with a body that opens with a heading and
// holds a two-byte character, and comments on passages of it.
func quoteFake(cs []comment) *entityFakeAPI {
	f := newFakeAPI()
	e := testEntity()
	e.Content = "## Plan\n\nThe café token expires."
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return testView(e), nil
	}
	f.handlers["GET /api/v1/_comments/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return map[string]any{"comments": cs}, nil
	}
	return f
}

func span(start, end int, segs ...byteSpan) commentAnchor {
	return commentAnchor{Kind: "text", Quote: "token", Start: &start, End: &end, Segments: &segs}
}

// TestBody_CommentMarks pins the marks of comments on passages (core 3.1):
// rela's byte offsets into the stored body become code point offsets into
// the shown text, after the heading the block label takes; resolved,
// detached and all-code comments get none; only a comment the user may
// resolve gets the resolve class.
func TestBody_CommentMarks(t *testing.T) {
	whole := span(19, 24, byteSpan{19, 24})
	code := span(19, 24)
	code.Segments = &[]byteSpan{}
	split := span(17, 24, byteSpan{17, 24})
	f := quoteFake([]comment{
		{ID: "k1", Author: "ann", Anchor: whole, Editable: true},
		{ID: "k2", Author: "bob", Anchor: whole, Resolved: true},
		{ID: "k3", Author: "bob", Anchor: whole, Detached: true},
		{ID: "k4", Author: "bob", Anchor: code},
		{ID: "k5", Author: "cor", Anchor: whole},
		{ID: "k6", Author: "cor", Anchor: split},
		{ID: "k7", Author: "cor", Anchor: commentAnchor{Kind: "property", Ref: "status"}},
	})
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	body := block(b.Page, bodyBlock)
	if body.Props["text"] != "The café token expires." {
		t.Fatalf("body text = %q", body.Props["text"])
	}
	for id, want := range map[string]string{"c:k1": "cm:k1", "c:k2": "", "c:k7": ""} {
		msg := block(b.Page, id)
		if msg == nil || msg.Props["mark"] != want {
			t.Fatalf("expected %s to reference %q, got %+v", id, want, msg)
		}
	}
	ms := halyard.Marks(body)
	if len(ms) != 2 || ms[0].ID != "cm:k1" || ms[0].Start != 9 || ms[0].End != 14 || ms[0].Label != "Comment by ann" ||
		ms[0].Class != markResolveClass || ms[1].ID != "cm:k5" || ms[1].Class != "" {

		t.Fatalf("marks = %+v", ms)
	}
	if a := actionByID(b.Page, actThread); a == nil || a.To != "/entity/ticket/TKT-1/comments" {
		t.Errorf("thread action = %+v", a)
	}
	f.handlers["PATCH /api/v1/_comments/ticket/TKT-1/k1"] = func(url.Values, map[string]any) (any, error) { return nil, nil }
	out := submit(t, ctx, b, halyard.Submit{Action: actMarkResolve, Subject: "cm:k1"})
	if c := f.last("PATCH", "/api/v1/_comments/ticket/TKT-1/k1"); out.Outcome != halyard.Stored || json0(c.body) != `{"resolved":true}` {
		t.Errorf("resolve from mark = %+v", out)
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: actMarkResolve, Subject: "cm:k5"}); out.Refused[0].Code != halyard.CodeUnknownAction {
		t.Errorf("resolve of another's comment = %+v", out)
	}
	// An earlier state has no marks and no quote gesture.
	past := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1?as_of=2026-01-01")
	if pb := block(past.Page, bodyBlock); len(pb.Marks) != 0 || actionByID(past.Page, actQuote) != nil {
		t.Errorf("past body = %+v", pb)
	}
}

// TestBody_QuoteComment pins the quote gesture (core 6.4): without values
// it asks for input; a passage rela cannot find is invalid; a passage
// without the comment is kept for the user while the action form asks
// for it; a changed body is stale; the comment goes to rela as a text
// anchor with the text around the passage.
func TestBody_QuoteComment(t *testing.T) {
	f := quoteFake([]comment{})
	anchorable := true
	f.handlers["POST /api/v1/_comments/ticket/TKT-1/resolve"] = func(_ url.Values, body map[string]any) (any, error) {
		return map[string]any{"anchorable": anchorable && body["quote"] == "token"}, nil
	}
	f.handlers["POST /api/v1/_comments/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) { return nil, nil }
	ctx := WithPrincipal(context.Background(), "user:ann")
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	a := actionByID(b.Page, actQuote)
	if a == nil || a.Scope.Level != halyard.LevelGesture || a.Scope.Gesture != halyard.GestureQuote ||
		!strings.Contains(strings.Join(b.Page.Classes[bodyBlock].Actions, ","), actQuote) {

		t.Fatalf("quote action = %+v, class %+v", a, b.Page.Classes[bodyBlock])
	}
	pre := map[string]string{"content": "vc"}
	if out := submit(t, ctx, b, halyard.Submit{Action: actQuote, Subject: bodyBlock, Preconditions: pre}); out.Refused[0].Code != halyard.CodeNeedsInput {
		t.Errorf("twin without a selection = %+v", out)
	}
	sel := map[string]any{"quote": "token", "prefix": "The café ", "suffix": " expires."}
	stale := submit(t, ctx, b, halyard.Submit{Action: actQuote, Subject: bodyBlock, Values: sel,
		Preconditions: map[string]string{"content": "old"}})
	if stale.Refused[0].Code != halyard.CodeStale {
		t.Errorf("quote of a changed body = %+v", stale)
	}
	gone := submit(t, ctx, b, halyard.Submit{Action: actQuote, Subject: bodyBlock, Preconditions: pre,
		Values: map[string]any{"quote": "nowhere"}})
	if gone.Refused[0].Code != halyard.CodeInvalid || gone.Refused[0].Path != "/values/quote" {
		t.Errorf("quote rela cannot find = %+v", gone)
	}
	long := submit(t, ctx, b, halyard.Submit{Action: actQuote, Subject: bodyBlock, Preconditions: pre,
		Values: map[string]any{"quote": "token", "prefix": strings.Repeat("x", 33)}})
	if long.Refused[0].Code != halyard.CodeInvalid || long.Refused[0].Path != "/values/prefix" {
		t.Errorf("prefix over the bound = %+v", long)
	}
	ask := submit(t, ctx, b, halyard.Submit{Action: actQuote, Subject: bodyBlock, Values: sel, Preconditions: pre})
	if ask.Refused[0].Code != halyard.CodeNeedsInput || !strings.Contains(ask.To, "qk=") {
		t.Fatalf("quote without the comment = %+v", ask)
	}
	// Another user cannot open the held passage.
	r, _ := New(f)
	tg, _ := ParseTarget(ask.To)
	if _, err := r.Build(WithPrincipal(context.Background(), "user:eve"), testConfig(), tg); err == nil {
		t.Error("another user opened the held passage")
	}
	form := formBuild(t, f, testConfig(), ctx, ask.To)
	if q := inputValue(form.Page, "quote"); q != "token" {
		t.Fatalf("action form passage = %q, blocks %+v", q, form.Page.Blocks)
	}
	out := submit(t, ctx, form, halyard.Submit{Action: actQuote, Subject: actFormID, Preconditions: pre,
		Values: map[string]any{"quote": "token", "body": "Which token?"}})
	c := f.last("POST", "/api/v1/_comments/ticket/TKT-1")
	if out.Outcome != halyard.Stored || json0(c.body) != `{"anchor":{"kind":"text","quote":"token","quote_prefix":"The café ",`+
		`"quote_suffix":" expires."},"body":"Which token?"}` {

		t.Errorf("comment = %+v, body %s", out, json0(c.body))
	}
	f.handlers["POST /api/v1/_comments/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return nil, &source.APIError{Status: 422}
	}
	out = submit(t, ctx, b, halyard.Submit{Action: actQuote, Subject: bodyBlock, Preconditions: pre,
		Values: map[string]any{"quote": "token", "body": "Hi"}})
	if out.Refused[0].Code != halyard.CodeInvalid || out.Refused[0].Path != "/values/quote" {
		t.Errorf("rela refusing the anchor = %+v", out)
	}
}

// inputValue is the value of the input block named name on p.
func inputValue(p *halyard.Page, name string) any {
	for _, b := range p.Blocks {
		if b.Type == "halyard.input@1" && b.Props["name"] == name {
			return b.Props["value"]
		}
	}
	return nil
}

// TestComment_TwoFaces pins that a comment write names the face on screen.
// rela answers face_required to a bare id on an entity with a draft and a
// published face, so the post, the quote and the per-comment actions go to
// the draft when the page shows the draft, and to the published face when
// the page names it.
func TestComment_TwoFaces(t *testing.T) {
	ambiguous := func(url.Values, map[string]any) (any, error) {
		return nil, &source.APIError{Status: http.StatusUnprocessableEntity, Code: "face_required", Title: "Address one face"}
	}
	ok := func(url.Values, map[string]any) (any, error) { return nil, nil }
	for _, tc := range []struct{ page, face string }{
		{"/entity/ticket/TKT-1", "draft"},
		{"/entity/ticket/TKT-1@published", "published"},
	} {
		t.Run(tc.face, func(t *testing.T) {
			f := quoteFake([]comment{{ID: "k1", Author: "ann", Editable: true, Deletable: true,
				Anchor: commentAnchor{Kind: "property", Ref: "status"}}})
			addr := strings.TrimPrefix(tc.page, "/entity/ticket/")
			e := testEntity()
			e.Content = "## Plan\n\nThe café token expires."
			e.Self = "/api/v1/tickets/TKT-1@" + tc.face
			view := func(url.Values, map[string]any) (any, error) { return testView(e), nil }
			f.handlers["GET /api/v1/_views/ticket/"+addr] = view
			f.handlers["GET /api/v1/_comments/ticket/"+addr] = f.handlers["GET /api/v1/_comments/ticket/TKT-1"]
			f.handlers["GET /api/v1/tickets/"+addr+"/_presence"] = f.handlers["GET /api/v1/tickets/TKT-1/_presence"]
			base := "/api/v1/_comments/ticket/TKT-1"
			faced := base + "@" + tc.face
			for _, m := range []string{"POST ", "PATCH ", "DELETE "} {
				for _, p := range []string{base, base + "/resolve", base + "/k1"} {
					f.handlers[m+p] = ambiguous
				}
			}
			f.handlers["POST "+faced] = ok
			f.handlers["PATCH "+faced+"/k1"] = ok
			f.handlers["POST "+faced+"/resolve"] = func(url.Values, map[string]any) (any, error) {
				return map[string]any{"anchorable": true}, nil
			}
			ctx := WithPrincipal(context.Background(), "user:ann")
			b := entityBuild(t, f, testConfig(), ctx, tc.page)
			pre := map[string]string{"content": "vc"}
			sel := map[string]any{"quote": "token", "prefix": "The café ", "suffix": " expires."}
			if out := submit(t, ctx, b, halyard.Submit{Action: actQuote, Subject: bodyBlock, Values: sel,
				Preconditions: pre}); out.Refused[0].Code != halyard.CodeNeedsInput {

				t.Errorf("quote check = %+v", out)
			}
			sel["body"] = "Which token?"
			if out := submit(t, ctx, b, halyard.Submit{Action: actQuote, Subject: bodyBlock, Values: sel,
				Preconditions: pre}); out.Outcome != halyard.Stored {

				t.Errorf("quote comment = %+v", out)
			}
			if out := submit(t, ctx, b, halyard.Submit{Action: "c:post", Subject: commentsTab,
				Values: map[string]any{"anchor": "property:status", "body": "Why?"}}); out.Outcome != halyard.Stored {

				t.Errorf("post = %+v", out)
			}
			if out := submit(t, ctx, b, halyard.Submit{Action: "c:resolve", Subject: "c:k1"}); out.Outcome != halyard.Stored {
				t.Errorf("resolve = %+v", out)
			}
		})
	}
}
