package pages

import (
	"context"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// conflictPath is the Halyard path of the conflict detail of file path.
// The SPA shows the detail inside /conflicts; Halyard needs a path per
// screen, so the file path follows /conflicts/.
func conflictPath(path string) string {
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = admSeg(s)
	}
	return "/conflicts/" + strings.Join(segs, "/")
}

// buildConflicts lists the files with unresolved git conflicts.
func buildConflicts(ctx context.Context, in Input) (Built, error) {
	var res v1.ConflictsResponse
	if err := admGet(ctx, in, "_conflicts", nil, &res); err != nil {
		return Built{}, ReadError(err)
	}
	p := admTablePage(T(ctx, "Merge Conflicts"), admCol("file", T(ctx, "File")), admCol("type", T(ctx, "Type")), admCol("conflicts", T(ctx, "Conflicts")))
	p.Actions = append(p.Actions, admNav("back", T(ctx, "Back to Dashboard"), "/dashboard"))
	if len(res.Conflicts) == 0 {
		p.Blocks = append(p.Blocks, admEntry("empty", T(ctx, "No conflicts detected"), T(ctx, "All entity and relation files are clean.")))
		return Built{Page: p}, nil
	}
	p.Blocks = append(p.Blocks, admEntry("summary", T(ctx, "Files with unresolved git conflicts"),
		admCount(res.Count, T(ctx, "1 file with conflicts"), Tf(ctx, "%d files with conflicts", res.Count))))
	for i, c := range res.Conflicts {
		id := "file:" + strconv.Itoa(i)
		typ := admOr(c.EntityType, "relation")
		p.Blocks = append(p.Blocks, admRow(id, c.Path, rec{Key: c.EntityID, Tone: vocab.ToneDanger,
			Fields: []baseline.Field{
				admField("file", c.Path), admField("type", typ), admField("conflicts", strconv.Itoa(c.MarkerCount)),
			}}))
		p.Actions = append(p.Actions, admOpen("open:"+id, T(ctx, "Resolve"), id, conflictPath(c.Path)))
	}
	return Built{Page: p}, nil
}

// conflictBlock is the id of the conflict page's header block.
const conflictBlock = "conflict"

// buildConflict is the resolve page of one conflicted file: its property
// differences and both contents, and Apply resolution, whose form picks a
// side per differing property and for the content.
func buildConflict(ctx context.Context, in Input) (Built, error) {
	path := in.Args["..."]
	var d v1.ConflictDetail
	if err := admGet(ctx, in, "_conflicts/"+admSeg(path), nil, &d); err != nil {
		return Built{}, ReadError(err)
	}
	p := &halyard.Page{Title: T(ctx, "Resolve Conflict"), Lens: vocab.TypeItemV1, Subject: conflictBlock,
		Props: vocab.ItemV1{}.Encode()}
	head := []baseline.Field{admField(T(ctx, "File"), d.Path)}
	if d.EntityType != "" {
		head = append(head, admField(T(ctx, "Type"), d.EntityType))
	}
	p.Blocks = append(p.Blocks, admHeader(conflictBlock, d.Path, rec{Key: d.EntityID,
		Tone: vocab.ToneDanger, Fields: head}))
	p.Actions = append(p.Actions, admNav("back", T(ctx, "Back to Conflicts"), "/conflicts"))
	sides := []choice{{Value: "ours", Label: T(ctx, "Ours (HEAD)")}, {Value: "theirs", Label: T(ctx, "Theirs")}}
	var form []formInput
	first := len(p.Blocks)
	for i, pd := range d.PropertyDiffs {
		r := rec{Fields: []baseline.Field{admField(T(ctx, "Ours (HEAD)"), admOr(pd.OursValue, T(ctx, "empty")))}}
		if pd.IsSame {
			r.Tone = vocab.ToneNeutral
		} else {
			r.Tone = vocab.ToneWarning
			r.Fields = append(r.Fields, admField(T(ctx, "Theirs"), admOr(pd.TheirsValue, T(ctx, "empty"))))
			form = append(form, formInput{Name: "prop:" + pd.Property, Label: pd.Property, Type: "choice",
				Value: "ours", Choices: sides, Required: true})
		}
		p.Blocks = append(p.Blocks, admRow("prop:"+strconv.Itoa(i), pd.Property, r))
	}
	if len(d.PropertyDiffs) > 0 {
		admGroup(p, first, "p:props", vocab.TypeGroupV1, T(ctx, "Properties"), nil)
	}
	if !d.ContentSame {
		first = len(p.Blocks)
		p.Blocks = append(p.Blocks,
			admText("content:ours", T(ctx, "Ours (HEAD)"), d.ContentOurs, ""),
			admText("content:theirs", T(ctx, "Theirs"), d.ContentTheirs, ""))
		admGroup(p, first, "p:content", vocab.TypeGroupV1, T(ctx, "Content"), nil)
		form = append(form,
			formInput{Name: "content", Label: T(ctx, "Content"), Type: "choice", Value: "ours", Required: true,
				Choices: append(sides[:2:2], choice{Value: "manual", Label: T(ctx, "Edit Manually")})},
			formInput{Name: "manual", Label: T(ctx, "Manual Content"), Type: "longtext", Value: d.ContentOurs})
	}
	p.Actions = append(p.Actions, withForm(halyard.Action{ID: "resolve", Label: T(ctx, "Apply Resolution"), Weight: "main",
		Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelPage}}, form...))
	submit := func(ctx context.Context, _ *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		req := v1.ConflictResolveRequest{Path: d.Path, PropertyChoices: map[string]string{}, ContentChoice: "ours"}
		for _, pd := range d.PropertyDiffs {
			if pd.IsSame {
				continue
			}
			v := admValue(s, "prop:"+pd.Property)
			if v != "ours" && v != "theirs" {
				return admInvalid(s, "prop:"+pd.Property, T(ctx, "Pick ours or theirs.")), nil
			}
			req.PropertyChoices[pd.Property] = v
		}
		if !d.ContentSame {
			v := admValue(s, "content")
			switch v {
			case "ours", "theirs":
			case "manual":
				req.ManualContent, _ = s.Values["manual"].(string)
			default:
				return admInvalid(s, "content", T(ctx, "Pick ours, theirs or manual.")), nil
			}
			req.ContentChoice = v
		}
		if err := admPost(ctx, in, "_conflicts/resolve", req, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored, Dismiss: true, Until: "/conflicts"}, nil
	}
	return Built{Page: p, Submit: submit}, nil
}
