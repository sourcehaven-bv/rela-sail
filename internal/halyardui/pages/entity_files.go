package pages

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// Attachments on the entity page (C-7): a file property is a block with an
// upload action, and each attached file a block with a download@1 action
// and a remove action.

// Action ids of the attachment actions.
const (
	actAttach = "attach"
	actDetach = "detach"
	// fileClass is the class of an attached file that can be removed.
	fileClass = "file"
)

// fileRef is one attached file on the page.
type fileRef struct {
	prop, name string
}

// fileBlocks are the blocks of file property field f of section i: one
// for the property, then one per attached file.
func (ec *entityCtx) fileBlocks(pb *pageBuild, i int, f v1.SectionField) []halyard.Block {
	id := "files:" + ec.sectionKey(i) + ":" + f.Property
	var files []v1.Attachment
	if ec.e.Attachments != nil {
		files = (*ec.e.Attachments)[f.Property]
	}
	prop := ec.def.Properties[f.Property]
	// The generated edit form includes image inputs. Keep inline upload
	// available for custom edit forms which may omit the field.
	if len(files) == 0 && prop.Display != nil && prop.Display.Image && !prop.Required &&
		formOf(ec.in, ec.typ, "edit") == "" {
		return nil
	}
	text := ""
	if len(files) == 0 {
		text = T(ec.in, "No files")
	}
	if prop.Max != nil {
		text += " (" + strconv.Itoa(len(files)) + " / " + strconv.Itoa(*prop.Max) + ")"
	}
	label := f.Label
	if label == ec.view.Sections[i].Heading {
		label = ""
	}
	head := halyard.Block{ID: id, Type: baseline.TypeEntryV1, Label: label,
		Props: baseline.EntryV1{Fields: []baseline.Field{}, Text: strings.TrimSpace(text)}.Encode()}
	editable := f.Render != "display" && !ec.past && ec.e.Actions["update"]
	if editable && (prop.Max == nil || len(files) < *prop.Max) {
		act := actAttach + ":" + f.Property
		head.Class = id
		pb.page.Classes[id] = halyard.Class{Actions: []string{act}}
		if !pb.hasAction(act) {
			pb.page.Actions = append(pb.page.Actions, withForm(halyard.Action{ID: act, Label: T(ec.in, "Add file"),
				Kind:  halyard.KindSubmit,
				Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"class": id}}},
			}, formInput{Name: "file", Label: f.Label, Type: "file", Required: true}))
		}
	}
	out := []halyard.Block{head}
	for _, a := range files {
		name := attachmentName(a)
		if name == "" {
			continue
		}
		bid := "file:" + f.Property + ":" + name
		b := halyard.Block{ID: bid, Type: baseline.TypeEntryV1, Label: cmpOr(a.FileName, name),
			Props: baseline.EntryV1{Fields: []baseline.Field{{Field: "size", Label: T(ec.in, "Size"), Value: sizeText(a.Size)}}}.Encode()}
		if editable {
			b.Class = fileClass
			pb.page.Classes[fileClass] = halyard.Class{Actions: []string{actDetach}}
			if pb.files == nil {
				pb.files = map[string]fileRef{}
			}
			pb.files[bid] = fileRef{prop: f.Property, name: name}
			if !pb.hasAction(actDetach) {
				pb.page.Actions = append(pb.page.Actions, halyard.Action{ID: actDetach, Label: T(ec.in, "Remove file"), Props: halyard.Props{"icon": "unlink"},
					Weight: "danger", Confirm: T(ec.in, "Remove this file?"), Kind: halyard.KindSubmit,
					Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"class": fileClass}}}})
			}
		}
		if a, ok := vocab.Download("dl:"+bid, T(ec.in, "Download"), vocab.DownloadV1{Path: AttachmentDownloadPath(ec.plural, ec.addr, f.Property, name)}); ok {
			a.Scope = halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: bid}}
			pb.page.Actions = append(pb.page.Actions, a)
		}
		out = append(out, b)
	}
	return out
}

// attachmentName is the name rela addresses an attached file by: the last
// segment of its href, else its id.
func attachmentName(a v1.Attachment) string {
	if a.Href != "" {
		if u, err := url.Parse(a.Href); err == nil {
			if n, err := url.PathUnescape(path.Base(u.EscapedPath())); err == nil && n != "/" && n != "." {
				return n
			}
		}
	}
	return a.ID
}

func sizeText(n int64) string {
	switch {
	case n >= 1<<20:
		return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MB"
	case n >= 1<<10:
		return strconv.FormatInt(n>>10, 10) + " KB"
	}
	return strconv.FormatInt(n, 10) + " B"
}

// attachFile attaches the staged upload of the submit to the property of
// the action, as the user.
func (es *entitySubmit) attachFile(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	ec := es.ec
	prop := a.ID[len(actAttach)+1:]
	if p, ok := ec.def.Properties[prop]; !ok || p.Type != "file" {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	id, _ := s.Values["file"].(string)
	err := putAttachment(ctx, ec.in.API, ec.plural, ec.writeAddr(), prop, principalOf(ctx), id)
	if errors.Is(err, errUploadGone) {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/file", Subject: s.Subject,
			Detail: T(ctx, "The upload is not available. Upload the file again.")}), nil
	}
	if err != nil {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/file", Subject: s.Subject,
			Detail: Tf(ctx, "The file was not attached: %s.", attachReason(err))}), nil
	}
	return Stored(s.Subject, nil), nil
}

// detachFile removes the attached file of the subject block.
func (es *entitySubmit) detachFile(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	f, ok := es.files[s.Subject]
	if !ok {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	p := entityAPIPath(es.ec.plural, es.ec.writeAddr()) + "/_attachments/" + url.PathEscape(f.prop) + "/" + url.PathEscape(f.name)
	if err := es.ec.in.API.Do(ctx, http.MethodDelete, p, nil, nil); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, nil), nil
}
