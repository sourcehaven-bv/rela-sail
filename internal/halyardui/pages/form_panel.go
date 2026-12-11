package pages

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// The side panel of an edit form (rela's `side_panel`): context the form
// shows beside its inputs, as an accordion (vocabulary group@1). Each
// section of the panel is a part in one halyard.section@1; the first
// starts open, the others closed. The panel holds no inputs.

// panelID is the section markup of the side panel.
const panelID = "panel"

// panelBlocks are the blocks and markup of the side panel of the edit
// form, read from rela; none when the form has no panel or rela refuses.
func (fc *formCtx) panelBlocks(ctx context.Context) ([]halyard.Block, []halyard.Markup) {
	if fc.e == nil || !fc.d.edit || fc.d.id == "" {
		return nil, nil
	}
	path := apiV1 + "_sidepanel/" + url.PathEscape(fc.d.id) + "/" + url.PathEscape(fc.e.ID)
	secs, err := getJSON[[]v1.SidePanelSection](ctx, fc.in.API, path)
	if err != nil || len(*secs) == 0 {
		return nil, nil
	}
	var blocks []halyard.Block
	var parts []halyard.Markup
	for i, s := range *secs {
		start := len(blocks)
		prefix := "sp:" + strconv.Itoa(i) + ":"
		label := cmpOr(s.Heading, T(fc.in, "Details"))
		var fields []baseline.Field
		for _, f := range s.Fields {
			fields = append(fields, panelField(fc.in.Lang, f))
		}
		if len(fields) > 0 {
			blocks = append(blocks, halyard.Block{ID: prefix + "fields", Type: baseline.TypeEntryV1, Label: label,
				Props: baseline.EntryV1{Fields: fields}.Encode()})
		}
		for _, e := range s.Entities {
			row := rec{Key: e.ID, Fields: []baseline.Field{}}
			for _, f := range e.Fields {
				row.Fields = append(row.Fields, panelField(fc.in.Lang, f))
			}
			row.field("_kind", T(fc.in, "Kind"), labelOfType(fc.schema, e.Type))
			blocks = append(blocks, row.block(prefix+e.Type+":"+e.ID, cmpOr(e.Title, e.ID)))
		}
		if len(blocks) == start {
			blocks = append(blocks, emptyBlock(fc.in.Lang, prefix+"none", s.EmptyMessage))
		}
		parts = append(parts, halyard.Markup{ID: prefix + "part", Kind: vocab.TypeGroupV1, Label: label, Parent: panelID,
			Start: blocks[start].ID, End: blocks[len(blocks)-1].ID, Props: vocab.GroupV1{Collapsed: i > 0}.Encode()})
	}
	section := halyard.Markup{ID: panelID, Kind: baseline.TypeSectionV1, Label: T(fc.in, "Context"),
		Start: blocks[0].ID, End: blocks[len(blocks)-1].ID}
	return blocks, append([]halyard.Markup{section}, parts...)
}

// panelField is a field of the side panel as a block field.
func panelField(l Lang, f v1.SectionField) baseline.Field {
	if f.Inaccessible {
		return baseline.Field{Label: f.Label, Value: T(l, "Encrypted")}
	}
	vals := f.Values
	if f.Relation != "" {
		vals = nil
		for _, t := range f.Targets {
			vals = append(vals, cmpOr(t.Title, t.ID))
		}
	}
	if len(vals) == 0 {
		return baseline.Field{Label: f.Label, Value: T(l, "None")}
	}
	return baseline.Field{Label: f.Label, Value: strings.Join(vals, ", ")}
}
