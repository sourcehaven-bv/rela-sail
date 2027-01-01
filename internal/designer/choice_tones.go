//go:build sqlite

package designer

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"
)

// The tone belongs to the field, so every list, board and detail uses the
// same meaning. The schema's labels and stored keys stay untouched.
func (d Draft) toneFields(typ, key string) []input {
	prop := obj(d.properties(typ)[key])
	if prop == nil || prop["list"] == true {
		return nil
	}
	values := d.result.values(prop)
	if prop["type"] == "boolean" {
		values = []any{"true", "false"}
	}
	current, _ := d.result.resolve([]string{"sail", "types", typ, "tones", key})
	colors, _ := d.result.resolve([]string{"sail", "types", typ, "colors", key})
	symbols, _ := d.result.resolve([]string{"sail", "types", typ, "symbols", key})
	colorChoices := []baseline.Choice{{Value: "default", Label: "Automatic"}}
	var swatches []vocab.Look
	for i := 1; i <= vocab.MaxSlots; i++ {
		k := strconv.Itoa(i)
		colorChoices = append(colorChoices, baseline.Choice{Value: k, Label: "Color " + k})
		swatches = append(swatches, vocab.ColorLook(k, vocab.Picked(i)))
	}
	icons := []baseline.Choice{{Value: "default", Label: "Automatic"}}
	for _, icon := range rowSymbols {
		icons = append(icons, baseline.Choice{Value: icon, Label: title(icon)})
	}
	choices := []baseline.Choice{{Value: "default", Label: "No meaning"}}
	for _, tone := range []string{"neutral", "info", "active", "waiting", "success", "warning", "danger"} {
		choices = append(choices, baseline.Choice{Value: tone, Label: title(tone)})
	}
	var fields []input
	for _, value := range values {
		k := text(value)
		if k == "" {
			continue
		}
		label := text(obj(prop["labels"])[k])
		if label == "" {
			label = title(k)
		}
		tone := text(obj(current)[k])
		if tone == "" {
			tone = "default"
		}
		color, symbol := "default", "default"
		if c := obj(colors)[k]; c != nil {
			color = fmt.Sprint(c)
		}
		if name := text(obj(symbols)[k]); name != "" {
			symbol = name
		}
		fields = append(fields, input{Name: "tone_" + k, Label: "Meaning", Group: label, Value: tone, Type: "choice", Choices: choices},
			input{Name: "color_" + k, Label: "Color", Group: label, Value: color, Type: "choice", Choices: colorChoices, Colors: swatches},
			input{Name: "symbol_" + k, Label: "Status icon", Group: label, Value: symbol, Type: "choice", Choices: icons, Format: "symbol"})
	}
	if len(fields) > 0 {
		fields[0].Help = "Choose what each value means across this app. No meaning keeps the ordinary appearance."
	}
	return fields
}

func (d Draft) toneEdit(typ, key string, values object) (string, []*Setting, error) {
	fields := d.toneFields(typ, key)
	if len(fields) == 0 {
		return "", nil, errors.New("choose a field with options")
	}
	var changes []*Setting
	_, hasType := d.result.resolve([]string{"sail", "types", typ})
	added := object{}
	for _, part := range []string{"tone", "color", "symbol"} {
		path := []string{"sail", "types", typ, part + "s", key}
		prev, exists := d.result.resolve(path)
		options := maps.Clone(obj(prev))
		if options == nil {
			options = object{}
		}
		for _, f := range fields {
			name, match := strings.CutPrefix(f.Name, part+"_")
			raw, ok := values[f.Name]
			if !match || !ok {
				continue
			}
			if !slices.ContainsFunc(f.Choices, func(c baseline.Choice) bool { return c.Value == text(raw) }) {
				return "", nil, errors.New("choose an available " + part)
			}
			if raw == "default" {
				delete(options, name)
			} else if part == "color" {
				options[name], _ = strconv.Atoi(text(raw))
			} else {
				options[name] = raw
			}
		}
		if reflect.DeepEqual(prev, options) || (!exists && len(options) == 0) {
			continue
		}
		op := "add"
		if exists {
			op = "set"
		}
		var value any = options
		if len(options) == 0 {
			op = "remove"
			value = nil
		}
		if !hasType {
			added[part+"s"] = object{key: options}
			continue
		}
		if _, ok := d.result.resolve(path[:4]); !ok {
			path = path[:4]
			value = object{key: options}
		}
		changes = append(changes, setting(op, value, path...))
	}
	if len(added) > 0 {
		changes = append(changes, setting("add", added, "sail", "types", typ))
	}
	if len(changes) == 0 {
		return "", nil, errors.New("no choice settings changed")
	}
	return studio("presentation"), changes, nil
}
