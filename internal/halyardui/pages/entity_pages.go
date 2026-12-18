package pages

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// entryPage is a page of one entry@1 block under a section.
func entryPage(title, id, label, text string, fields []baseline.Field) *halyard.Page {
	if fields == nil {
		fields = []baseline.Field{}
	}
	return &halyard.Page{
		Title: title,
		Blocks: []halyard.Block{{ID: id, Type: baseline.TypeEntryV1, Label: label,
			Props: baseline.EntryV1{Fields: fields, Text: text}.Encode()}},
	}
}

// buildDeleted is the page that offers undo after a delete. It opens as a
// task over the deleted entity's page: undo closes it and reloads that page,
// close returns home, since the page below shows a deleted entity.
func buildDeleted(ctx context.Context, in Input) (Built, error) {
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	typ, addr := in.Args["type"], in.Args["id"]
	def, ok := schema.Entities[typ]
	if !ok || def.Plural == "" {
		return Built{}, server.ErrNotFound
	}
	label := labelOfType(schema, typ)
	until := "/"
	if in.Target.Space != "" {
		until = inSpace(in.Target.Space, "/")
	}
	p := entryPage(T(ctx, "Deleted"), "deleted", Tf(ctx, "%s %s was deleted.", label, addr),
		T(ctx, "Undo restores it. After a short while the delete can no longer be undone."), nil)
	p.Actions = []halyard.Action{{ID: "undo", Label: T(ctx, "Undo"), Key: "z", Weight: "main",
		Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit},
		{ID: "close", Label: T(ctx, "Close"), Key: "Escape", Weight: "decline",
			Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindDismiss, Until: until}}
	submit := func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		path := entityAPIPath(def.Plural, addr) + "/restore"
		if err := in.API.Do(ctx, http.MethodPost, path, nil, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored, Dismiss: true, To: EntityPath(in, typ, addr), Intent: "replace"}, nil
	}
	return Built{Page: p, Submit: submit}, nil
}

// buildHelp is the help of an entity type: its description and its
// properties, from the metamodel.
func buildHelp(ctx context.Context, in Input) (Built, error) {
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	def, ok := schema.Entities[in.Args["type"]]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	var md strings.Builder
	if def.Description != "" {
		md.WriteString(def.Description + "\n\n")
	}
	md.WriteString("## Properties\n\n")
	for _, name := range slices.Sorted(maps.Keys(def.Properties)) {
		prop := def.Properties[name]
		line := "- **" + propLabel(prop, name) + "**"
		if prop.Required {
			line += " (required)"
		}
		if prop.Description != "" {
			line += ": " + prop.Description
		}
		if vals := propValues(schema, prop); len(vals) > 0 {
			labels := make([]string, len(vals))
			for i, v := range vals {
				labels[i] = valueLabel(schema, prop, v)
			}
			line += " One of: " + strings.Join(labels, ", ") + "."
		}
		md.WriteString(line + "\n")
	}
	title := labelOfType(schema, in.Args["type"])
	return Built{Page: &halyard.Page{Title: Tf(ctx, "Help: %s", title), Blocks: []halyard.Block{{
		ID: "help", Type: vocab.TypeTextV1, Label: title,
		Props: vocab.TextV1{Text: md.String(), Markdown: md.String()}.Encode(),
	}}}}, nil
}

// buildReview is the review page of an LLM proposal: one input per proposed
// property, prefilled with the proposal, and one yes/no per proposed link.
// Apply writes what the user kept, as the user.
func buildReview(ctx context.Context, in Input) (Built, error) {
	item, ok := proposals.get(principalOf(ctx), in.Args["token"])
	if !ok {
		return Built{}, server.ErrNotFound
	}
	ec, err := loadEntity(ctx, Input{Reads: in.Reads, Writes: in.Writes, API: in.API, Config: in.Config,
		Target: Target{Query: url.Values{}}}, item.typ, item.addr)
	if err != nil {
		return Built{}, err
	}
	var fields []baseline.Field
	var form []formInput
	kinds := map[string]fieldRef{}
	for _, set := range item.p.Set {
		prop, known := ec.def.Properties[set.Property]
		if !known {
			continue
		}
		fields = append(fields, baseline.Field{Label: propLabel(prop, set.Property),
			Value: displayValue(langOf(ctx), ec.schema, prop, set.Current) + " → " + displayValue(langOf(ctx), ec.schema, prop, set.Proposed)})
		in, ok := fieldInput(ec.in.Lang, ec.schema, set.Property, prop, "", set.Proposed, nil, nil)
		if !ok {
			continue
		}
		in.Name, in.Required = "p:"+set.Property, false
		form = append(form, in)
		kinds[set.Property] = fieldRef{prop: prop, kind: kindOf(ec.schema, prop, "")}
	}
	for i, r := range item.p.Relate {
		label := recordTitle(ctx, r.ToTitle, r.To)
		fields = append(fields, baseline.Field{Label: r.Relation, Value: Tf(ctx, "add %s", label)})
		form = append(form, formInput{Name: fmt.Sprintf("r:%d", i), Label: Tf(ctx, "Link %s %s", r.Relation, label),
			Type: "boolean", Value: true})
	}
	text := Tf(ctx, "Review what %s proposes for %s.", item.label, ec.title())
	if item.p.Model != "" {
		text += " " + Tf(ctx, "Model: %s.", item.p.Model)
	}
	if len(item.p.Create) > 0 {
		text += " " + Tf(ctx, "It also proposes %d new records; create them on their own forms.", len(item.p.Create))
	}
	p := entryPage(Tf(ctx, "Review: %s", item.label), "proposal", ec.title(), text, fields)
	p.Subject = "proposal"
	p.Actions = []halyard.Action{
		namedForm(pageForm(halyard.Action{ID: "apply", Label: T(ctx, "Apply"), Weight: "main", Scope: halyard.Scope{Level: halyard.LevelPage},
			Kind: halyard.KindSubmit}, nil, form...), p.Title),
		{ID: "discard", Label: T(ctx, "Discard"), Weight: "decline", Scope: halyard.Scope{Level: halyard.LevelPage},
			Kind: halyard.KindSubmit},
	}
	token := in.Args["token"]
	submit := func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		owner := principalOf(ctx)
		if a.ID == "discard" {
			proposals.drop(owner, token)
			return &halyard.Outcome{Outcome: halyard.Stored, Dismiss: true}, nil
		}
		patch := entityPatch{Properties: map[string]any{}}
		for name, f := range kinds {
			val, err := wireValue(f.kind, f.prop, s.Values["p:"+name])
			switch {
			case errors.Is(err, errEmpty):
				patch.Unset = append(patch.Unset, name)
			case err != nil:
				return errBadValue(langOf(ctx), s.Subject, "p:"+name, err), nil
			default:
				patch.Properties[name] = val
			}
		}
		for i, r := range item.p.Relate {
			if s.Values[fmt.Sprintf("r:%d", i)] != true {
				continue
			}
			if patch.Relations == nil {
				patch.Relations = map[string]relationsUpdate{}
			}
			u := patch.Relations[r.Relation]
			u.Add = append(u.Add, v1.ResourceIdentifier{Type: r.ToType, ID: r.To})
			patch.Relations[r.Relation] = u
		}
		out, err := patchEntity(ctx, ec.in.API, ec.plural, ec.writeAddr(), patch)
		if err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		proposals.drop(owner, token)
		o := Stored(s.Subject, out.Warnings)
		o.Dismiss = true
		return o, nil
	}
	return Built{Page: p, Submit: submit}, nil
}

// Rela requires a POST for preflight. Run it only on an offered submit,
// then let the read-only task page retrieve this principal's preview.
type conversionReview struct {
	name, typ, addr string
	preview         v1.ConversionPreview
}

var conversionReviews tokenStore[conversionReview]

func (ec *entityCtx) previewConversion(ctx context.Context, name string, s *halyard.Submit) (*halyard.Outcome, error) {
	owner := principalOf(ctx)
	if owner == "" {
		return nil, server.ErrForbidden
	}
	var pre v1.ConversionPreview
	path := apiV1 + "_conversions/" + url.PathEscape(name) + "/preflight"
	if err := ec.in.API.Do(ctx, http.MethodPost, path, map[string]string{"source_id": ec.addr}, &pre); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	key := conversionReviews.put(owner, conversionReview{name, ec.typ, ec.addr, pre})
	to := inSpace(ec.in.Target.Space, "/convert/"+url.PathEscape(name)+"/"+url.PathEscape(ec.typ)+"/"+url.PathEscape(ec.addr))
	return &halyard.Outcome{Outcome: halyard.Stored, Intent: halyard.IntentTask, To: to + "?preview=" + url.QueryEscape(key)}, nil
}

// buildConvert is the conversion page: rela's preflight says what the
// target type needs and which relations go; the form asks for the needed
// values and confirms the loss.
func buildConvert(ctx context.Context, in Input) (Built, error) {
	ec, err := loadEntity(ctx, in, in.Args["type"], in.Args["id"])
	if err != nil {
		return Built{}, err
	}
	name := in.Args["name"]
	var offer *v1.ConversionOffer
	if ec.e.Conversions != nil {
		for i := range *ec.e.Conversions {
			if c := &(*ec.e.Conversions)[i]; c.Name == name && c.Allowed {
				offer = c
			}
		}
	}
	if offer == nil {
		return Built{}, server.ErrNotFound
	}
	key := in.Target.Query.Get("preview")
	review, ok := conversionReviews.get(principalOf(ctx), key)
	if !ok || review.name != name || review.typ != ec.typ || review.addr != ec.addr || review.preview.TargetType != offer.To {
		return Built{}, server.ErrNotFound
	}
	pre := review.preview
	path := apiV1 + "_conversions/" + url.PathEscape(name)
	target := ec.schema.Entities[pre.TargetType]
	var form []formInput
	kinds := map[string]fieldRef{}
	for _, req := range pre.Required {
		prop, ok := target.Properties[req]
		if !ok {
			continue
		}
		in, ok := fieldInput(ec.in.Lang, ec.schema, req, prop, "", nil, nil, nil)
		if !ok {
			continue
		}
		in.Name, in.Required = "p:"+req, true
		form = append(form, in)
		kinds[req] = fieldRef{prop: prop, kind: kindOf(ec.schema, prop, "")}
	}
	var fields []baseline.Field
	fields = append(fields, baseline.Field{Label: T(ctx, "Becomes"), Value: labelOfType(ec.schema, pre.TargetType)})
	if len(pre.RelationsToDrop) > 0 {
		fields = append(fields, baseline.Field{Label: T(ctx, "Links that go"), Value: strings.Join(pre.RelationsToDrop, ", ")})
	}
	title := cmp.Or(offer.Label, Tf(ctx, "Convert to %s", offer.To))
	p := entryPage(title, "conversion", ec.title(), "", fields)
	p.Subject = "conversion"
	p.Actions = []halyard.Action{pageForm(halyard.Action{ID: "convert", Label: title, Weight: "main",
		Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit}, nil, form...)}
	if len(pre.RelationsToDrop) > 0 {
		p.Actions[0].Weight = "danger"
		p.Actions[0].Confirm = Tf(ctx, "Drop these links, which the new type cannot keep: %s?", strings.Join(pre.RelationsToDrop, ", "))
	}
	submit := func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		body := map[string]any{"source_id": ec.addr}
		props := map[string]any{}
		for name, f := range kinds {
			val, err := wireValue(f.kind, f.prop, s.Values["p:"+name])
			if err != nil {
				return errBadValue(langOf(ctx), s.Subject, "p:"+name, err), nil
			}
			props[name] = val
		}
		if len(props) > 0 {
			body["properties"] = props
		}
		if len(pre.RelationsToDrop) > 0 {
			body["drop_relations"] = pre.RelationsToDrop
		}
		var res struct {
			EntityID string `json:"entity_id"`
			Face     string `json:"face"`
		}
		if err := in.API.Do(ctx, http.MethodPost, path, body, &res); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		conversionReviews.drop(principalOf(ctx), key)
		addr := res.EntityID
		if res.Face != "" && !strings.Contains(addr, "@") {
			addr += "@" + res.Face
		}
		return &halyard.Outcome{Outcome: halyard.Stored, Dismiss: true, To: EntityPath(in, pre.TargetType, addr), Intent: "replace"}, nil
	}
	return Built{Page: p, Submit: submit}, nil
}

// noticeBlock is the id of the face notice on an entity page.
const noticeBlock = "notice"

// typeNoticeBlock is the id of the type notice on an entity page and on
// the type's create and edit forms.
const typeNoticeBlock = "type-notice"

// typeNotice is the operator's sentence about every entity of type def
// (the schema's `notice:`), shown in the style of the face notice. It is
// plain text: an entry@1 label, never Markdown.
func typeNotice(def v1.EntityType) (halyard.Block, bool) {
	if strings.TrimSpace(def.Notice) == "" {
		return halyard.Block{}, false
	}
	return halyard.Block{ID: typeNoticeBlock, Type: baseline.TypeEntryV1, Label: def.Notice,
		Props: baseline.EntryV1{Fields: []baseline.Field{}}.Encode()}, true
}

// faceNotice is the operator's note for the face on screen
// (faces.<name>.messages.notice), such as "this is a draft", shown whatever
// the reader may do with the face, as the SPA does.
func (ec *entityCtx) faceNotice() (halyard.Block, bool) {
	face, world := ec.servedFace()
	fd, ok := ec.def.Faces[face]
	if face == "" || !ok || fd.Messages == nil || fd.Messages.Notice == "" {
		return halyard.Block{}, false
	}
	if wd, ok := ec.schema.Worlds[world]; ok && wd.Label != "" {
		world = wd.Label
	}
	text := strings.NewReplacer("{face}", cmp.Or(fd.Label, face), "{world}", world,
		"{title}", ec.title()).Replace(fd.Messages.Notice)
	return halyard.Block{ID: noticeBlock, Type: baseline.TypeEntryV1, Label: text,
		Props: baseline.EntryV1{Fields: []baseline.Field{}}.Encode()}, true
}

// servedFace is the face on screen and the world it was resolved in: from
// the world resolution when there is one, else from the row's address
// (DOC-1@concept), as the SPA reads it.
func (ec *entityCtx) servedFace() (face, world string) {
	if w := ec.e.World; w != nil && w.Face != "" {
		return w.Face, w.Name
	}
	addr := ec.addr
	if ec.e.Self != "" {
		if last, err := url.PathUnescape(ec.e.Self[strings.LastIndex(ec.e.Self, "/")+1:]); err == nil {
			addr = last
		}
	}
	_, face, _ = strings.Cut(addr, "@")
	return face, ec.in.Target.Read.World
}

// changeRecord is one change of an entity face from rela's audit log.
type changeRecord struct {
	Seq     int64  `json:"seq"`
	Time    string `json:"time"`
	Op      string `json:"op"`
	User    string `json:"user"`
	Tool    string `json:"tool"`
	Summary string `json:"summary"`
}

// changeOps are the words for rela's audit ops, as the SPA's Changes panel
// shows them (frontend/src/components/entity/changeText.ts).
var changeOps = map[string]string{
	"create-entity":        "Created",
	"update-entity":        "Changed",
	"delete-entity":        "Deleted",
	"rename-entity":        "Renamed",
	"convert-entity":       "Converted",
	"restore-entity":       "Restored",
	"purge-deleted-entity": "Removed for good",
	"copy-state":           "Copied",
	"attach-render":        "Attached a document",
	"create-relation":      "Linked",
	"update-relation":      "Changed a link",
	"delete-relation":      "Unlinked",
}

// changeOp is op in words; an op rela adds later shows humanized.
func changeOp(l any, op string) string {
	if en, ok := changeOps[op]; ok {
		return T(l, en)
	}
	return humanize(op)
}

// changedProps are the labels of the properties an update changed, from
// rela's summary "updated: a,b". Other summaries are rela's English notes
// for operators; the SPA does not show them either.
func (ec *entityCtx) changedProps(summary string) []string {
	props, ok := strings.CutPrefix(summary, "updated: ")
	if !ok {
		return nil
	}
	var names []string
	for n := range strings.SplitSeq(props, ",") {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if prop, known := ec.def.Properties[n]; known {
			n = propLabel(prop, n)
		}
		names = append(names, n)
	}
	return names
}

// changeTitle is the title of one change: what changed, such as "Status
// changed" or "Status and due date changed", for an update that names its
// properties; otherwise the op in words.
func (ec *entityCtx) changeTitle(l any, c changeRecord) string {
	names := ec.changedProps(c.Summary)
	if len(names) == 0 {
		return changeOp(l, c.Op)
	}
	for i := 1; i < len(names); i++ {
		names[i] = lowerFirst(names[i])
	}
	var list string
	switch n := len(names); {
	case n == 1:
		list = names[0]
	case n <= 3:
		list = Tf(l, "%s and %s", strings.Join(names[:n-1], ", "), names[n-1])
	default:
		list = Tf(l, "%s and %d more", strings.Join(names[:2], ", "), n-2)
	}
	return Tf(l, "%s changed", list)
}

// lowerFirst lowercases the first letter of a label in a sentence, unless
// the next letter is a capital too, as in an abbreviation such as "URL".
func lowerFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 || !unicode.IsUpper(r[0]) || (len(r) > 1 && unicode.IsUpper(r[1])) {
		return s
	}
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

// changesLimit is how many changes the entity page shows; the history page
// has all versions.
const changesLimit = 20

// changesSection adds the Changes section: the newest changes of the face
// on screen, as the SPA's Wijzigingen. A server without an audit log, or a
// reader who may not read it, gets no section.
func (ec *entityCtx) changesSection(ctx context.Context, pb *pageBuild) {
	if ec.past {
		return
	}
	q := url.Values{"limit": {fmt.Sprint(changesLimit)}}
	if w := ec.in.Target.Read.World; w != "" {
		q.Set("world", w)
	}
	var out struct {
		Changes []changeRecord    `json:"changes"`
		Titles  map[string]string `json:"titles"`
	}
	path := apiV1 + "_changes/" + url.PathEscape(ec.typ) + "/" + url.PathEscape(ec.addr) + "?" + q.Encode()
	if err := ec.in.API.Do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return
	}
	t := tabBuild{id: "tab:changes", collapsed: true, label: T(ctx, "Changes"), count: int64(len(out.Changes))}
	for _, c := range out.Changes {
		// The actor only: the tool that made the change (such as
		// "halyard" or "soft-delete-gc") means nothing to a user.
		who := cmp.Or(out.Titles[c.User], c.User, T(ctx, "unknown"))
		fields := []baseline.Field{typedField(langOf(ctx), "", T(ctx, "When"), c.Time), {Label: T(ctx, "By"), Value: who}}
		t.blocks = append(t.blocks, halyard.Block{ID: "chg:" + fmt.Sprint(c.Seq), Type: baseline.TypeEntryV1,
			Label: ec.changeTitle(ctx, c), Props: baseline.EntryV1{Fields: fields}.Encode()})
	}
	if len(t.blocks) == 0 {
		t.blocks = []halyard.Block{emptyBlock(langOf(ctx), t.id, T(ctx, "No changes recorded"))}
	}
	pb.tabs = append(pb.tabs, t)
}
