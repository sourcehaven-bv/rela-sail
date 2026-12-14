package pages

import (
	"cmp"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// Page facts and the title badge of an item (`facts` and `badge` of
// `ui.sail`, core 2.2). Their values come from the entity rela returned to
// this user, so a config never shows more than the user may read.

// maxBadge is the most code points of an item screen's badge.
const maxBadge = 40

// itemFacts are the page facts of e, an entity of type typ: one per
// property of names with a value the user may read. A long value is cut,
// because Halyard's server refuses a page over its budget for facts.
func itemFacts(in Input, schema *v1.Schema, typ string, e *v1.Entity, names []string) halyard.FactList {
	var out halyard.FactList
	for _, name := range names {
		f, ok := itemField(in, schema, typ, e, name)
		if !ok {
			continue
		}
		val := e.Properties[name]
		fact := halyard.Fact{Label: f.Label, Value: f.Value, Kind: f.Kind, Raw: f.Raw}
		// Tone reads the first value of a list, so it would color the others too.
		if list, isList := val.([]any); !isList || len(list) == 1 {
			fact.Tone = halyard.Tone(newValuesIn(schema, in).Tone(typ, name, val))
		}
		out = append(out, fact)
	}
	fitFacts(out)
	return out
}

// itemBadge is the text of property name of e behind the title, or "".
func itemBadge(in Input, schema *v1.Schema, typ string, e *v1.Entity, name string) string {
	if name == "" {
		return ""
	}
	f, _ := itemField(in, schema, typ, e, name)
	return clip(f.Value, maxBadge)
}

// itemField is property name of e as plain text with its label. ok is false
// when it has no value, the user may not read it, or it holds files or a
// table, which have no short text. A property the schema lacks is logged.
func itemField(in Input, schema *v1.Schema, typ string, e *v1.Entity, name string) (baseline.Field, bool) {
	prop, known := schema.Entities[typ].Properties[name]
	if !known {
		warnUnknown(typ, name)
		return baseline.Field{}, false
	}
	locked := slices.ContainsFunc(e.Inaccessible, func(f v1.InaccessibleField) bool { return f.Name == name })
	if k := kindOf(schema, prop, ""); e.Properties[name] == nil || locked || viewRedacted(e, name) || k == kindFile || k == kindNone {
		return baseline.Field{}, false
	}
	val := e.Properties[name]
	f := newValuesIn(schema, in).Field(typ, name, propLabel(prop, name), val, nil)
	if prop.Display != nil && prop.Display.Link && prop.Type != typeExternalRef {
		// A fact has no link, so it shows the address and not the link's text.
		f.Value = strProp(val)
	}
	f.Label, f.Value = factText(f.Label), factText(f.Value)
	return f, f.Value != ""
}

// factText is s without control and bidi characters and outer space.
func factText(s string) string {
	clean, _ := halyard.CleanFactText(s)
	return strings.TrimSpace(clean)
}

// fitFacts cuts facts to [halyard.FactsBudgetText] code points. Short facts
// come first and leave their spare room to longer ones. Within its share a
// fact's label is cut before its value, until the value has two thirds.
func fitFacts(facts []halyard.Fact) {
	if halyard.FactsText(facts) <= halyard.FactsBudgetText {
		return
	}
	order := make([]*halyard.Fact, len(facts))
	for i := range facts {
		order[i] = &facts[i]
	}
	size := func(f *halyard.Fact) int { return halyard.FactsText([]halyard.Fact{*f}) }
	slices.SortStableFunc(order, func(a, b *halyard.Fact) int { return cmp.Compare(size(a), size(b)) })
	room := halyard.FactsBudgetText
	for i, f := range order {
		share := room / (len(order) - i)
		if size(f) > share {
			f.Value = clip(f.Value, max(share-utf8.RuneCountInString(f.Label), share*2/3))
			f.Label = clip(f.Label, share-utf8.RuneCountInString(f.Value))
		}
		room -= size(f)
	}
}

// clip cuts s to n code points, the last one an ellipsis.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// unknownProps are the "<type>.<property>" names logged so far. They come
// from the operator's config only, so the set stays small.
var unknownProps sync.Map

func warnUnknown(typ, name string) {
	if _, seen := unknownProps.LoadOrStore(typ+"."+name, true); !seen {
		slog.Warn("ui.sail: facts or badge names a property the schema lacks; the page leaves it out",
			"type", typ, "property", name)
	}
}
