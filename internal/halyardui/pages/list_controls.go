package pages

import (
	"encoding/hex"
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
	if !sailconf.BinaryControl(style.Leading) || !l.canControl(key, e) {
		return "", nil
	}
	p := l.def.Properties[key]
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
	if (!ok && value != nil) || (current != "" && !slices.Contains(vals, current)) || !slices.Contains(vals, style.On) || !slices.Contains(vals, style.Off) || style.On == style.Off {
		return "", nil
	}
	id, next := checkRow, style.On
	if current == style.On {
		id, next = uncheckRow, style.Off
	}
	if !allowedChoice(e, key, next) {
		return "", nil
	}
	return id, next
}

func (l *listDef) canControl(key string, e *rowEntity) bool {
	if !writable(e, key) || (e.Redacted != nil && slices.Contains(*e.Redacted, key)) || e.Versions == nil || e.Versions.Properties[key] == "" {
		return false
	}
	if !slices.ContainsFunc(l.columns(), func(c listColumn) bool { return c.Property == key && c.Relation == "" }) {
		return false
	}
	p, ok := l.def.Properties[key]
	return ok && !p.List
}

func allowedChoice(e *rowEntity, key, next string) bool {
	if e.FieldAffordances == nil {
		return true
	}
	allowed, limited := (*e.FieldAffordances)[key].Options[next]
	return !limited || allowed
}

// Choice ids depend on the stored value, never its position in a mutable list.
func choiceID(value string) string { return "row:choose:" + hex.EncodeToString([]byte(value)) }

func (l *listDef) pillValues(style sailconf.ListStyle, e *rowEntity) []string {
	key := style.Control
	if style.Leading != "pill" || !l.canControl(key, e) {
		return nil
	}
	var out []string
	for _, v := range l.choicesOf(key) {
		if v != "" && v != e.Properties[key] && allowedChoice(e, key, v) {
			out = append(out, v)
		}
	}
	return out
}

func (lb *listBuild) leading(row *rec, e *rowEntity, block *halyard.Block) []string {
	style := lb.sub.style
	key := style.Control
	switch style.Leading {
	case "", "image":
		return nil
	case "icon":
		row.Icon = style.Symbol
	case "none":
	default:
		if e.Redacted != nil && slices.Contains(*e.Redacted, key) {
			row.Thumb = ""
			return nil
		}
		value := e.Properties[key]
		row.Tone = orStr(lb.vals.Tone(lb.l.typ, key, value), vocab.ToneNeutral)
		if style.Leading == "status" || style.Leading == "pill" {
			display := lb.in.Sail.Style(lb.l.typ)
			if slot := display.Colors[key][scalarText(value)]; slot > 0 {
				block.Props["choiceColor"] = slot
			}
			if name := display.Symbols[key][scalarText(value)]; name != "" && style.Leading == "status" {
				row.Icon = name
				block.Props["choiceSymbol"] = name
			}
		}
		block.Props["controlLabel"] = lb.l.label(listColumn{Property: key})
		if style.Leading == "pill" {
			block.Props["choiceLabel"] = orStr(lb.vals.Text(lb.l.typ, key, value), T(lb.in, "None"))
		} else if sailconf.BinaryControl(style.Leading) {
			block.Props["rowControl"] = style.Leading
			block.Props["checked"] = value == true || (style.On != "" && value == style.On)
		}
	}
	row.Thumb = ""
	if lb.in.Target.Read.World != "" || lb.in.Target.Read.AsOf != "" {
		return nil
	}
	if id, _ := lb.l.controlFor(style, e); id != "" {
		return []string{id}
	}
	var ids []string
	for _, v := range lb.l.pillValues(style, e) {
		ids = append(ids, choiceID(v))
	}
	return ids
}

func (lb *listBuild) controlActions() {
	style := lb.sub.style
	key := style.Control
	if !sailconf.BinaryControl(style.Leading) && style.Leading != "pill" {
		return
	}
	used := map[string]bool{}
	for _, class := range lb.page.Classes {
		for _, id := range class.Actions {
			used[id] = true
		}
	}
	add := func(id, shortcut string, target any) {
		if !used[id] {
			return
		}
		name := lb.vals.Text(lb.l.typ, key, target)
		label := lb.l.label(listColumn{Property: key}) + " · " + name
		lb.page.Actions = append(lb.page.Actions, halyard.Action{
			ID: id, Label: label, Key: shortcut, Kind: halyard.KindSubmit, Touches: []string{key}, Props: halyard.Props{"choiceLabel": name},
			Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}},
		})
	}
	if style.Leading == "pill" {
		for _, v := range lb.l.choicesOf(key) {
			add(choiceID(v), "", v)
		}
	} else if lb.l.def.Properties[key].Type == "boolean" {
		add(checkRow, "x", true)
		add(uncheckRow, "x", false)
	} else {
		add(checkRow, "x", style.On)
		add(uncheckRow, "x", style.Off)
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
