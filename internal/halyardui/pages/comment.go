package pages

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// comment is one comment of rela's commentary layer.
type comment struct {
	ID        string        `json:"id"`
	Author    string        `json:"author"`
	CreatedAt string        `json:"created_at"`
	UpdatedAt string        `json:"updated_at,omitempty"`
	Anchor    commentAnchor `json:"anchor"`
	Body      string        `json:"body"`
	Resolved  bool          `json:"resolved"`
	Detached  bool          `json:"detached,omitempty"`
	Editable  bool          `json:"editable"`
	Deletable bool          `json:"deletable"`
}

type commentAnchor struct {
	Kind  string `json:"kind"`
	Ref   string `json:"ref"`
	Quote string `json:"quote,omitempty"`
	// Start and End are byte offsets into the stored body, which rela
	// resolves on every read, for a text anchor it still finds.
	Start *int `json:"start,omitempty"`
	End   *int `json:"end,omitempty"`
	// Segments split the range per Markdown block; an empty list means
	// nothing in it can be marked, as all of it is code.
	Segments *[]byteSpan `json:"segments,omitempty"`
}

// byteSpan is a [start, end) byte range of a body.
type byteSpan struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// readComments reads the thread of an entity. ok is false when rela has no
// comments for the type or the user may not read them.
func (ec *entityCtx) readComments(ctx context.Context) ([]comment, bool) {
	var out struct {
		Comments []comment `json:"comments"`
	}
	if err := ec.in.API.Do(ctx, http.MethodGet, commentsPath(ec.typ, ec.addr), nil, &out); err != nil {
		return nil, false
	}
	// The wire author may be a person key. Resolve it once per thread
	// before building both the messages and the quote markers.
	names := map[string]string{}
	for i, c := range out.Comments {
		if _, ok := names[c.Author]; !ok {
			names[c.Author] = ec.commentAuthor(ctx, c.Author)
		}
		out.Comments[i].Author = names[c.Author]
	}
	return out.Comments, true
}

// Read through the viewer's permissions. Do not expose a key when its
// record is unavailable or the schema gives it more than one possible type.
func (ec *entityCtx) commentAuthor(ctx context.Context, author string) string {
	unknown := T(ctx, "unknown")
	if author == "" {
		return unknown
	}
	plural := ""
	for _, def := range ec.schema.Entities {
		matches := func(prefix string) bool { return prefix != "" && strings.HasPrefix(author, prefix) }
		if !matches(def.IDPrefix) && !slices.ContainsFunc(def.IDPrefixes, matches) {
			continue
		}
		if plural != "" || def.Plural == "" {
			return unknown
		}
		plural = def.Plural
	}
	if plural == "" {
		return author
	}
	e, err := ec.in.Reads.Entity(ctx, plural, author, ec.in.Target.Read)
	if err != nil || e == nil || e.Title == "" || e.Title == author {
		return unknown
	}
	return e.Title
}

// commentBlockID is the block id of comment id.
func commentBlockID(id string) string { return "c:" + id }

// commentAnchors are the places a new comment can attach to: the
// properties on the page, then the headed sections.
func (ec *entityCtx) commentAnchors() []choice {
	var out []choice
	seen := map[string]bool{}
	add := func(value, label string) {
		if !seen[value] {
			seen[value] = true
			out = append(out, choice{Value: value, Label: label})
		}
	}
	for _, s := range ec.view.Sections {
		if s.Display == "properties" {
			for _, f := range s.Fields {
				if f.Property != "" {
					add("property:"+f.Property, f.Label)
				}
			}
		}
	}
	if p := ec.def.Primary; p != "" {
		add("property:"+p, propLabel(ec.def.Properties[p], p))
	}
	for _, s := range ec.view.Sections {
		if s.SectionID != "" {
			add("section:"+s.SectionID, cmpOr(s.Heading, s.SectionID))
		}
	}
	return out
}

// commentBlocks are the thread as message@1 blocks, oldest first, and the
// actions each one offers. The classes go on page.
func (ec *entityCtx) commentBlocks(page *halyard.Page, cs []comment) []halyard.Block {
	cs = slices.Clone(cs)
	slices.SortStableFunc(cs, func(a, b comment) int { return strings.Compare(a.CreatedAt, b.CreatedAt) })
	blocks := []halyard.Block{}
	for _, c := range cs {
		m := vocab.MessageV1{Author: vocab.Person{Name: c.Author}, At: c.CreatedAt, Text: c.Body, Markdown: c.Body,
			Edited: c.UpdatedAt != "" && c.UpdatedAt != c.CreatedAt, Reactions: []vocab.Reaction{}}
		if c.Anchor.Kind == "text" && !c.Resolved && !c.Detached {
			m.Mark = commentMarkID(c.ID)
		}
		label := c.Author
		if on := anchorLabel(c.Anchor); on != "" {
			label += " · " + T(ec.in, "On") + " " + on
		}
		tone := ""
		if c.Resolved {
			tone = vocab.ToneSuccess
			label += " (resolved)"
		}
		if c.Detached {
			tone = vocab.ToneWarning
			label += " (text no longer found)"
		}
		b := halyard.Block{ID: commentBlockID(c.ID), Type: vocab.TypeMessageV1, Label: label, Props: m.Encode(),
			Decor: toneDecor(tone)}
		if !ec.past {
			var acts []string
			if c.Editable {
				acts = append(acts, "c:edit", "c:resolve")
			}
			if c.Deletable {
				acts = append(acts, "c:delete")
			}
			if len(acts) > 0 {
				b.Class = "cm:" + strings.Join(acts, ",")
				page.Classes[b.Class] = halyard.Class{Actions: acts}
			}
		}
		blocks = append(blocks, b)
	}
	return blocks
}

func anchorLabel(a commentAnchor) string {
	switch a.Kind {
	case "property", "section":
		return a.Ref
	case "text":
		if a.Quote != "" {
			q := a.Quote
			if len([]rune(q)) > 40 {
				q = string([]rune(q)[:40]) + "..."
			}
			return "“" + q + "”"
		}
	}
	return ""
}

// commentActions are the post action, at scope, and the per-comment
// actions.
func (ec *entityCtx) commentActions(scope halyard.Scope) []halyard.Action {
	if ec.past {
		return nil
	}
	anchors := ec.commentAnchors()
	body := formInput{Name: "body", Label: T(ec.in, "Comment"), Type: "longtext", Format: formatMarkdown, Required: true,
		Suggest: mentionSuggest(ec.in.Target.Space)}
	post := halyard.Action{ID: "c:post", Label: T(ec.in, "Add comment"), Key: "c", Scope: scope, Kind: halyard.KindSubmit}
	switch {
	case scope.Level == halyard.LevelPage:
		// The thread's composer: one longtext input and a main action
		// (vocabulary 5.1). Its comment goes on the first anchor, the
		// default of the anchor input elsewhere.
		post.Weight = "main"
		post = pageForm(post, nil, body)
	case len(anchors) > 0:
		post = withForm(post, formInput{Name: "anchor", Label: T(ec.in, "On"), Type: "choice", Required: true,
			Value: anchors[0].Value, Choices: anchors}, body)
	default:
		post = withForm(post, body)
	}
	msg := func() halyard.Scope {
		return halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{
			Selector: map[string]string{"type": vocab.TypeMessageV1}}}
	}
	edit := body
	edit.FromProp = "markdown"
	return []halyard.Action{
		post,
		editForm(halyard.Action{ID: "c:edit", Label: T(ec.in, "Edit"), Scope: msg(), Kind: halyard.KindSubmit}, edit),
		{ID: "c:resolve", Label: T(ec.in, "Resolve or reopen"), Scope: msg(), Kind: halyard.KindSubmit},
		{ID: "c:delete", Label: T(ec.in, "Delete"), Weight: "danger", Confirm: T(ec.in, "Delete this comment?"), Scope: msg(), Kind: halyard.KindSubmit},
	}
}

// A related link lets a comment point to the rendered field without
// exposing a property key or guessing a DOM id in the client.
func linkCommentAnchor(pb *pageBuild, c comment) {
	a := c.Anchor
	for _, tab := range pb.tabs {
		for _, b := range tab.blocks {
			label := ""
			switch a.Kind {
			case "property":
				if b.Type == baseline.TypeInputV1 && b.Props["name"] == a.Ref {
					label = b.Label
				}
			case "section":
				if tab.id == "tab:"+a.Ref {
					label = tab.label
				}
			case "text":
				if b.ID == bodyBlock && !c.Detached {
					label = anchorLabel(a)
				}
			}
			if label != "" {
				pb.page.Links = append(pb.page.Links, halyard.Link{ID: "anchor:" + c.ID, Kind: baseline.TypeRelatedV1, From: commentBlockID(c.ID), To: b.ID, Label: label})
				return
			}
		}
	}
}

// commentsTab adds a Comments section, with the thread and its composer,
// when rela keeps comments for the type.
func (ec *entityCtx) commentsTab(ctx context.Context, pb *pageBuild) {
	if !ec.hasComments {
		return
	}
	cs := ec.comments
	t := tabBuild{id: commentsTab, label: T(ctx, "Comments"), count: int64(len(cs))}
	t.blocks = ec.commentBlocks(pb.page, cs)
	for _, c := range cs {
		linkCommentAnchor(pb, c)
	}
	if anchors := ec.commentAnchors(); !ec.past && len(anchors) > 0 {
		const id = "form:comment"
		blocks, forms := formBlocks(id, T(ctx, "Comment"), nil, nil, []formInput{
			{Name: "body", Type: "text", Label: T(ctx, "Comment"), Placeholder: T(ctx, "Add a comment…"), Required: true},
			{Name: "anchor", Type: "choice", Label: T(ctx, "On"), Choices: anchors, Value: anchors[0].Value, Required: true},
		})
		t.blocks = append(t.blocks, blocks...)
		t.forms = forms
		pb.page.Actions = append(pb.page.Actions, halyard.Action{ID: "c:quick", Kind: halyard.KindSubmit, Label: T(ctx, "Send"), Form: id, Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: id}}})
	} else if len(t.blocks) == 0 {
		t.blocks = []halyard.Block{emptyBlock(langOf(ctx), commentsTab, T(ctx, "No comments yet"))}
	}
	pb.tabs = append(pb.tabs, t)
	pb.page.Actions = append(pb.page.Actions, ec.commentActions(halyard.Scope{Level: halyard.LevelMarkup,
		Target: &halyard.Target{ID: commentsTab}})...)
}

// buildComments is the thread page of an entity: thread@1 with the
// comments, live with the entity view.
func buildComments(ctx context.Context, in Input) (Built, error) {
	ec, err := loadEntity(ctx, in, in.Args["type"], in.Args["id"])
	if err != nil {
		return Built{}, err
	}
	cs, ok := ec.readComments(ctx)
	if !ok {
		return Built{}, server.ErrNotFound
	}
	ec.comments = cs
	p := &halyard.Page{Title: Tf(ec.in, "Comments: %s", ec.title()), Lens: vocab.TypeThreadV1, Classes: map[string]halyard.Class{}}
	p.Blocks = ec.commentBlocks(p, cs)
	p.Actions = append(p.Actions, ec.commentActions(halyard.Scope{Level: halyard.LevelPage})...)
	p.Actions = append(p.Actions, halyard.Action{Kind: halyard.KindOpen, ID: "entity", Label: ec.title(),
		Scope: halyard.Scope{Level: halyard.LevelPage}, To: EntityPath(ec.in, ec.typ, ec.addr)})
	b := Built{Page: p, Submit: (&entitySubmit{ec: ec}).submit}
	if !ec.past {
		b.Live = []uihost.LiveSub{
			{Key: "comments", Path: commentsPath(ec.typ, ec.addr)},
			{Key: "view", Path: entityViewPath(ec.typ, ec.addr, in.Target.Read)},
		}
	}
	return b, nil
}

// commentWritePath is the comments path of the face on screen.
func (ec *entityCtx) commentWritePath() string { return commentsPath(ec.typ, ec.writeAddr()) }

// commentSubmit performs the comment actions.
func (ec *entityCtx) commentSubmit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	base := ec.commentWritePath()
	body, _ := s.Values["body"].(string)
	switch a.ID {
	case actQuote:
		return ec.quoteSubmit(ctx, s)
	case "c:post", "c:quick":
		if strings.TrimSpace(body) == "" {
			return errBadValue(langOf(ctx), s.Subject, "body", errEmptyText), nil
		}
		anchor := stringValue(s.Values["anchor"])
		if _, sent := s.Values["anchor"]; !sent && len(ec.commentAnchors()) > 0 {
			anchor = ec.commentAnchors()[0].Value
		}
		kind, ref, ok := strings.Cut(anchor, ":")
		if !ok || !slices.ContainsFunc(ec.commentAnchors(), func(c choice) bool {
			return c.Value == kind+":"+ref
		}) {

			return errBadValue(langOf(ctx), s.Subject, "anchor", errNoChoice), nil
		}
		req := map[string]any{"anchor": map[string]string{"kind": kind, "ref": ref}, "body": body}
		if err := ec.in.API.Do(ctx, http.MethodPost, base, req, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored}, nil
	}
	c, ok := ec.commentOf(s.Subject)
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeNotFound, Subject: s.Subject, Detail: T(ctx, "No such comment.")}), nil
	}
	path := base + "/" + url.PathEscape(c.ID)
	var err error
	switch a.ID {
	case "c:edit":
		if strings.TrimSpace(body) == "" {
			return errBadValue(langOf(ctx), s.Subject, "body", errEmptyText), nil
		}
		err = ec.in.API.Do(ctx, http.MethodPatch, path, map[string]any{"body": body}, nil)
	case "c:resolve", actMarkResolve:
		err = ec.in.API.Do(ctx, http.MethodPatch, path, map[string]any{"resolved": !c.Resolved}, nil)
	case "c:delete":
		err = ec.in.API.Do(ctx, http.MethodDelete, path, nil, nil)
	default:
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
			Detail: T(ctx, "This action is not available.")}), nil
	}
	if err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return &halyard.Outcome{Outcome: halyard.Stored}, nil
}

// commentOf finds the comment of block id among those the build read.
func (ec *entityCtx) commentOf(block string) (comment, bool) {
	for _, c := range ec.comments {
		if commentBlockID(c.ID) == block || commentMarkID(c.ID) == block {
			return c, true
		}
	}
	return comment{}, false
}
