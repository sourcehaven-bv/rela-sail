package pages

import (
	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/domain/page"
)

// rec is a record@1 with the decorations that draw it (vocabulary 8): a
// state tone, a recognition colour, a thumbnail, field looks, an icon and
// a pin. The facts stay in the record's label and fields.
type rec struct {
	Key        string
	Text       string
	Fields     []baseline.Field
	FieldLinks []vocab.Fieldlink
	FieldTags  []vocab.Fieldtag
	Span       *vocab.Span
	Plan       *vocab.Span
	Markers    []vocab.Marker
	Href       string

	Tone  string
	Color *vocab.Swatch
	Thumb string
	Looks []vocab.Look
	Icon  string
}

// look sets the field tags, links and looks of lk on r.
func (r *rec) look(lk FieldLook) {
	r.FieldTags, r.FieldLinks, r.Looks = lk.Tags, lk.Links, lk.Looks
}

// field appends a field with key, label and value; an empty value adds
// nothing.
func (r *rec) field(key, label, value string) {
	if value == "" {
		return
	}
	r.Fields = append(r.Fields, baseline.Field{Field: key, Label: label, Value: value})
}

// block is r as a record@1 block.
func (r rec) block(id, label string) halyard.Block {
	return halyard.Block{ID: id, Type: vocab.TypeRecordV1, Label: label, Props: r.props(), Decor: r.decor()}
}

// props is the record@1 props of r.
func (r rec) props() map[string]any {
	v := vocab.RecordV1{Key: r.Key, Text: r.Text, Fields: r.Fields, FieldLinks: r.FieldLinks, FieldTags: r.FieldTags,
		Span: r.Span, Plan: r.Plan, Markers: r.Markers, Href: r.Href}
	if v.Fields == nil {
		v.Fields = []baseline.Field{}
	}
	return v.Encode()
}

// decor is the decorations of r, in a fixed order.
func (r rec) decor() []halyard.Decoration {
	var out []halyard.Decoration
	if d, ok := vocab.Tone(r.Tone); ok {
		out = append(out, d)
	}
	if r.Color != nil {
		out = append(out, vocab.Color(*r.Color))
	}
	if d, ok := vocab.Thumb(r.Thumb); ok {
		out = append(out, d)
	}
	if d, ok := vocab.Looks(r.Looks); ok {
		out = append(out, d)
	}
	if d, ok := vocab.Icon(r.Icon); ok {
		out = append(out, d)
	}
	return out
}

// toneDecor is the tone@1 decoration of tone, or nil for none.
func toneDecor(tone string) []halyard.Decoration {
	if d, ok := vocab.Tone(tone); ok {
		return []halyard.Decoration{d}
	}
	return nil
}

// leadText puts Markdown md first on p as view text (vocabulary 15): a
// text@1 block at the root, before the body. Empty md adds nothing.
func leadText(p *halyard.Page, id, label, md string) {
	if md == "" {
		return
	}
	b := halyard.Block{ID: id, Type: vocab.TypeTextV1, Label: label,
		Props: vocab.TextV1{Text: md, Markdown: md}.Encode()}
	p.Blocks = append([]halyard.Block{b}, p.Blocks...)
}

// leadLen is the number of p's first blocks that lead it: root blocks of
// a lead type before the body (vocabulary 1, Lead). An invalid page has
// none.
func leadLen(p *halyard.Page) int {
	root, err := page.Tree(p)
	if err != nil {
		return 0
	}
	lead := map[string]bool{}
	for _, c := range vocab.Lead(root) {
		lead[c.Block.ID] = true
	}
	n := 0
	for n < len(p.Blocks) && lead[p.Blocks[n].ID] {
		n++
	}
	return n
}

// recordTitle keeps the routing key out of captions, including when a
// read supplied the key itself as a fallback title.
func recordTitle(lang any, title, id string) string {
	if title == "" || title == id {
		return T(lang, "Untitled")
	}
	return title
}
