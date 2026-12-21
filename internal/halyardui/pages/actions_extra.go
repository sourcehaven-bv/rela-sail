package pages

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
)

// actionResponse is rela's answer to POST /_action/{id}.
type actionResponse struct {
	Redirect    string    `json:"redirect,omitempty"`
	Message     string    `json:"message,omitempty"`
	MessageType string    `json:"message_type,omitempty"`
	Error       string    `json:"error,omitempty"`
	Proposal    *proposal `json:"proposal,omitempty"`
}

// proposal is what an `llm:` action proposes for one entity. It wrote
// nothing; the user reviews it on a review page.
type proposal struct {
	Entity string            `json:"entity"`
	Title  string            `json:"title,omitempty"`
	Set    []proposedSet     `json:"set"`
	Relate []proposedRelate  `json:"relate"`
	Create []json0RawMessage `json:"create,omitempty"`
	Model  string            `json:"model,omitempty"`
}

type proposedSet struct {
	Property string `json:"property"`
	Current  any    `json:"current"`
	Proposed any    `json:"proposed"`
}

type proposedRelate struct {
	Relation string `json:"relation"`
	To       string `json:"to"`
	ToType   string `json:"to_type"`
	ToTitle  string `json:"to_title"`
}

// reviewItem is a stored proposal and the entity it is about.
type reviewItem struct {
	typ, addr, label string
	p                proposal
}

// proposals holds the proposals waiting for review, bound to the principal
// that asked for them.
var proposals tokenStore[reviewItem]

// runConfigured runs configured action id on the entity. A redirect opens
// its path, a message comes back as a warning, a proposal opens the review
// page.
func (ec *entityCtx) runConfigured(ctx context.Context, id string, s *halyard.Submit) (*halyard.Outcome, error) {
	cfg := ec.in.Config.Actions[id]
	body := map[string]string{"entity_id": ec.writeAddr(), "entity_type": ec.typ}
	var res actionResponse
	if err := ec.in.API.Do(ctx, http.MethodPost, apiV1+"_action/"+url.PathEscape(id), body, &res); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	if res.Error != "" {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Subject: s.Subject, Detail: res.Error}), nil
	}
	out := &halyard.Outcome{Outcome: halyard.Stored}
	if res.Message != "" {
		out.Warnings = append(out.Warnings, halyard.Problem{Code: cmp.Or(res.MessageType, "info"),
			Subject: s.Subject, Detail: res.Message})
	}
	if res.Proposal != nil {
		label := cmp.Or(cfg.Label, humanize(id))
		tok := proposals.put(principalOf(ctx), reviewItem{typ: ec.typ, addr: ec.addr, label: label, p: *res.Proposal})
		out.To, out.Intent = inSpace(ec.in.Target.Space, "/review/"+url.PathEscape(tok)), "task"
		return out, nil
	}
	if to, ok := relativePath(res.Redirect); ok {
		out.To = to
	}
	return out, nil
}

// relativePath reports whether p is a server path a navigation may open
// (core 10.1 rules: a leading `/`, no `//`, no control characters).
func relativePath(p string) (string, bool) {
	if p == "" || len(p) > maxPathBytes || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") ||
		strings.ContainsAny(p, "\\#") {

		return "", false
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return p, true
}

// copyActions are the copies rela offers on this entity.
func (ec *entityCtx) copyActions() []halyard.Action {
	if ec.e.Copies == nil {
		return nil
	}
	var out []halyard.Action
	for _, c := range *ec.e.Copies {
		if !c.Allowed {
			continue
		}
		out = append(out, halyard.Action{ID: "copy:" + c.Name, Label: cmp.Or(c.Label, humanize(c.Name)),
			Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit})
	}
	return out
}

type copyResult struct {
	EntityID string `json:"entityId"`
	Face     string `json:"face"`
	Warnings []struct {
		Code   string `json:"code"`
		Path   string `json:"path,omitempty"`
		Detail string `json:"detail,omitempty"`
	} `json:"warnings,omitempty"`
}

// runCopy invokes copy name with this entity as its source and opens the
// copy.
func (ec *entityCtx) runCopy(ctx context.Context, name string, s *halyard.Submit) (*halyard.Outcome, error) {
	var res copyResult
	body := map[string]string{"source_id": ec.addr}
	if err := ec.in.API.Do(ctx, http.MethodPost, apiV1+"_copies/"+url.PathEscape(name), body, &res); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	out := &halyard.Outcome{Outcome: halyard.Stored}
	for _, w := range res.Warnings {
		out.Warnings = append(out.Warnings, halyard.Problem{Code: w.Code, Path: FieldPointer(w.Path),
			Subject: s.Subject, Detail: w.Detail})
	}
	if res.EntityID != "" {
		addr := res.EntityID
		if res.Face != "" && !strings.Contains(addr, "@") {
			addr += "@" + res.Face
		}
		if addr != ec.writeAddr() {
			out.To = EntityPath(ec.in, ec.typ, addr)
		}
	}
	return out, nil
}

// conversionActions request a preview of each conversion rela
// offers on this entity.
func (ec *entityCtx) conversionActions() []halyard.Action {
	if ec.e.Conversions == nil {
		return nil
	}
	var out []halyard.Action
	for _, c := range *ec.e.Conversions {
		if !c.Allowed {
			continue
		}
		out = append(out, halyard.Action{Kind: halyard.KindSubmit, ID: "convert:" + c.Name, Label: cmp.Or(c.Label, Tf(ec.in, "Convert to %s", c.To)),
			Scope: halyard.Scope{Level: halyard.LevelPage}})
	}
	return out
}

// exportBlockPrefix starts the ids of the blocks that describe exports.
const exportBlockPrefix = "export:"

// exports adds one block per export format with a download@1 action on it.
// The blocks sit in an Export section. A block carries only its label: the
// MIME type means nothing to a user.
func (ec *entityCtx) exports(ctx context.Context, pb *pageBuild) {
	ts := readTransforms(ctx, ec.in.API)
	if len(ts) == 0 {
		return
	}
	var blocks []halyard.Block
	for _, t := range ts {
		id := exportBlockPrefix + t.Name
		blocks = append(blocks, halyard.Block{ID: id, Type: baseline.TypeEntryV1, Label: Tf(ec.in, "Export as %s", t.Name),
			Props: baseline.EntryV1{Fields: []baseline.Field{}}.Encode()})
		q := url.Values{"transform": {t.Name}}
		if w := ec.in.Target.Read.World; w != "" {
			q.Set("world", w)
		}
		if a, ok := downloadAction("dl:"+t.Name, T(ec.in, "Download"), id, ExportDownloadPath(ec.plural, ec.addr, q), ""); ok {
			pb.page.Actions = append(pb.page.Actions, a)
		}
	}
	pb.page.Blocks = append(pb.page.Blocks, blocks...)
	section := halyard.Markup{ID: "tab:export", Kind: baseline.TypeSectionV1, Label: T(ctx, "Export"),
		Start: blocks[0].ID, End: blocks[len(blocks)-1].ID}
	if ec.in.Target.Query.Get(panelParam) == "1" {
		section.Kind = vocab.TypeGroupV1
		section.Props = vocab.GroupV1{Count: int64(len(blocks)), Collapsed: true}.Encode()
	}
	pb.page.Markup = append(pb.page.Markup, section)
}

// downloadAction is a download@1 action (vocabulary 19.2) on block, or
// false when path breaks the core path rules.
func downloadAction(id, label, block, path, name string) (halyard.Action, bool) {
	a, ok := vocab.Download(id, label, vocab.DownloadV1{Path: path, Name: name})
	if !ok {
		return a, false
	}
	a.Scope = halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: block}}
	return a, true
}

// DownloadPrefix is the path under the Halyard base where the UI serves
// downloads; see [DownloadTarget].
const DownloadPrefix = "/download/"

// ExportDownloadPath is the download path of an entity export.
func ExportDownloadPath(plural, addr string, q url.Values) string {
	return DownloadPrefix + "export/" + url.PathEscape(plural) + "/" + url.PathEscape(addr) + "?" + q.Encode()
}

// AttachmentDownloadPath is the download path of one attached file.
func AttachmentDownloadPath(plural, addr, prop, file string) string {
	return DownloadPrefix + "file/" + url.PathEscape(plural) + "/" + url.PathEscape(addr) + "/" +
		url.PathEscape(prop) + "/" + url.PathEscape(file)
}

// DownloadTarget maps a download path (after the Halyard base) to the rela
// API path that serves the file. Only exports and attachments map; any
// other path is refused.
func DownloadTarget(p string, q url.Values) (string, bool) {
	rest, ok := strings.CutPrefix(p, DownloadPrefix)
	if !ok {
		return "", false
	}
	segs, ok := splitSegments("/" + rest)
	if !ok {
		return "", false
	}
	esc := func(ss []string) string {
		out := make([]string, len(ss))
		for i, s := range ss {
			out[i] = url.PathEscape(s)
		}
		return strings.Join(out, "/")
	}
	switch {
	case len(segs) == 3 && segs[0] == "export":
		keep := url.Values{}
		if t := q.Get("transform"); t != "" {
			keep.Set("transform", t)
		} else {
			return "", false
		}
		if w := q.Get("world"); w != "" {
			keep.Set("world", w)
		}
		return apiV1 + esc(segs[1:3]) + "/_export?" + keep.Encode(), true
	case len(segs) == 5 && segs[0] == "file":
		return apiV1 + esc(segs[1:3]) + "/_attachments/" + esc(segs[3:5]), true
	}
	return "", false
}

// json0RawMessage keeps proposed records as they came; the review page does
// not offer them yet.
type json0RawMessage = map[string]any
