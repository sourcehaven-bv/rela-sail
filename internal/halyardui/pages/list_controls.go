package pages

import (
	"slices"
	"time"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

const (
	checkRow   = "row:check"
	uncheckRow = "row:uncheck"
)

// A checkbox represents a field transition, independent of bulk selection.
// Only use values returned by the authorized list read.
func (l *listDef) controlFor(style sailconf.ListStyle, e *rowEntity) (string, any) {
	key := style.Control
	if style.Leading != "toggle" || !writable(e, key) || (e.Redacted != nil && slices.Contains(*e.Redacted, key)) || e.Versions == nil || e.Versions.Properties[key] == "" {
		return "", nil
	}
	if !slices.ContainsFunc(l.columns(), func(c listColumn) bool { return c.Property == key && c.Relation == "" }) {
		return "", nil
	}
	p, ok := l.def.Properties[key]
	if !ok || p.List {
		return "", nil
	}
	value := e.Properties[key]
	if p.Type == "boolean" {
		if value == true {
			return uncheckRow, false
		}
		if value == nil || value == false {
			return checkRow, true
		}
		return "", nil
	}
	vals := l.choicesOf(key)
	current, ok := value.(string)
	if !ok || !slices.Contains(vals, current) || !slices.Contains(vals, style.On) || !slices.Contains(vals, style.Off) || style.On == style.Off {
		return "", nil
	}
	id, next := checkRow, style.On
	if current == style.On {
		id, next = uncheckRow, style.Off
	}
	if e.FieldAffordances != nil {
		if allowed, limited := (*e.FieldAffordances)[key].Options[next]; limited && !allowed {
			return "", nil
		}
	}
	return id, next
}

func (lb *listBuild) leading(row *rec, e *rowEntity) string {
	style := lb.sub.style
	switch style.Leading {
	case "", "image":
		return ""
	case "icon":
		row.Icon = style.Symbol
	case "toggle", "status":
		if e.Redacted == nil || !slices.Contains(*e.Redacted, style.Control) {
			value := e.Properties[style.Control]
			row.Tone = lb.vals.Tone(lb.l.typ, style.Control, value)
			if row.Tone == "" {
				if value == true {
					row.Tone = vocab.ToneSuccess
				} else {
					row.Tone = orStr(valueTone(scalarText(value), ""), vocab.ToneNeutral)
				}
			}
		}
	}
	row.Thumb = ""
	if lb.in.Target.Read.World != "" || lb.in.Target.Read.AsOf != "" {
		return ""
	}
	id, _ := lb.l.controlFor(style, e)
	return id
}

func (lb *listBuild) controlActions() {
	key := lb.sub.style.Control
	for _, id := range []string{checkRow, uncheckRow} {
		if !slices.ContainsFunc(lb.page.Blocks, func(b halyard.Block) bool { return slices.Contains(lb.page.Classes[b.Class].Actions, id) }) {
			continue
		}
		var target any = lb.sub.style.On
		if id == uncheckRow {
			target = lb.sub.style.Off
		}
		if lb.l.def.Properties[key].Type == "boolean" {
			target = id == checkRow
		}
		label := lb.l.label(listColumn{Property: key}) + " · " + lb.vals.Text(lb.l.typ, key, target)
		lb.page.Actions = append(lb.page.Actions, halyard.Action{
			ID: id, Label: label, Key: "x", Kind: halyard.KindSubmit, Touches: []string{key},
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}},
		})
	}
}

func (l *listDef) relativeGroup() bool {
	gb := l.cfg.GroupBy
	return gb != nil && gb.Buckets != nil && (gb.Buckets.Scheme == uiconf.BucketsRelative || gb.Buckets.Scheme == uiconf.BucketsRelativeWeeks)
}

func (l *listDef) exactDay(e *rowEntity, now time.Time) bool {
	k := l.groupProp()
	if !l.relativeGroup() || l.def.Properties[k].Type != "date" {
		return false
	}
	switch bucketOf(e.Properties[k], now, true, false) {
	case "today", "tomorrow", "no_date":
		return true
	}
	return false
}
