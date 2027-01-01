package pages

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"

	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
	"github.com/sourcehaven-bv/halyard/go/server"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// ReadError maps the error of a read for a page to the page's error: a
// 400, 404 or 410 from rela is [server.ErrNotFound], so a hidden entity is
// indistinguishable from a missing one; a 403, which rela answers only for
// a config capability, is [server.ErrForbidden]. Anything else is an
// internal error.
func ReadError(err error) error {
	p := source.AsAPIError(err)
	if p == nil {
		return err
	}
	switch p.Status {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusGone:
		return fmt.Errorf("%w: rela answered %d", server.ErrNotFound, p.Status)
	case http.StatusForbidden:
		return fmt.Errorf("%w: rela answered %d", server.ErrForbidden, p.Status)
	}
	return err
}

// Refused is a refused outcome with problems.
func Refused(problems ...halyard.Problem) *halyard.Outcome {
	return &halyard.Outcome{Outcome: halyard.Refused, Refused: problems}
}

// Stored is a stored outcome with rela's warnings on subject.
func Stored(subject string, warnings []v1.Warning) *halyard.Outcome {
	out := &halyard.Outcome{Outcome: halyard.Stored}
	for _, w := range warnings {
		out.Warnings = append(out.Warnings, halyard.Problem{
			Code: w.Code, Path: FieldPointer(w.Path), Subject: subject, Detail: w.Detail,
		})
	}
	return out
}

// WriteOutcome maps the error of a write on subject to a refused outcome:
// 412 is stale with the conflicting fields, 403 forbidden, 404 not_found,
// 400 and 422 invalid with rela's field errors, 409 conflict. A refusal of
// the loopback itself (401, 405) or a transport failure stays an error,
// because it is a fault of the server, not of the user's write.
func WriteOutcome(l Lang, subject string, err error) (*halyard.Outcome, error) {
	p := source.AsAPIError(err)
	if p == nil {
		return nil, err
	}
	switch p.Status {
	case http.StatusPreconditionFailed:
		return Refused(staleProblems(l, subject, p)...), nil
	case http.StatusForbidden:
		return Refused(halyard.Problem{Code: halyard.CodeForbidden, Subject: subject,
			Detail: titleOr(p, T(l, "You may not do this."))}), nil
	case http.StatusNotFound, http.StatusGone:
		return Refused(halyard.Problem{Code: halyard.CodeNotFound, Subject: subject, Detail: T(l, "No such item.")}), nil
	case http.StatusConflict:
		return Refused(halyard.Problem{Code: halyard.CodeConflict, Subject: subject,
			Detail: titleOr(p, T(l, "This conflicts with the stored data."))}), nil
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return Refused(invalidProblems(l, subject, p)...), nil
	}
	return nil, errors.Join(errors.New("pages: write failed"), err)
}

func staleProblems(l Lang, subject string, p *source.APIError) []halyard.Problem {
	var out []halyard.Problem
	if p.Conflicts != nil {
		for _, name := range slices.Sorted(maps.Keys(p.Conflicts.Properties)) {
			out = append(out, halyard.Problem{
				Code: halyard.CodeStale, Path: "/fields/" + name, Subject: subject, Detail: T(l, "Changed by someone else."),
			})
		}
	}
	if len(out) == 0 {
		out = append(out, halyard.Problem{Code: halyard.CodeStale, Subject: subject, Detail: T(l, "Changed by someone else.")})
	}
	return out
}

func invalidProblems(l Lang, subject string, p *source.APIError) []halyard.Problem {
	var out []halyard.Problem
	for _, e := range p.Errors {
		detail := e.Message
		if detail == "" {
			detail = e.Detail
		}
		out = append(out, halyard.Problem{
			Code: halyard.CodeInvalid, Path: FieldPointer(e.Source.Pointer), Subject: subject, Detail: detail,
		})
	}
	if len(out) == 0 {
		out = append(out, halyard.Problem{Code: halyard.CodeInvalid, Subject: subject,
			Detail: titleOr(p, T(l, "The value is not valid."))})
	}
	return out
}

func titleOr(p *source.APIError, fallback string) string {
	if p.Title != "" {
		return p.Title
	}
	return fallback
}

// FieldPointer maps a JSON pointer into a rela entity to one into a Halyard
// block's fields: /properties/<name>... becomes /fields/<name>.... Other
// pointers are kept.
func FieldPointer(ptr string) string {
	if rest, ok := strings.CutPrefix(ptr, "/properties/"); ok {
		return "/fields/" + rest
	}
	return ptr
}

// stubPage is a page of the baseline vocabulary only: a section titled
// title over one entry that says the lens is not in this UI yet.
func stubPage(l Lang, title, lens string) *halyard.Page {
	entry := baseline.EntryV1{
		Fields: []baseline.Field{{Label: T(l, "Lens"), Value: lens}},
		Text:   T(l, "This view is not available in the Halyard UI yet."),
	}
	return &halyard.Page{
		Title: title,
		Blocks: []halyard.Block{{
			ID: "stub", Type: baseline.TypeEntryV1, Label: title, Props: entry.Encode(),
		}},
		Markup: []halyard.Markup{{
			ID: "main", Kind: baseline.TypeSectionV1, Label: title, Start: "stub", End: "stub",
		}},
	}
}

// Values shows entity values as the SPA does. An enum value shows its
// display label from the schema (the property's or its custom type's
// `labels`), else the raw value with each word capitalized, as the SPA's
// badge does with CSS `capitalize`. A boolean shows Yes or No. A value with
// a style in the config's `styles:` gets a recognition color, a slot of
// the vocabulary palette (Swatch), and a tone when its style means a state
// (Tone). The config's color name itself is not sent: the client picks
// the colors. Display only: values stay rela's wire values.
type Values struct {
	lang   Lang
	schema *v1.Schema
	styles map[string]map[string]string
	// sail holds the operator's tones from `ui.sail.types`; they win over
	// the tone a style suggests.
	sail *sailconf.Config
}

// newValuesIn is [NewValues] for a build, with the operator's tones.
func newValuesIn(schema *v1.Schema, in Input) Values {
	v := NewValues(schema, in.Config, in.Lang)
	v.sail = in.Sail
	return v
}

// NewValues returns the Values of schema and cfg; either may be nil.
func NewValues(schema *v1.Schema, cfg *v1.Config, lang Lang) Values {
	v := Values{schema: schema, lang: lang}
	if cfg != nil {
		v.styles = cfg.Styles
	}
	return v
}

// prop returns property name of entity type typ and its custom type, if any.
func (v Values) prop(typ, name string) (v1.PropertyDef, *v1.CustomType, bool) {
	if v.schema == nil {
		return v1.PropertyDef{}, nil, false
	}
	p, ok := v.schema.Entities[typ].Properties[name]
	if !ok {
		return p, nil, false
	}
	if ct, ok := v.schema.Types[p.Type]; ok {
		return p, &ct, true
	}
	return p, nil, true
}

// Text is the display text of val, property name of entity type typ.
func (v Values) Text(typ, name string, val any) string {
	p, ct, ok := v.prop(typ, name)
	switch t := val.(type) {
	case nil:
		return ""
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			parts = append(parts, v.Text(typ, name, x))
		}
		return strings.Join(parts, ", ")
	case bool:
		if t {
			return T(v.lang, "Yes")
		}
		return T(v.lang, "No")
	case map[string]any:
		if ok && p.Type == typeExternalRef {
			id, _ := externalRef(t)
			return id
		}
	case string:
		if ok && p.Type == "rrule" {
			return shownRecurrence(v.lang, t)
		}
		if ok && isDateType(p.Type) {
			return shownDate(v.lang, calendarValue(p.Type, t))
		}
		if ok && t != "" && p.Display != nil && p.Display.Link && strings.TrimSpace(p.Display.LinkText) != "" {
			return strings.TrimSpace(p.Display.LinkText)
		}
		if !ok || (len(p.Values) == 0 && ct == nil) {
			return t
		}
		if l, ok := p.Labels[t]; ok && l != "" {
			return l
		}
		if ct != nil {
			if l, ok := ct.Labels[t]; ok && l != "" {
				return l
			}
		}
		return capitalizeWords(t)
	}
	return strProp(val)
}

// capitalizeWords upper-cases the first letter of each space-separated
// word, as CSS `text-transform: capitalize` does.
func capitalizeWords(s string) string {
	out := []rune(s)
	start := true
	for i, r := range out {
		if start {
			out[i] = unicode.ToUpper(r)
		}
		start = unicode.IsSpace(r)
	}
	return string(out)
}

// style is val, property name of entity type typ, as a string and its
// style class; class is "" for none. The styles map is keyed by the
// property's custom type, else by the property name; a value is keyed
// lower case with spaces as underscores (styleColors.ts). A list takes its
// first value.
func (v Values) style(typ, name string, val any) (value, class string) {
	if list, ok := val.([]any); ok {
		if len(list) == 0 {
			return "", ""
		}
		val = list[0]
	}
	s, ok := val.(string)
	if !ok || s == "" || v.styles == nil {
		return "", ""
	}
	p, _, _ := v.prop(typ, name)
	styles, ok := v.styles[p.Type]
	if !ok || p.Type == "" {
		styles = v.styles[name]
	}
	return s, styles[strings.ReplaceAll(strings.ToLower(s), " ", "_")]
}

// Swatch is the recognition color of val (vocabulary 2.1): its slot in
// the property's enum values, in schema order. Only a value the config
// styles gets one; nil for any other value.
func (v Values) Swatch(typ, name string, val any) *vocab.Swatch {
	s, cls := v.style(typ, name, val)
	if cls == "" {
		return nil
	}
	p, _, _ := v.prop(typ, name)
	sw := vocab.SlotOf(propValues(v.schema, p), s)
	return &sw
}

// Tone is the tone of val when its style means a state (valueTone), else
// "".
func (v Values) Tone(typ, name string, val any) string {
	if s := scalarText(val); s != "" {
		if t := v.sail.Tone(typ, name, s); t != "" {
			return t
		}
	}
	s, cls := v.style(typ, name, val)
	if cls == "" {
		return ""
	}
	return valueTone(s, styleHue(cls))
}

// valueTone is the tone of a styled value whose color means a state:
// by the value's name first (done is success, blocked is danger, overdue
// is a warning), else red is danger and green is success. Any other
// color only names a color and gives "".
func valueTone(value, hue string) string {
	switch strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(value)) {
	case "done", "completed", "complete", "closed", "resolved", "finished", "approved", "accepted", "passed":
		return vocab.ToneSuccess
	case "blocked", "failed", "rejected", "error":
		return vocab.ToneDanger
	case "overdue", "late", "at_risk":
		return vocab.ToneWarning
	case "on_hold", "waiting", "paused":
		return vocab.ToneWaiting
	case "in_progress", "doing", "active":
		return vocab.ToneActive
	}
	switch hue {
	case "red":
		return vocab.ToneDanger
	case "green":
		return vocab.ToneSuccess
	}
	return ""
}

// stateTone is the tone of a color that stands for a state, such as a
// matrix cell colored by its most severe value or a heat-map cell of a
// board: a rela tone name (error, warning, success, info, new), or a style
// class, color name or shade (`red/700`) whose hue is red, orange, yellow
// or green. "" for any other color.
func stateTone(c string) string {
	switch c {
	case "error", "danger":
		return vocab.ToneDanger
	case "warning":
		return vocab.ToneWarning
	case "success", "done":
		return vocab.ToneSuccess
	case "info", "new":
		return vocab.ToneInfo
	}
	hue := styleHue(c)
	if hue == "" {
		name, _, _ := strings.Cut(c, "/")
		hue = colorHue(name)
	}
	switch hue {
	case "red":
		return vocab.ToneDanger
	case "orange", "yellow":
		return vocab.ToneWarning
	case "green":
		return vocab.ToneSuccess
	}
	return ""
}

// styleHue is the hue of a style class the server emits: `badge-<hue>` or
// `kit-<hue>-<shade>`; "" for an operator color (`custom-<name>`).
func styleHue(cls string) string {
	if hue, ok := strings.CutPrefix(cls, "badge-"); ok {
		return colorHue(hue)
	}
	if rest, ok := strings.CutPrefix(cls, "kit-"); ok {
		hue, _, _ := strings.Cut(rest, "-")
		return colorHue(hue)
	}
	return ""
}

// colorHue is the canonical hue of a config color name
// (uiconf.ColorNames), or "" for an unknown name.
func colorHue(name string) string {
	switch name {
	case "grey", "gray", "slate":
		return "grey"
	case "orange", "amber":
		return "orange"
	case "violet", "purple":
		return "purple"
	case "red", "yellow", "green", "teal", "blue":
		return name
	}
	return ""
}

// Field is the display field of property name of an entity of type typ:
// key name, label label, the display text of val. Its look (color, tags,
// link), if any, is added to lk.
func (v Values) Field(typ, name, label string, val any, lk *FieldLook) baseline.Field {
	v.Decorate(typ, name, val, lk)
	f := baseline.Field{Field: name, Label: label, Value: v.Text(typ, name, val)}
	if p, _, ok := v.prop(typ, name); ok && isDateType(p.Type) {
		if s, isStr := val.(string); isStr {
			if kind, raw, _, ok := dateValue(v.lang, calendarValue(p.Type, s)); ok {
				f.Kind, f.Raw = kind, raw
			}
		}
	}
	return f
}

// joinMarkdown joins the non-empty Markdown parts with a blank line, for a
// view's lead text or its `footer` prop (vocabulary section 15).
func joinMarkdown(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "\n\n")
}

// sourceSwatches is the recognition color of each source of a calendar,
// gantt or sankey, by its config color: each source with a color gets
// its slot among the sources with a color, in the order given
// (vocabulary 2.1), and a source without one gets nil. The color name
// itself only picked the color in the SPA and is not sent.
func sourceSwatches(colors []string) []*vocab.Swatch {
	var set []string
	for i, c := range colors {
		if colorHue(c) != "" {
			set = append(set, strconv.Itoa(i))
		}
	}
	out := make([]*vocab.Swatch, len(colors))
	for i := range colors {
		if colorHue(colors[i]) != "" {
			sw := vocab.SlotOf(set, strconv.Itoa(i))
			out[i] = &sw
		}
	}
	return out
}

// scalarText is val, or the first item of a list, as app.yaml writes it:
// a string, a boolean or a number. Anything else is "".
func scalarText(val any) string {
	if list, ok := val.([]any); ok && len(list) > 0 {
		val = list[0]
	}
	switch t := val.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

// firstString is val as a string, or the first item of a list.
func firstString(val any) (string, bool) {
	if list, ok := val.([]any); ok {
		if len(list) == 0 {
			return "", false
		}
		val = list[0]
	}
	s, ok := val.(string)
	return s, ok && s != ""
}
