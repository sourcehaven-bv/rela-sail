package pages

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// entitySubmit performs the actions of one built entity page with what the
// build read.
type entitySubmit struct {
	toggles map[string]linkedToggle
	ordered map[string]sectionPosition
	ec      *entityCtx
	fields  map[string]fieldRef
	edges   map[string]relEdge
	links   map[string]sectionRel
	files   map[string]fileRef
	// autos are the autosave forms of the properties sections by action id.
	autos map[string]autoForm
}

func (es *entitySubmit) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	ec := es.ec
	if ec.past {
		return Refused(halyard.Problem{Code: halyard.CodeForbidden, Subject: s.Subject,
			Detail: T(ctx, "An earlier state cannot be changed.")}), nil
	}
	id := a.ID
	if id == completeLinked || id == reopenLinked {
		toggle, ok := es.toggles[s.Subject]
		if !ok || toggle.action != id {
			return unknownSubject(langOf(ctx), s.Subject), nil
		}
		return toggle.apply(ctx, ec.in, s)
	}
	if strings.HasPrefix(id, sectionDrop+":") {
		pos, ok := es.ordered[s.Subject]
		before, valid := s.Values["before"].(string)
		if !ok || !valid || pos.target == "" || s.Target != pos.target || id != sectionDrop+":"+pos.target || before == s.Subject {
			return invalidPosition(ctx, s.Subject), nil
		}
		if before == "" && pos.id != pos.last {
			return pos.order.move(ctx, ec.in.API, pos.id, "", pos.last)
		}
		next, ok := es.ordered[before]
		if !ok || next.order != pos.order {
			return invalidPosition(ctx, s.Subject), nil
		}
		return pos.order.move(ctx, ec.in.API, pos.id, next.id, "")
	}
	if id == cardEarlier || id == cardLater {
		pos, ok := es.ordered[s.Subject]
		if !ok {
			return unknownSubject(langOf(ctx), s.Subject), nil
		}
		if id == cardEarlier && pos.prev != "" {
			return pos.order.move(ctx, ec.in.API, pos.id, pos.prev, "")
		}
		if id == cardLater && pos.next != "" {
			return pos.order.move(ctx, ec.in.API, pos.id, "", pos.next)
		}
		return invalidPosition(ctx, s.Subject), nil
	}
	switch {
	case strings.HasPrefix(id, "set:"):
		return es.setField(ctx, a, s)
	case strings.HasPrefix(id, saveAction):
		if af, ok := es.autos[id]; ok && s.Subject == af.id {
			return es.saveSection(ctx, af, s)
		}
	case id == "cancel-body" && ec.editingBody():
		return &halyard.Outcome{Outcome: halyard.Stored, To: ec.bodyPath(false), Intent: "replace"}, nil
	case id == "body":
		out, err := es.setBody(ctx, s)
		if err == nil && out != nil && out.Outcome == halyard.Stored && ec.editingBody() {
			out.To, out.Intent = ec.bodyPath(false), "replace"
		}
		return out, err
	case id == actTick:
		return es.tick(ctx, s)
	case strings.HasPrefix(id, "convert:"):
		return ec.previewConversion(ctx, strings.TrimPrefix(id, "convert:"), s)
	case id == "delete":
		return ec.delete(ctx, s)
	case strings.HasPrefix(id, "cmd:"):
		return ec.runCommand(ctx, strings.TrimPrefix(id, "cmd:"), s)
	case strings.HasPrefix(id, "act:"):
		return ec.runConfigured(ctx, strings.TrimPrefix(id, "act:"), s)
	case strings.HasPrefix(id, "copy:"):
		return ec.runCopy(ctx, strings.TrimPrefix(id, "copy:"), s)
	case id == actUnlink:
		return es.unlink(ctx, s)
	case strings.HasPrefix(id, actLink+":"):
		return es.link(ctx, a, s)
	case strings.HasPrefix(id, actAttach+":"):
		return es.attachFile(ctx, a, s)
	case id == actDetach:
		return es.detachFile(ctx, s)
	case id == actPile:
		return ec.addToPile(ctx, s)
	case strings.HasPrefix(id, actRowSet), strings.HasPrefix(id, actRowDel), strings.HasPrefix(id, actRowAdd):
		return es.rowsSubmit(ctx, a, s)
	case strings.HasPrefix(id, "c:"):
		return ec.commentSubmit(ctx, a, s)
	}
	return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
		Detail: T(ctx, "This action is not available.")}), nil
}

// tokensOf checks the submit's preconditions for the touched fields against
// the tokens of the build and returns them, or a stale refusal when the
// submit lacks one the build has.
func tokensOf(l Lang, touches []string, tokens map[string]string, s *halyard.Submit) (map[string]string, *halyard.Outcome) {
	pre := map[string]string{}
	for _, f := range touches {
		t, sent := s.Preconditions[f]
		if tokens[f] != "" && (!sent || t == "") {
			return nil, Refused(halyard.Problem{Code: halyard.CodeStale, Path: "/fields/" + f, Subject: s.Subject,
				Detail: T(l, "The submit lacks the version you saw. Reload the page and try again.")})
		}
		if sent {
			pre[f] = t
		}
	}
	return pre, nil
}

func (es *entitySubmit) setField(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	ec := es.ec
	name := a.Scope.Field
	f, ok := es.fields[name]
	if a.Scope.Level != halyard.LevelField || !ok {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
			Detail: T(ctx, "This action is not available.")}), nil
	}
	pre, refusal := tokensOf(langOf(ctx), a.Touches, ec.versions(), s)
	if refusal != nil {
		return refusal, nil
	}
	p := entityPatch{Preconditions: &v1.Preconditions{Properties: pre}}
	val, err := wireValueWas(f.kind, f.prop, s.Values["value"], ec.e.Properties[name])
	switch {
	case errors.Is(err, errEmpty):
		p.Unset = []string{name}
	case err != nil:
		return errBadValue(langOf(ctx), s.Subject, "value", err), nil
	default:
		p.Properties = map[string]any{name: val}
	}
	out, err := patchEntity(ctx, ec.in.API, ec.plural, ec.writeAddr(), p)
	if err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, out.Warnings), nil
}

func (es *entitySubmit) setBody(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	content, ok := s.Values["content"].(string)
	if !ok {
		return errBadValue(langOf(ctx), s.Subject, "content", errors.New("want text")), nil
	}
	return es.writeBody(ctx, s, content)
}

// writeBody saves content as the body under the page's content token.
func (es *entitySubmit) writeBody(ctx context.Context, s *halyard.Submit, content string) (*halyard.Outcome, error) {
	ec := es.ec
	tok := ""
	if ec.e.Versions != nil {
		tok = ec.e.Versions.Content
	}
	pre, refusal := tokensOf(langOf(ctx), []string{"content"}, map[string]string{"content": tok}, s)
	if refusal != nil {
		return refusal, nil
	}
	p := entityPatch{Content: &content}
	if t, ok := pre["content"]; ok {
		p.Preconditions = &v1.Preconditions{Content: &t}
	}
	out, err := patchEntity(ctx, ec.in.API, ec.plural, ec.writeAddr(), p)
	if err != nil {
		o, werr := WriteOutcome(langOf(ctx), s.Subject, err)
		if o != nil {
			for i := range o.Refused {
				if o.Refused[i].Code == halyard.CodeStale {
					o.Refused[i].Path = "/fields/content"
				}
			}
		}
		return o, werr
	}
	return Stored(s.Subject, out.Warnings), nil
}

// formTick reads the item index task from the action form page and
// returns the tick that toggles that item of content.
func formTick(content, task string) (index int, done bool, text string, ok bool) {
	i, err := strconv.Atoi(task)
	tasks := vocab.Tasks(content)
	if err != nil || i < 0 || i >= len(tasks) || strconv.Itoa(i) != task {
		return 0, false, "", false
	}
	return i, !tasks[i].Done, tasks[i].Text, true
}

// actTick is the action that ticks a task box in the body.
const actTick = "tick"

// sameTasks reports whether Markdown a and b hold the same task items in
// the same order, so an index into one is an index into the other.
func sameTasks(a, b string) bool {
	ta, tb := vocab.Tasks(a), vocab.Tasks(b)
	if len(ta) != len(tb) {
		return false
	}
	for i := range ta {
		if ta[i].Text != tb[i].Text || ta[i].Done != tb[i].Done {
			return false
		}
	}
	return true
}

// tick sets the box of one task item of the body (vocabulary 5.3): it
// reads the item with vocab.TickValues, refuses as stale when the item's
// text is not the text the client saw, and saves the body with the
// content token of the page, so a body changed since is refused by rela.
func (es *entitySubmit) tick(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	ec := es.ec
	l := langOf(ctx)
	if len(s.Values) == 0 {
		return Refused(halyard.Problem{Code: halyard.CodeNeedsInput, Subject: s.Subject,
			Detail: T(l, "Pick the task to tick.")}), nil
	}
	index, done, text, ok := vocab.TickValues(s.Values)
	if task, isForm := s.Values["task"].(string); !ok && isForm && len(s.Values) == 1 {
		// From the action form page: the item only; the tick toggles it.
		index, done, text, ok = formTick(ec.e.Content, task)
	}
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/task", Subject: s.Subject,
			Detail: T(l, "This is not a task of the description.")}), nil
	}
	tasks := vocab.Tasks(ec.e.Content)
	if index >= len(tasks) || tasks[index].Text != text {
		return Refused(halyard.Problem{Code: halyard.CodeStale, Path: "/fields/content", Subject: s.Subject,
			Detail: T(l, "Changed by someone else.")}), nil
	}
	content, ok := vocab.TickTask(ec.e.Content, index, done)
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeStale, Path: "/fields/content", Subject: s.Subject,
			Detail: T(l, "Changed by someone else.")}), nil
	}
	return es.writeBody(ctx, s, content)
}

// delete deletes the entity and opens the page that offers undo, as a
// task (a dialog over the screen below).
func (ec *entityCtx) delete(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	addr := ec.writeAddr()
	if err := ec.in.API.Do(ctx, http.MethodDelete, entityAPIPath(ec.plural, addr), nil, nil); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return &halyard.Outcome{Outcome: halyard.Stored, Intent: halyard.IntentTask,
		To: inSpace(ec.in.Target.Space, "/deleted/"+url.PathEscape(ec.typ)+"/"+url.PathEscape(addr))}, nil
}

// entityAPIPath is the rela path of one entity, for writes: no world, no
// as_of.
func entityAPIPath(plural, addr string) string {
	return apiV1 + url.PathEscape(plural) + "/" + url.PathEscape(addr)
}

// entityPatch is the body of PATCH /{plural}/{id}.
type entityPatch struct {
	Properties    map[string]any             `json:"properties,omitempty"`
	Unset         []string                   `json:"properties_unset,omitempty"`
	Content       *string                    `json:"content,omitempty"`
	Relations     map[string]relationsUpdate `json:"relations,omitempty"`
	Preconditions *v1.Preconditions          `json:"preconditions,omitempty"`
}

// relationsUpdate is the JSON:API wrapper of one relation in a write: the
// full list in Data, or a delta in Add and Remove.
type relationsUpdate struct {
	Data   *[]v1.ResourceIdentifier `json:"data,omitempty"`
	Add    []v1.ResourceIdentifier  `json:"add,omitempty"`
	Remove []v1.ResourceIdentifier  `json:"remove,omitempty"`
}

func patchEntity(ctx context.Context, api API, plural, addr string, p entityPatch) (*v1.Entity, error) {
	if p.Preconditions != nil && len(p.Preconditions.Properties) == 0 && p.Preconditions.Content == nil &&
		p.Preconditions.Relations == nil {

		p.Preconditions = nil
	}
	var out v1.Entity
	if err := api.Do(ctx, http.MethodPatch, entityAPIPath(plural, addr), p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// readEntity reads one entity for a form or a submit.
func readEntity(ctx context.Context, api API, plural, addr string, rd source.Read) (*v1.Entity, error) {
	var out v1.Entity
	if err := api.Do(ctx, http.MethodGet, source.EntityPath(plural, addr, rd), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
