package pages

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

// Link and unlink on the entity page (C-8). A relation section shows the
// entry's targets over one relation when the view collects it with a
// single, non-recursive `follow` or `follow_incoming` step from the entry,
// or when the section opts into `create:`. Such a section offers Link as
// a markup action, and each of its rows offers Unlink.

// Action ids of link and unlink.
const (
	actLink   = "link"
	actUnlink = "unlink"
)

// sectionRel is the relation a section shows. incoming means the entry is
// the target of the edges.
type sectionRel struct {
	relation string
	incoming bool
}

// relEdge is one edge a row of a relation section stands for.
type relEdge struct {
	sectionRel
	target string
}

// sectionRelation resolves the relation section i shows, if any.
func (ec *entityCtx) sectionRelation(i int) (sectionRel, bool) {
	s := ec.view.Sections[i]
	if len(s.Tree) > 0 || s.Source == "" || s.Source == "entry" {
		return sectionRel{}, false
	}
	if c := s.Create; c != nil && c.Relation != "" {
		// LinkAs is the role of a new entity: "to" means the entry is the
		// source, so the edge is outgoing from the entry.
		return sectionRel{relation: c.Relation, incoming: c.LinkAs == "from"}, true
	}
	if ec.in.Config == nil {
		return sectionRel{}, false
	}
	view, ok := ec.in.Config.Views[ec.typ]
	if !ok {
		return sectionRel{}, false
	}
	var found sectionRel
	n := 0
	for _, st := range view.Traverse {
		if st.CollectAs != s.Source {
			continue
		}
		n++
		if st.From != "entry" || st.Recursive || st.MentionedBy || (st.Follow == "") == (st.FollowIncoming == "") {
			return sectionRel{}, false
		}
		found = sectionRel{relation: st.Follow}
		if st.FollowIncoming != "" {
			found = sectionRel{relation: st.FollowIncoming, incoming: true}
		}
	}
	if n != 1 {
		return sectionRel{}, false
	}
	if _, ok := ec.schema.Relations[found.relation]; !ok {
		return sectionRel{}, false
	}
	return found, true
}

// relationAllowed reads the entry's relation verdicts: absent means allowed.
func (ec *entityCtx) relationAllowed(rel string) (creatable, removable bool) {
	creatable, removable = true, true
	if ec.e.RelationAffordances == nil {
		return
	}
	a, ok := (*ec.e.RelationAffordances)[rel]
	if !ok {
		return
	}
	if a.Creatable != nil {
		creatable = *a.Creatable
	}
	if a.Removable != nil {
		removable = *a.Removable
	}
	return
}

// relationActions makes the rows of relation section i unlinkable and the
// section linkable, as rela allows. section is the markup id of the
// section, "" when it has none.
func (ec *entityCtx) relationActions(pb *pageBuild, i int, section string, blocks []halyard.Block) {
	if ec.past {
		return
	}
	sr, ok := ec.sectionRelation(i)
	if !ok {
		return
	}
	creatable, removable := ec.relationAllowed(sr.relation)
	ec.edgeActions(pb, sr, section, ec.view.Sections[i].Heading, "r:"+ec.sectionKey(i)+":", blocks, creatable, removable)
}

// relationField uses only unambiguous endpoints. Multi-type targets lack
// a type in the wire response, so keep their original text representation.
func (ec *entityCtx) relationField(pb *pageBuild, i, j int, f v1.SectionField) ([]halyard.Block, halyard.Markup, bool) {
	rt := ec.schema.Relations[f.Relation]
	sr := sectionRel{relation: f.Relation, incoming: f.Direction == "incoming"}
	types, maxPeers := rt.To, rt.MaxOutgoing
	add, remove := ec.relationAllowed(f.Relation)
	if sr.incoming {
		types, maxPeers = rt.From, rt.MaxIncoming
		add = f.Creatable != nil && *f.Creatable
		remove = f.Removable != nil && *f.Removable
	}
	if len(types) != 1 || types[0] == "" || f.Inaccessible || f.Label == "" {
		return nil, halyard.Markup{}, false
	}
	if ec.past || f.Render == "display" {
		add, remove = false, false
	}
	if maxPeers != nil && len(f.Targets) >= *maxPeers {
		add = false
	}
	id := "rel:" + ec.sectionKey(i) + ":" + strconv.Itoa(j)
	prefix := id + ":"
	var blocks []halyard.Block
	seen := map[string]bool{}
	for _, target := range f.Targets {
		if target.ID == "" || seen[target.ID] {
			continue
		}
		seen[target.ID] = true
		r := rec{Key: target.ID, Icon: iconOf(ec.in.Sail.Style(types[0]).Icon)}
		if f.StyleFrom != "" && target.Style != "" {
			r.Color = newValuesIn(ec.schema, ec.in).Swatch(types[0], f.StyleFrom, target.Style)
		}
		b := r.block(prefix+target.ID, recordTitle(ec.in, target.Title, target.ID))
		b.Class = rowClass(types[0])
		pb.page.Classes[b.Class] = halyard.Class{}
		blocks = append(blocks, b)
	}
	if len(blocks) == 0 {
		blocks = []halyard.Block{emptyBlock(ec.in.Lang, id, "")}
	}
	ec.edgeActions(pb, sr, id, f.Label, prefix, blocks, add, remove)
	return blocks, inlineRelations(id, f.Label, blocks), true
}

func inlineRelations(id, label string, blocks []halyard.Block) halyard.Markup {
	m := halyard.Markup{ID: id, Kind: vocab.TypeGroupV1, Label: label, Start: blocks[0].ID, End: blocks[len(blocks)-1].ID, Props: vocab.GroupV1{Count: -1}.Encode()}
	m.Props["relationList"] = "inline"
	return m
}

func (ec *entityCtx) edgeActions(pb *pageBuild, sr sectionRel, section, label, prefix string, blocks []halyard.Block, creatable, removable bool) {
	if removable {
		for j := range blocks {
			b := &blocks[j]
			target, ok := strings.CutPrefix(b.ID, prefix)
			typ, typed := strings.CutPrefix(b.Class, "t:")
			if !ok || !typed {
				continue
			}
			b.Class = unlinkClass(typ)
			pb.page.Classes[b.Class] = halyard.Class{Actions: []string{actUnlink}}
			if pb.edges == nil {
				pb.edges = map[string]relEdge{}
			}
			pb.edges[b.ID] = relEdge{sectionRel: sr, target: target}
		}
		if len(pb.edges) > 0 && !pb.hasAction(actUnlink) {
			pb.page.Actions = append(pb.page.Actions, halyard.Action{ID: actUnlink, Props: map[string]any{"icon": "unlink", "relationRole": "unlink"}, Label: T(ec.in, "Unlink"),
				Weight: "danger", Confirm: T(ec.in, "Remove this link?"), Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelBlock}})
		}
	}
	types := ec.schema.Relations[sr.relation].To
	if sr.incoming {
		types = ec.schema.Relations[sr.relation].From
	}
	if !creatable || section == "" || len(types) == 0 {
		return
	}
	if pb.links == nil {
		pb.links = map[string]sectionRel{}
	}
	pb.links[section] = sr
	pb.page.Actions = append(pb.page.Actions, withForm(halyard.Action{ID: actLink + ":" + section, Props: map[string]any{"icon": "plus", "relationRole": "link"}, Label: T(ec.in, "Link"),
		Kind:  halyard.KindSubmit,
		Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: section}},
	}, formInput{Name: "target", Label: label, Type: "relation",
		Source: pickSource(ec.in.Target.Space, types), Required: true}))
}

// unlinkClass is the class of a row of type t that can be unlinked. It
// keeps the open action of t (see [entityCtx.page]).
func unlinkClass(t string) string { return "u:" + t }

func (pb *pageBuild) hasAction(id string) bool {
	for _, a := range pb.page.Actions {
		if a.ID == id {
			return true
		}
	}
	return false
}

// relationPath is the rela path of relation rel of the entry.
func (ec *entityCtx) relationPath(rel string) string {
	return entityAPIPath(ec.plural, ec.writeAddr()) + "/relations/" + url.PathEscape(rel)
}

// unlink removes the edge the subject row stands for.
func (es *entitySubmit) unlink(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	ed, ok := es.edges[s.Subject]
	if !ok {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	path := es.ec.relationPath(ed.relation) + "/" + url.PathEscape(ed.target)
	if ed.incoming {
		path += "?" + url.Values{"direction": {"incoming"}}.Encode()
	}
	if err := es.ec.in.API.Do(ctx, http.MethodDelete, path, nil, nil); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, nil), nil
}

// link adds an edge from the section's relation to the picked target.
func (es *entitySubmit) link(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	section := strings.TrimPrefix(a.ID, actLink+":")
	sr, ok := es.links[section]
	if !ok {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	raw, _ := s.Values["target"].(string)
	t, ok := parseRelValue(raw)
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/target", Subject: s.Subject,
			Detail: T(ctx, "Pick an item to link.")}), nil
	}
	body := map[string]string{"id": t.ID}
	if sr.incoming {
		body["direction"] = "incoming"
	}
	if err := es.ec.in.API.Do(ctx, http.MethodPost, es.ec.relationPath(sr.relation), body, nil); err != nil {
		o, werr := WriteOutcome(langOf(ctx), s.Subject, err)
		if o != nil {
			for i := range o.Refused {
				if o.Refused[i].Path == "" {
					o.Refused[i].Path = "/values/target"
				}
			}
		}
		return o, werr
	}
	return Stored(s.Subject, nil), nil
}
