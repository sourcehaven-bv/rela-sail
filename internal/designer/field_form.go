//go:build sqlite

package designer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
)

type input = pages.EditorInput

var kinds = []baseline.Choice{
	{Value: "string", Label: "Text"}, {Value: "textarea", Label: "Long text"}, {Value: "markdown", Label: "Markdown"},
	{Value: "email", Label: "Email"}, {Value: "url", Label: "Link"}, {Value: "tags", Label: "Tags"},
	{Value: "integer", Label: "Whole number"}, {Value: "decimal", Label: "Decimal"}, {Value: "currency", Label: "Currency"},
	{Value: "date", Label: "Date"}, {Value: "datetime", Label: "Date and time"}, {Value: "rrule", Label: "Recurrence"},
	{Value: "boolean", Label: "Yes or no"}, {Value: "enum", Label: "Choice"}, {Value: "choices", Label: "Multiple choices"},
	{Value: "image", Label: "Image"}, {Value: "file", Label: "File"}, {Value: "rows", Label: "Rows"}, {Value: "external_ref", Label: "External reference"},
}

func kindLabel(f object) string {
	t := text(f["type"])
	disp := obj(f["display"])
	switch {
	case disp["image"] == true:
		t = "image"
	case disp["link"] == true:
		t = "url"
	case disp["currency"] != nil:
		t = "currency"
	case t == "sail_email":
		t = "email"
	case f["list"] == true && t == "enum":
		t = "choices"
	case f["list"] == true:
		t = "tags"
	}
	for _, k := range kinds {
		if k.Value == t {
			return k.Label
		}
	}
	return t
}

func nameInput(example string) input {
	return input{Name: "label", Label: "Label", Type: "text", Required: true, Placeholder: example}
}

func keyInput() input {
	return input{Name: "key", Label: "Key", Type: "text", Placeholder: "Generated from label", Help: "Lowercase letters, digits and underscores."}
}

func (d Draft) index(k, field string) int {
	for i := len(d.Changes) - 1; i >= 0; i-- {
		c := d.Changes[i]
		if c.Setting != nil && len(c.Setting.Path) >= 2 && c.Setting.Path[0] == "schema" && c.Setting.Path[1] == "entities" {
			p := c.Setting.Path
			if (len(p) < 3 || p[2] == k) && (len(p) < 4 || p[3] == "properties") && (len(p) < 5 || p[4] == field) {
				return -1
			}
		}
		if c.Entity == k && c.Field == field && field != "" && c.Kind == "addField" {
			return i
		}
	}
	return -1
}

func (d Draft) field(p screen, k, key string, f object) {
	labelField := nameInput("Due date")
	labelField.Value = f["label"]
	fields := []input{labelField}
	idx := d.index(k, key)
	kind := text(f["type"])
	if key == "" {
		p.Title = "New field"
		fields = append(fields, keyInput())
		kind = "string"
	} else {
		p.Title = "Edit " + label(f, key)
		if key != "title" && f["required"] != true {
			p.action("remove", "Remove field", "Remove this field from the copy? Its stored values may become inaccessible.")
		}
	}
	selectable := key == "" || idx >= 0
	if selectable {
		options := ""
		if idx >= 0 {
			kind = d.Changes[idx].Type
			options = d.Changes[idx].Options
		}
		available := slices.Clone(kinds)
		for _, key := range sortedKeys(obj(d.result.schema["types"])) {
			if !slices.ContainsFunc(available, func(o baseline.Choice) bool { return o.Value == key }) {
				available = append(available, baseline.Choice{Label: "Custom · " + title(key), Value: key})
			}
		}
		fields = append(fields, input{Name: "type", Label: "Type", Type: "choice", Choices: available, Value: kind, Required: true})
		for _, o := range optionFields {
			in := input{Name: o.id, Label: o.label, Type: "text", Placeholder: o.example, Help: o.help}
			if slices.Contains(o.kinds, kind) {
				in.Value = options
			}
			fields = append(fields, in)
		}
	} else {
		fields[0].Help = key + " · " + kindLabel(f)
	}
	if key != "title" && kind != "external_ref" && kind != "rows" || selectable {
		fields = append(fields, input{Name: "required", Label: "Required", Type: "boolean", Value: f["required"] == true})
	}
	if selectable || f["list"] != true && kind != "rows" && kind != "file" && kind != "external_ref" {
		fields = append(fields, input{Name: "unique", Label: "Unique values", Type: "boolean", Value: f["unique"] == true})
	}
	if selectable || numeric(kind) {
		for _, key := range []string{"min", "max", "scale"} {
			if !selectable && kind == "integer" && key == "scale" {
				continue
			}
			fields = append(fields, input{Name: key, Label: map[string]string{"min": "Minimum", "max": "Maximum", "scale": "Decimal places"}[key], Type: "number", Value: f[key]})
		}
	}
	pages.EditorForm(p.Page, "Done", fields)
	if selectable {
		var rules []object
		visible := func(name string, negate bool, types ...string) {
			var expr object
			for _, t := range types {
				eq := object{"op": "==", "args": []object{{"op": "field", "text": "type"}, {"op": "string", "text": t}}}
				if expr == nil {
					expr = eq
				} else {
					expr = object{"op": "or", "args": []object{expr, eq}}
				}
			}
			if negate {
				expr = object{"op": "not", "args": []object{expr}}
			}
			rules = append(rules, object{"name": name, "visible": expr})
		}
		for _, o := range optionFields {
			visible(o.id, false, o.kinds...)
		}
		visible("required", true, "rows", "external_ref")
		visible("unique", true, "tags", "choices", "rows", "external_ref", "file", "image")
		for _, id := range []string{"min", "max"} {
			visible(id, false, "integer", "decimal", "currency")
		}
		visible("scale", false, "decimal", "currency")
		p.Actions[len(p.Actions)-1].Props = object{"halyard-components.conditions": object{"prefix": "", "kinds": object{"type": "string"}, "rules": rules}}
	}
}

var optionFields = []struct {
	id, label, example, help string
	kinds                    []string
}{
	{"choices", "Choices", "open, closed", "Separate two or more lowercase keys with commas.", []string{"enum", "choices"}},
	{"currency", "Currency code", "EUR", "Three-letter currency code.", []string{"currency"}},
	{"columns", "Columns", "item:string, quantity:integer", "Edit rows on the saved record. Up to 50 rows.", []string{"rows"}},
	{"system", "External system", "crm", "Read-only identifier managed by the external system.", []string{"external_ref"}},
}

func numeric(t string) bool { return t == "integer" || t == "decimal" || t == "currency" }
func (c Change) summary() string {
	if s := c.Setting; s != nil {
		verb := map[string]string{"compose": "Add automation", "view": "Add view", "add": "Add", "append": "Add to", "remove": "Remove", "up": "Move up", "down": "Move down", "set": "Edit"}[s.Operation]
		return verb + " · " + title(s.Path[len(s.Path)-1])
	}
	switch c.Kind {
	case "body":
		if c.Body != nil && *c.Body {
			return "Enable body on " + c.Entity
		}
		return "Disable body on " + c.Entity
	case "removeEntity":
		return "Remove " + c.Entity
	case "removeField":
		return "Remove " + c.Entity + "." + c.Field
	case "addRelation":
		return c.Entity + " → " + c.Relation.Target + " · " + c.Label
	case "addEntity":
		return "Add " + c.Label
	case "labelField":
		return "Edit " + c.Label
	default:
		return "Add " + c.Label
	}
}

func (c Change) detail() string {
	if s := c.Setting; s != nil {
		detail := strings.Join(s.Path[1:], " › ")
		if s.Navigate {
			detail += " · Show in navigation"
		}
		return detail
	}
	var a []string
	if c.Kind == "addField" {
		a = append(a, kindLabel(object{"type": c.Type}), c.Options)
	}
	if c.Kind == "labelField" {
		a = append(a, c.Field)
	}
	if c.Kind == "addRelation" {
		a = append(a, map[bool]string{true: "Many", false: "One"}[c.Relation.Many], c.Relation.Inverse)
	}
	if r := c.Rules; r != nil {
		if r.Required {
			a = append(a, "Required")
		}
		if r.Unique {
			a = append(a, "Unique")
		}
		if r.Min != nil {
			a = append(a, fmt.Sprintf("Min %d", *r.Min))
		}
		if r.Max != nil {
			a = append(a, fmt.Sprintf("Max %d", *r.Max))
		}
		if r.Scale != nil {
			a = append(a, fmt.Sprintf("%d decimal places", *r.Scale))
		}
	}
	return strings.Join(slices.DeleteFunc(a, func(s string) bool { return s == "" }), " · ")
}
