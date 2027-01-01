package pages

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// propKind is how a property is entered.
type propKind int

const (
	kindText propKind = iota
	kindLongText
	kindChoice
	kindMultiChoice
	kindLines
	kindBoolean
	kindDate
	kindNumber
	// kindDateTime is a date-time, edited as a wall-clock time in the
	// server's zone (vocab.InputDatetime).
	kindDateTime
	// kindExternalRef is the id of a record in another system: read only,
	// shown in forms with the system that sets it.
	kindExternalRef
	kindFile
	kindNone
)

// kindOf is the input kind of property prop of the metamodel, with widget
// the config's widget override ("" for none).
func kindOf(schema *v1.Schema, prop v1.PropertyDef, widget string) propKind {
	values := propValues(schema, prop)
	switch {
	case prop.Type == "file":
		return kindFile
	case prop.Type == typeExternalRef:
		return kindExternalRef
	case prop.Rows != nil:
		return kindNone
	case prop.List && len(values) > 0:
		return kindMultiChoice
	case prop.List:
		return kindLines
	case len(values) > 0:
		return kindChoice
	}
	switch prop.Type {
	case "boolean", "bool":
		return kindBoolean
	case "date":
		return kindDate
	case "datetime":
		return kindDateTime
	case "integer", "int", "number", "float", "decimal", "money", "duration":
		return kindNumber
	case "text", "markdown", "rrule":
		return kindLongText
	}
	if widget == "textarea" || widget == "markdown" || widget == "rrule" {
		return kindLongText
	}
	return kindText
}

// propValues are the allowed values of prop: its own or its custom type's.
func propValues(schema *v1.Schema, prop v1.PropertyDef) []string {
	if len(prop.Values) > 0 {
		return prop.Values
	}
	if schema != nil {
		if t, ok := schema.Types[prop.Type]; ok {
			return t.Values
		}
	}
	return nil
}

// valueLabel is the display label of value v of prop: the configured label,
// else v with `-` and `_` read as spaces and a capital first letter.
func valueLabel(schema *v1.Schema, prop v1.PropertyDef, v string) string {
	if l := prop.Labels[v]; l != "" {
		return l
	}
	if schema != nil {
		if t, ok := schema.Types[prop.Type]; ok && t.Labels[v] != "" {
			return t.Labels[v]
		}
	}
	return humanize(v)
}

// humanize is a value without a label as the SPA shows it: each word
// capitalized, as its badge's CSS `capitalize` does (see [Values]).
func humanize(v string) string { return capitalizeWords(v) }

// propLabel is the display label of property name.
func propLabel(prop v1.PropertyDef, name string) string {
	if prop.Label != "" {
		return prop.Label
	}
	return humanize(name)
}

// displayValue is the text of a stored value for display, with enum values
// as their labels.
func displayValue(l Lang, schema *v1.Schema, prop v1.PropertyDef, v any) string {
	values := propValues(schema, prop)
	label := func(s string) string {
		if slices.Contains(values, s) {
			return valueLabel(schema, prop, s)
		}
		if prop.Type == "rrule" {
			return shownRecurrence(l, s)
		}
		if isDateType(prop.Type) {
			return shownDate(l, calendarValue(prop.Type, s))
		}
		return s
	}
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return label(t)
	case bool:
		if t {
			return T(l, "Yes")
		}
		return T(l, "No")
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			parts = append(parts, displayValue(l, schema, prop, x))
		}
		return strings.Join(parts, ", ")
	case []string:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			parts = append(parts, label(x))
		}
		return strings.Join(parts, ", ")
	}
	return valueText(v)
}

// fieldInput is the one input of the field action for property name, with
// its current value v. transitions, when not nil, are the moves rela allows
// from the current value; options are the per-value verdicts of `_fields`.
func fieldInput(l Lang, schema *v1.Schema, name string, prop v1.PropertyDef, widget string, v any,
	transitions []v1.Transition, options map[string]bool) (formInput, bool) {
	in := formInput{Name: "value", Label: propLabel(prop, name), Required: prop.Required}
	switch kindOf(schema, prop, widget) {
	case kindText:
		in.Type, in.Value = "text", stringValue(v)
	case kindLongText:
		in.Type, in.Value = "longtext", stringValue(v)
		if prop.Type == "rrule" || widget == "rrule" {
			in.Format = "x-rrule"
		} else if prop.Type == "markdown" || widget == "markdown" {
			in.Format = formatMarkdown
		}
	case kindLines:
		in.Type, in.Value = "longtext", strings.Join(stringList(v), "\n")
	case kindBoolean:
		b, _ := v.(bool)
		in.Type, in.Value = "boolean", b
	case kindDate:
		in.Type, in.Value = "date", calendarValue(prop.Type, stringValue(v))
	case kindDateTime:
		in.Type, in.Value, in.Pattern = vocab.InputDatetime, localValue(stringValue(v)), vocab.DatetimePattern
		in.Help = zoneHelp(l)
	case kindExternalRef:
		id, _ := externalRef(v)
		in.Type, in.Value, in.Readonly, in.Required = "text", id, true, false
		in.Help = syncHelp(l, prop.System)
	case kindNumber:
		in.Type = "number"
		if f, ok := v.(float64); ok {
			in.Value = f
		} else if raw, ok := v.(string); ok {
			// Form defaults arrive as strings even for numeric properties.
			if n, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
				in.Value = n
			}
		}
		if prop.Min != nil {
			m := float64(*prop.Min)
			in.Min = &m
		}
		if prop.Max != nil {
			m := float64(*prop.Max)
			in.Max = &m
		}
		if prop.Type == "integer" || prop.Type == "int" {
			one := 1.0
			in.Step = &one
		}
	case kindChoice:
		in.Type, in.Value = "choice", stringValue(v)
		in.Choices = choicesOf(schema, prop, stringValue(v), transitions, options)
	case kindMultiChoice:
		in.Type, in.Value = "multichoice", stringList(v)
		in.Choices = choicesOf(schema, prop, "", nil, options)
	default:
		return formInput{}, false
	}
	return in, true
}

// choicesOf lists the choices of prop. With transitions, only the current
// value and the targets rela allows; options drop values rela refuses.
func choicesOf(schema *v1.Schema, prop v1.PropertyDef, current string, transitions []v1.Transition,
	options map[string]bool) []choice {
	var out []choice
	if transitions != nil {
		if current != "" {
			out = append(out, choice{Value: current, Label: valueLabel(schema, prop, current)})
		}
		for _, t := range transitions {
			if !t.Allowed || t.To == current {
				continue
			}
			label := t.Label
			if label == "" {
				label = valueLabel(schema, prop, t.To)
			}
			out = append(out, choice{Value: t.To, Label: label})
		}
		return out
	}
	for _, v := range propValues(schema, prop) {
		if ok, set := options[v]; set && !ok && v != current {
			continue
		}
		out = append(out, choice{Value: v, Label: valueLabel(schema, prop, v)})
	}
	return out
}

// withChoiceColors gives each choice of choice input the swatch rela
// shows the value of property name of entity type typ with
// (Values.Swatch), so the client draws the chosen value as a field view
// draws its recognition color. Values without a style get none; another
// input is unchanged.
func withChoiceColors(in formInput, vals Values, typ, name string) formInput {
	if in.Type != "choice" && in.Type != "multichoice" {
		return in
	}
	for _, c := range in.Choices {
		if color := vals.Swatch(typ, name, c.Value); color != nil {
			in.Colors = append(in.Colors, vocab.ColorLook(c.Value, *color))
		}
	}
	return in
}

func stringValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	}
	return valueText(v)
}

func stringList(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, stringValue(x))
		}
		return out
	case string:
		if t == "" {
			return []string{}
		}
		return []string{t}
	}
	return []string{}
}

// errEmpty is the error of wireValue for a value that clears the property.
var errEmpty = errors.New("empty value")

// Errors of submitted values.
var (
	errEmptyText = errors.New("text is required")
	errNoChoice  = errors.New("pick one of the choices")
	errReadOnly  = errors.New("this value is set by a sync and cannot be changed here")
)

// wireValue converts the submitted value raw of an input of kind k to the
// JSON value rela stores. An empty value is errEmpty: the property is then
// unset.
func wireValue(k propKind, prop v1.PropertyDef, raw any) (any, error) {
	return wireValueWas(k, prop, raw, nil)
}

// wireValueWas is wireValue for a property whose stored value is prev: a
// date-time the user left as it was keeps prev's instant.
func wireValueWas(k propKind, prop v1.PropertyDef, raw, prev any) (any, error) {
	switch k {
	case kindDateTime:
		s, ok := raw.(string)
		if !ok {
			return nil, errors.New("want a date and time")
		}
		if strings.TrimSpace(s) == "" {
			return nil, errEmpty
		}
		return parseDateTime(s, stringValue(prev))
	case kindExternalRef:
		return nil, errReadOnly
	case kindText, kindLongText, kindDate, kindChoice:
		s, ok := raw.(string)
		if !ok {
			return nil, errors.New("want text")
		}
		if strings.TrimSpace(s) == "" {
			return nil, errEmpty
		}
		return s, nil
	case kindLines:
		s, ok := raw.(string)
		if !ok {
			return nil, errors.New("want text")
		}
		var out []string
		for line := range strings.SplitSeq(s, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
		if len(out) == 0 {
			return nil, errEmpty
		}
		return out, nil
	case kindMultiChoice:
		list, ok := raw.([]any)
		if !ok {
			return nil, errors.New("want a list")
		}
		out := make([]string, 0, len(list))
		for _, x := range list {
			s, ok := x.(string)
			if !ok {
				return nil, errors.New("want a list of text")
			}
			out = append(out, s)
		}
		if len(out) == 0 {
			return nil, errEmpty
		}
		return out, nil
	case kindBoolean:
		b, ok := raw.(bool)
		if !ok {
			return nil, errors.New("want yes or no")
		}
		return b, nil
	case kindNumber:
		switch t := raw.(type) {
		case float64:
			if (prop.Type == "integer" || prop.Type == "int") && t != math.Trunc(t) {
				return nil, errors.New("want a whole number")
			}
			return t, nil
		case string:
			if strings.TrimSpace(t) == "" {
				return nil, errEmpty
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
			if err != nil {
				return nil, errors.New("want a number")
			}
			return f, nil
		case nil:
			return nil, errEmpty
		}
		return nil, errors.New("want a number")
	}
	return nil, errors.New("this property cannot be set here")
}
