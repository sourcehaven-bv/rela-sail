package pages

import (
	"testing"

	"encoding/json"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
)

// testRec is a record@1 block read back: its props and the decorations
// that draw it.
type testRec struct {
	vocab.RecordV1
	Tone  string
	Color *vocab.Swatch
	Thumb string
	Looks []vocab.Look
	Icon  string
	Pin   bool
}

// decodeRec reads block b as a record@1 with its decorations. ok is false
// when b is not a record@1 or its props do not decode.
func decodeRec[B halyard.Block | *halyard.Block](blk B) (testRec, []manifest.Problem, bool) {
	var b halyard.Block
	switch v := any(blk).(type) {
	case halyard.Block:
		b = v
	case *halyard.Block:
		if v != nil {
			b = *v
		}
	}
	raw, _ := json.Marshal(b.Props)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	r, probs, ok := vocab.DecodeRecordV1(m)
	return testRec{RecordV1: r, Tone: vocab.DecorTone(b.Decor), Color: vocab.DecorColor(b.Decor),
		Thumb: vocab.DecorThumb(b.Decor), Looks: vocab.DecorLooks(b.Decor), Icon: vocab.DecorIcon(b.Decor),
		Pin: vocab.DecorPin(b.Decor)}, probs, ok && b.Type == vocab.TypeRecordV1
}

// leadMarkdown is the Markdown of the lead text@1 block id of p, or "".
func leadMarkdown(p *halyard.Page, id string) string {
	for _, b := range p.Blocks {
		if b.ID == id && b.Type == vocab.TypeTextV1 {
			t, _, _ := vocab.DecodeTextV1(b.Props)
			return t.Markdown
		}
	}
	return ""
}

// fieldValue is the value of the field with key in r, or "".
func (r testRec) fieldValue(key string) string {
	for _, f := range r.Fields {
		if f.Field == key {
			return f.Value
		}
	}
	return ""
}

// mustRec is decodeRec of b; the test fails when b is not a record@1.
func mustRec[B halyard.Block | *halyard.Block](t *testing.T, b B) testRec {
	t.Helper()
	r, probs, ok := decodeRec(b)
	if !ok {
		t.Fatalf("block %+v is not a record@1: %v", b, probs)
	}
	return r
}

// roundTripProps is props as a client reads them: through JSON.
func roundTripProps(t *testing.T, props halyard.Props) map[string]any {
	t.Helper()
	raw, err := json.Marshal(props)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}
