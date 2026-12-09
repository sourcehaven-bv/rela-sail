package pages

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"
)

// Comments on a passage of the body (core 3.1, 6.4). The body's text@1
// carries one mark per open comment rela still finds in it, at the range
// rela resolves on every read. A quote gesture on the body starts a new
// comment on the selected passage: rela maps the displayed text back to
// the source, with the text around it to tell repeats apart.

const (
	// actQuote comments on a passage of the body.
	actQuote = "c:quote"
	// actThread opens the thread from a mark.
	actThread = "c:thread"
	// actMarkResolve resolves the comment of a mark.
	actMarkResolve = "c:mresolve"
	// markResolveClass is the class of a mark whose comment the user may
	// resolve.
	markResolveClass = "mk:resolve"
)

// commentMarkID is the mark id of comment id.
func commentMarkID(id string) string { return "cm:" + id }

// quoteStash holds the passage of a quote submit that still needs the
// comment, for the user, under a token the action form page names.
var quoteStash tokenStore[map[string]any]

// quotable reports whether the body takes comments on a passage: rela
// keeps comments for the entity and the page shows its current state.
func (ec *entityCtx) quotable() bool { return !ec.past && ec.hasComments }

// commentMarks are the marks of the open comments on a passage of the
// body. content is the body the block shows from and shown the text the
// block sends: content without a leading heading. rela's offsets are bytes
// of the stored body, so a body built from other content gets no marks.
func (ec *entityCtx) commentMarks(page *halyard.Page, content, shown string) []halyard.Mark {
	if content != ec.e.Content || !strings.HasSuffix(content, shown) {
		return nil
	}
	off := len(content) - len(shown)
	var out []halyard.Mark
	for _, c := range ec.comments {
		a := c.Anchor
		if len(out) == halyard.MaxMarks || c.Resolved || c.Detached || a.Kind != "text" ||
			a.Start == nil || a.End == nil || a.Segments != nil && len(*a.Segments) == 0 {

			continue
		}
		start, end := *a.Start-off, *a.End-off
		if start < 0 || end <= start || end > len(shown) || !utf8.RuneStart(shown[start]) ||
			end < len(shown) && !utf8.RuneStart(shown[end]) {

			continue
		}
		cs := utf8.RuneCountInString(shown[:start])
		m := halyard.Mark{ID: commentMarkID(c.ID), Start: cs, End: cs + utf8.RuneCountInString(shown[start:end]),
			Label: clipRunes(Tf(ec.in, "Comment by %s", c.Author), halyard.MaxMarkLabel)}
		if c.Editable {
			m.Class = markResolveClass
			page.Classes[markResolveClass] = halyard.Class{Actions: []string{actMarkResolve}}
		}
		out = append(out, m)
	}
	return out
}

// clipRunes is s cut to at most n code points.
func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// quoteActions are the quote gesture on the body and the actions on its
// marks.
func (ec *entityCtx) quoteActions() []halyard.Action {
	body := halyard.Target{ID: bodyBlock}
	quote := withForm(halyard.Action{ID: actQuote, Label: T(ec.in, "Comment on the passage"), Kind: halyard.KindSubmit,
		Scope:   halyard.Scope{Level: halyard.LevelGesture, Gesture: halyard.GestureQuote, Target: &body},
		Touches: []string{"content"}},
		formInput{Name: "quote", Label: T(ec.in, "Passage"), Type: "text", Required: true, MaxLength: halyard.MaxQuote},
		formInput{Name: "body", Label: T(ec.in, "Comment"), Type: "longtext", Format: formatMarkdown, Required: true,
			Suggest: mentionSuggest(ec.in.Target.Space)})
	thread := inSpace(ec.in.Target.Space, "/entity/"+url.PathEscape(ec.typ)+"/"+url.PathEscape(ec.addr)+"/comments")
	return []halyard.Action{
		quote,
		{ID: actThread, Label: T(ec.in, "Open the thread"), Kind: halyard.KindOpen, To: thread,
			Scope: halyard.Scope{Level: halyard.LevelMark, Target: &body}},
		{ID: actMarkResolve, Label: T(ec.in, "Resolve"), Kind: halyard.KindSubmit,
			Scope: halyard.Scope{Level: halyard.LevelMark, Target: &body}},
	}
}

// quoteSubmit comments on the passage of a quote submit. Without the
// comment it checks that rela can find the passage and asks for the
// comment on the action form page, which keeps the passage's context.
func (ec *entityCtx) quoteSubmit(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	l := langOf(ctx)
	invalid := func(detail string) *halyard.Outcome {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/quote", Subject: s.Subject, Detail: detail})
	}
	if path := action.QuoteProblem(s.Values); path != "" || len(s.Values) == 0 {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: cmpOr(path, "/values/quote"), Subject: s.Subject,
			Detail: T(l, "Select a passage of the description.")}), nil
	}
	tok := ""
	if ec.e.Versions != nil {
		tok = ec.e.Versions.Content
	}
	pre, refusal := tokensOf(l, []string{"content"}, map[string]string{"content": tok}, s)
	if refusal != nil {
		return refusal, nil
	}
	if t, ok := pre["content"]; ok && t != tok {
		return Refused(halyard.Problem{Code: halyard.CodeStale, Path: "/fields/content", Subject: s.Subject,
			Detail: T(l, "Changed by someone else.")}), nil
	}
	quote := strings.TrimSpace(stringValue(s.Values["quote"]))
	prefix, suffix := stringValue(s.Values["prefix"]), stringValue(s.Values["suffix"])
	sel := map[string]any{"quote": quote, "quote_prefix": prefix, "quote_suffix": suffix}
	body := stringValue(s.Values["body"])
	base := ec.commentWritePath()
	if strings.TrimSpace(body) == "" {
		var check struct {
			Anchorable bool `json:"anchorable"`
		}
		if err := ec.in.API.Do(ctx, http.MethodPost, base+"/resolve", sel, &check); err != nil {
			return WriteOutcome(l, s.Subject, err)
		}
		if !check.Anchorable {
			return invalid(T(l, "This passage cannot get a comment.")), nil
		}
		k := quoteStash.put(principalOf(ctx), map[string]any{"quote": quote, "prefix": prefix, "suffix": suffix})
		o := Refused(halyard.Problem{Code: halyard.CodeNeedsInput, Subject: s.Subject,
			Detail: T(l, "This action needs more input.")})
		o.To = actPath(ec.in.Target, actQuote, bodyBlock, "", "", "") + "&qk=" + url.QueryEscape(k)
		return o, nil
	}
	sel["kind"] = "text"
	err := ec.in.API.Do(ctx, http.MethodPost, base, map[string]any{"anchor": sel, "body": body}, nil)
	if p := sourceAPIError(err); p != nil && (p.Status == http.StatusBadRequest || p.Status == http.StatusUnprocessableEntity) {
		return invalid(T(l, "This passage cannot get a comment.")), nil
	}
	if err != nil {
		return WriteOutcome(l, s.Subject, err)
	}
	return &halyard.Outcome{Outcome: halyard.Stored}, nil
}
