package pages

import (
	"cmp"
	"context"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
)

// Forms (core 6.5). A page builder declares the input an action needs with
// [withForm] or [pageForm]; the router then places it ([placeForms]):
//
//   - An open action's form is a query form on the page itself, at the top.
//   - [pageForm] keeps a submit's form on the page itself, after its
//     content: form pages, quick add, the comment composer.
//   - A page or markup submit with [withForm] becomes an open action, as a
//     task, to the action form page (see [buildActForm]).
//   - A field submit with [withForm] becomes an open field action to the
//     action form page; the class's edit list still gates it.
//   - A block or gesture submit with [withForm] stays a submit. Sent
//     without values, as a drop twin, a drag twin or a bulk submit, it is
//     refused with needs_input and the action form page (core 7.2).

// formInput is one input of a form; it becomes a halyard.input@1 block.
type formInput struct {
	// Span is the requested width in twelfths. Zero keeps a full row.
	Span     int
	Name     string
	Label    string
	Type     string
	Required bool
	Readonly bool
	// Value is the initial value: a string, bool, number, or a list of
	// strings for multichoice.
	Value       any
	Choices     []choice
	Help        string
	Placeholder string
	// Hints (core 6.5.3). Advisory only: the server checks every value.
	Min, Max, Step       *float64
	MinLength, MaxLength int
	Pattern              string
	// Source is the picker page of a relation input (core 6.5.2).
	Source string
	// Create are the create pages of a relation input (core 6.5.2).
	Create []baseline.Create
	// Suggest are the suggestion lists of a Markdown input (core 6.5.2).
	Suggest []baseline.Suggest
	// Format is the kind of text of a longtext input, such as markdown.
	Format string
	// FromProp names a string prop of the subject block that gives the
	// initial value on the action form page, when Value is nil.
	FromProp string
	// Group is the heading of the section the input sits in, such as a
	// wizard step. Inputs of one group are adjacent.
	Group      string
	WizardStep int
	// GroupText opens the input's group, such as a wizard step's
	// description. Only the group's first input gives it.
	GroupText string
	// Colors are the swatches (recognition colors) of the choices of a
	// choice input, keyed by choice value and sent as
	// halyard-components.looks@1 (vocabulary 8.1).
	Colors []vocab.Look
}

// choice is one option of a choice input.
type choice = baseline.Choice

// Input types and formats rela uses beyond the core's plain names.
const (
	inputFile      = action.InputFile
	formatMarkdown = action.FormatMarkdown
)

// formProp is the action prop that carries a declared form until the
// router places it. It never reaches a client.
const formProp = "rela.form"

// actionForm is the form an action needs.
type actionForm struct {
	inputs []formInput
	// onPage keeps a submit's form on its own page.
	onPage bool
	// v are the version tokens of the form, by field (core 6.5).
	v map[string]string
	// label names the form; empty for the action's label.
	label string
	// edit marks a form that changes what is there; its action form page
	// saves rather than repeating the action's label.
	edit bool
	// inline keeps a field submit a submit, edited in its cell through
	// props.edit (vocabulary 5.2); a client that sends no value is asked
	// on the action form page (needs_input).
	inline bool
}

// withForm declares that a needs inputs; the user fills them on a page of
// their own (see the package comment above).
func withForm(a halyard.Action, inputs ...formInput) halyard.Action {
	return setForm(a, &actionForm{inputs: inputs})
}

// pageForm declares that a page-level submit a needs inputs that stay on
// a's page, with version tokens v by field (nil for none).
func pageForm(a halyard.Action, v map[string]string, inputs ...formInput) halyard.Action {
	return setForm(a, &actionForm{inputs: inputs, onPage: true, v: v})
}

// editForm is [withForm] for an action that edits what is there, such as
// a field or the description.
func editForm(a halyard.Action, inputs ...formInput) halyard.Action {
	return setForm(a, &actionForm{inputs: inputs, edit: true})
}

// inlineForm is [editForm] for a field submit a client may edit in place:
// props.edit describes the cell's input, and the form page stays for a
// client that does not know it.
func inlineForm(a halyard.Action, e vocab.Edit, inputs ...formInput) halyard.Action {
	props := make(map[string]any, len(a.Props)+1)
	maps.Copy(props, a.Props)
	if e.Choices == nil {
		e.Choices = []baseline.Choice{}
	}
	props["edit"] = e.Encode()
	a.Props = props
	return setForm(a, &actionForm{inputs: inputs, edit: true, inline: true})
}

// namedForm sets the label of a's declared form, such as the page title,
// so the form is not headed by its submit label.
func namedForm(a halyard.Action, label string) halyard.Action {
	if f, ok := actionFormOf(&a); ok {
		g := *f
		g.label = label
		a = setForm(a, &g)
	}
	return a
}

func setForm(a halyard.Action, f *actionForm) halyard.Action {
	props := make(map[string]any, len(a.Props)+1)
	for k, v := range a.Props {
		props[k] = v
	}
	props[formProp] = f
	a.Props = props
	return a
}

// actionFormOf is the form declared on a.
func actionFormOf(a *halyard.Action) (*actionForm, bool) {
	f, ok := a.Props[formProp].(*actionForm)
	return f, ok
}

// formInputs are the inputs declared on a; nil for none.
func formInputs(a *halyard.Action) []formInput {
	if f, ok := actionFormOf(a); ok {
		return f.inputs
	}
	return nil
}

// addInputs appends inputs to a's declared form.
func addInputs(a *halyard.Action, inputs ...formInput) {
	f, ok := actionFormOf(a)
	if !ok {
		*a = withForm(*a)
		f, _ = actionFormOf(a)
	}
	f.inputs = append(f.inputs, inputs...)
}

// stripForm removes the declared form from a.
func stripForm(a *halyard.Action) {
	if _, ok := a.Props[formProp]; !ok {
		return
	}
	props := make(map[string]any, len(a.Props))
	for k, v := range a.Props {
		if k != formProp {
			props[k] = v
		}
	}
	if len(props) == 0 {
		props = nil
	}
	a.Props = props
}

// formID is the id of the form markup of action id.
func formID(action string) string { return "form:" + action }

// inputBlock is the halyard.input@1 block of in, with id.
func inputBlock(id string, in formInput) halyard.Block {
	p := baseline.InputV1{Name: in.Name, Input: in.Type, Required: in.Required, Readonly: in.Readonly,
		Choices: in.Choices, Help: in.Help, Placeholder: in.Placeholder, Pattern: in.Pattern, Source: in.Source, Format: in.Format,
		MinLength: int64(in.MinLength), MaxLength: int64(in.MaxLength),
		Min: numberHint(in.Min), Max: numberHint(in.Max), Step: numberHint(in.Step)}
	if p.Choices == nil {
		p.Choices = []choice{}
	}
	p.Create, p.Suggest = in.Create, in.Suggest
	if p.Create == nil {
		p.Create = []baseline.Create{}
	}
	if p.Suggest == nil {
		p.Suggest = []baseline.Suggest{}
	}
	switch in.Type {
	case action.InputMultichoice:
		p.Values = stringList(in.Value)
	case inputFile:
		// A file input has no initial value (core 6.5.2).
	default:
		p.Value = valueString(in.Value)
	}
	if p.Values == nil {
		p.Values = []string{}
	}
	b := halyard.Block{ID: id, Type: baseline.TypeInputV1, Label: in.Label, Props: p.Encode()}
	// The binding drops the decoration for a client without it in its caps.
	if d, ok := vocab.Looks(in.Colors); ok && (in.Type == "choice" || in.Type == "multichoice") {
		b.Decor = []halyard.Decoration{d}
	}
	return b
}

func numberHint(f *float64) string {
	if f == nil {
		return ""
	}
	return strconv.FormatFloat(*f, 'f', -1, 64)
}

// valueString is v as the string value of an input; a list joins with
// commas.
func valueString(v any) string {
	switch t := v.(type) {
	case []string:
		return strings.Join(t, ", ")
	case []any:
		return strings.Join(stringList(t), ", ")
	}
	return stringValue(v)
}

// fieldRows maps each authored row to a Halyard grid. Reduce twelfths
// to the smallest equivalent grid so a pair of halves needs just two
// minimum-width cells. Compact clients keep a single column.
func fieldRows(parent string, spans []int, blocks []halyard.Block) []halyard.Markup {
	var rows []halyard.Markup
	for i := 0; i < len(spans); {
		j, total, unit := i, 0, 12
		for j < len(spans) {
			span := spans[j]
			if span <= 0 || span+total > 12 {
				break
			}
			total += span
			for n := span; n != 0; {
				unit, n = n, unit%n
			}
			j++
		}
		if j == i || unit == 12 {
			i++
			continue
		}
		cols := func(n int) *vocab.Cols {
			width := int64(n / unit)
			return &vocab.Cols{Compact: 1, Medium: width, Expanded: width, Wide: width}
		}
		rows = append(rows, halyard.Markup{ID: blocks[i].ID + ":row", Kind: vocab.TypeGridV1, Parent: parent,
			Start: blocks[i].ID, End: blocks[j-1].ID, Props: vocab.GridV1{Cols: cols(12), Proportional: true}.Encode()})
		for k := i; k < j; k++ {
			if spans[k] > unit {
				blocks[k].Decor = append(blocks[k].Decor, halyard.Decoration{Name: vocab.TypeColspanV1, Props: vocab.ColspanV1{Cols: cols(spans[k])}.Encode()})
			}
		}
		i = j
	}
	return rows
}

// formBlocks are the blocks and markup of a form with id over inputs,
// labelled label: the input blocks, and a section per input group. lead
// are blocks that open the form, such as an introduction.
func formBlocks(id, label string, v map[string]string, lead []halyard.Block, inputs []formInput) ([]halyard.Block, []halyard.Markup) {
	blocks := slices.Clone(lead)
	var markup []halyard.Markup
	for i := 0; i < len(inputs); {
		g, start := inputs[i].Group, id+":"+inputs[i].Name
		step := id + ":step:" + strconv.Itoa(len(markup)+1)
		if g != "" && inputs[i].GroupText != "" {
			start = step + ":text"
			blocks = append(blocks, halyard.Block{ID: start, Type: vocab.TypeTextV1,
				Props: vocab.TextV1{Text: inputs[i].GroupText, Markdown: inputs[i].GroupText}.Encode()})
		}
		var spans []int
		j := i
		for j < len(inputs) && inputs[j].Group == g && inputs[j].WizardStep == inputs[i].WizardStep {
			blocks = append(blocks, inputBlock(id+":"+inputs[j].Name, inputs[j]))
			spans = append(spans, inputs[j].Span)
			j++
		}
		parent := id
		if g != "" {
			parent = step
			markup = append(markup, halyard.Markup{ID: step, Kind: baseline.TypeSectionV1, Label: g, Parent: id,
				Start: start, End: id + ":" + inputs[j-1].Name})
		}
		markup = append(markup, fieldRows(parent, spans, blocks[len(blocks)-len(spans):])...)
		i = j
	}
	if len(blocks) == 0 {
		return nil, nil
	}
	if len(inputs) > 0 && inputs[0].WizardStep > 0 {
		var steps vocab.StepsV1
		for _, m := range markup {
			if m.Parent == id && m.Kind == baseline.TypeSectionV1 {
				steps.Sections = append(steps.Sections, m.ID)
				steps.Steps = append(steps.Steps, vocab.Step{Label: m.Label})
			}
		}
		if len(steps.Steps) > 1 {
			steps.Numbered = true
			blocks = slices.Insert(blocks, 0, halyard.Block{ID: id + ":navigation", Type: vocab.TypeStepsV1, Label: label, Props: steps.Encode()})
		}
	}
	form := halyard.Markup{ID: id, Kind: baseline.TypeFormV1, Label: label,
		Start: blocks[0].ID, End: blocks[len(blocks)-1].ID, V: v}
	return blocks, append([]halyard.Markup{form}, markup...)
}

// placement is what [placeForms] did to a page's actions.
type placement struct {
	// declared maps the id of each submit with a form to the action as
	// declared, form included; the page's submit gets that action.
	declared map[string]halyard.Action
	// onPage are the ids of submits whose form is on the page.
	onPage map[string]bool
	// ask are the ids of block and gesture submits that need input.
	ask map[string]bool
}

// placeForms places the declared forms of b's page (see the package
// comment above) and wraps b's submit to match. t is the page's target.
func placeForms(ctx context.Context, t Target, b *Built) {
	p := b.Page
	if p == nil {
		return
	}
	pl := placement{declared: map[string]halyard.Action{}, onPage: map[string]bool{}, ask: map[string]bool{}}
	var top, bottom []halyard.Block
	var markup []halyard.Markup
	for i := range p.Actions {
		a := &p.Actions[i]
		f, ok := actionFormOf(a)
		if !ok {
			continue
		}
		if b.declared == nil {
			b.declared = map[string]halyard.Action{}
		}
		b.declared[a.ID] = *a
		if a.Kind == halyard.KindSubmit {
			pl.declared[a.ID] = *a
		}
		stripForm(a)
		switch {
		case a.Kind == halyard.KindOpen || f.onPage && a.Scope.Level == halyard.LevelPage:
			id := formID(a.ID)
			blocks, ms := formBlocks(id, cmp.Or(f.label, a.Label), f.v, nil, f.inputs)
			if len(blocks) == 0 {
				continue
			}
			if a.Kind == halyard.KindOpen {
				top = append(top, blocks...)
			} else {
				bottom = append(bottom, blocks...)
				pl.onPage[a.ID] = true
			}
			markup = append(markup, ms...)
			a.Scope, a.Form = halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: id}}, id
		case a.Kind != halyard.KindSubmit || len(f.inputs) == 0:
		case a.Scope.Level == halyard.LevelPage || a.Scope.Level == halyard.LevelMarkup:
			subject := ""
			if a.Scope.Level == halyard.LevelMarkup {
				subject = "{id}"
			}
			openActForm(a, actPath(t, a.ID, subject, "", "", ""))
		case a.Scope.Level == halyard.LevelField && f.inline:
			pl.ask[a.ID] = true
		case a.Scope.Level == halyard.LevelField:
			openActForm(a, actPath(t, a.ID, "{id}", a.Scope.Field, "", ""))
		default:
			pl.ask[a.ID] = true
		}
	}
	if len(top)+len(bottom) > 0 {
		p.Blocks = append(append(top, p.Blocks...), bottom...)
		p.Markup = append(p.Markup, markup...)
	}
	if len(pl.declared) == 0 {
		return
	}
	inner := b.Submit
	subject := p.Subject
	b.Submit = func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		if inner == nil {
			return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
				Detail: T(ctx, "This action is not available.")}), nil
		}
		d, ok := pl.declared[a.ID]
		switch {
		case !ok:
			return inner(ctx, a, s)
		case pl.onPage[a.ID]:
			form := s.Subject
			s2 := *s
			s2.Subject = subject
			o, err := inner(ctx, &d, &s2)
			formSubjects(o, subject, form)
			return o, err
		case pl.ask[a.ID] && s.Values == nil:
			return askInput(ctx, t, a, s), nil
		}
		return inner(ctx, &d, s)
	}
}

// openActForm turns submit a into an open action to its form page at to.
func openActForm(a *halyard.Action, to string) {
	a.Kind, a.To, a.Intent, a.Prefetch = halyard.KindOpen, to, "task", halyard.PrefetchIntent
	a.Confirm, a.Touches, a.Optimistic, a.Order, a.Many = "", nil, "", "", false
	if a.Weight == "danger" {
		a.Weight = ""
	}
}

// formSubjects moves the problems of o about subject, or about nothing,
// to form.
func formSubjects(o *halyard.Outcome, subject, form string) {
	if o == nil {
		return
	}
	for _, ps := range [][]halyard.Problem{o.Refused, o.Warnings} {
		for i := range ps {
			if ps[i].Subject == subject || ps[i].Subject == "" {
				ps[i].Subject = form
			}
		}
	}
}

// askInput refuses submit s of a with needs_input and the action form page
// (core 7.2). A bulk submit's subjects are kept for the user, with an
// expiry, under a token the path names.
func askInput(ctx context.Context, t Target, a *halyard.Action, s *halyard.Submit) *halyard.Outcome {
	bulk := ""
	if len(s.Subjects) > 0 {
		bulk = bulkSubjects.put(principalOf(ctx), slices.Clone(s.Subjects))
	}
	o := Refused(halyard.Problem{Code: halyard.CodeNeedsInput, Subject: s.Subject,
		Detail: T(ctx, "This action needs more input.")})
	o.To = actPath(t, a.ID, s.Subject, s.Field, s.Target, bulk)
	return o
}

// bulkSubjects holds the subjects of a bulk submit that needs input.
var bulkSubjects tokenStore[[]string]

// actRoute is the first segment of the action form page.
const actRoute = "act"

// actPath is the path of the form page of action id of the page at t, for
// subject, field, drop target and bulk token, each optional. subject may
// be the placeholder {id}.
func actPath(t Target, id, subject, field, target, bulk string) string {
	var b strings.Builder
	b.WriteString(inSpace(t.Space, "/"+actRoute))
	b.WriteString("?on=" + url.QueryEscape(targetPath(t)) + "&a=" + url.QueryEscape(id))
	if subject == "{id}" {
		b.WriteString("&s={id}")
	} else if subject != "" {
		b.WriteString("&s=" + url.QueryEscape(subject))
	}
	for _, kv := range [][2]string{{"f", field}, {"t", target}, {"k", bulk}} {
		if kv[1] != "" {
			b.WriteString("&" + kv[0] + "=" + url.QueryEscape(kv[1]))
		}
	}
	return b.String()
}

// targetPath is the Halyard path of t, with its query.
func targetPath(t Target) string {
	p := formPath(t)
	if len(t.Query) > 0 {
		p += "?" + t.Query.Encode()
	}
	return p
}

// EditorInput and EditorForm share Sail's baseline form encoding with the
// local document designer. They do not grant any access to a project.
type EditorInput = formInput

func EditorForm(p *halyard.Page, label string, fields []EditorInput) {
	const id = "form:edit"
	p.Blocks, p.Markup = formBlocks(id, p.Title, nil, nil, fields)
	p.Actions = append(p.Actions, halyard.Action{ID: "save", Label: label, Weight: "main", Kind: halyard.KindSubmit, Form: id, Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: id}}})
}
