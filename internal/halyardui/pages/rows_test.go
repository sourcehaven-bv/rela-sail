package pages

import (
	"context"
	"net/url"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// rowsFake is the entity fake with a rows property "lines" of two rows,
// writable unless locked.
func rowsFake(locked bool, max int) *entityFakeAPI {
	f := newFakeAPI()
	td := f.schema.Entities["ticket"]
	props := map[string]v1.PropertyDef{}
	for k, v := range td.Properties {
		props[k] = v
	}
	lo := 0
	props["lines"] = v1.PropertyDef{Type: "rows", Label: "Lines", Rows: &v1.RowsDef{Max: max, Fields: map[string]v1.PropertyDef{
		"qty":  {Type: "integer", Min: &lo},
		"what": {Type: "string", Required: true},
		"kind": {Type: "enum", Values: []string{"a", "b"}},
	}}}
	td.Properties = props
	f.schema.Entities["ticket"] = td
	e := testEntity()
	e.Properties["lines"] = []any{map[string]any{"qty": 2.0, "what": "Bolts", "kind": "a"}, map[string]any{"what": "Nuts"}}
	e.Versions.Properties["lines"] = "vl"
	if locked {
		no := false
		(*e.FieldAffordances)["lines"] = v1.FieldAffordance{Writable: &no}
	}
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		v := testView(e)
		v.Sections[0].Fields = append(v.Sections[0].Fields, v1.SectionField{Property: "lines", Label: "Lines"})
		return v, nil
	}
	return f
}

// TestRows pins the rows editor: a record@1 per row with raw numbers, an
// inline edit per editable column with the column's hints and choices,
// and cell, remove and add writes that send the whole list with the
// property's token.
func TestRows(t *testing.T) {
	f := rowsFake(false, 3)
	var sent map[string]any
	f.handlers["PATCH /api/v1/tickets/TKT-1"] = func(_ url.Values, body map[string]any) (any, error) {
		sent = body
		return v1.Entity{ID: "TKT-1"}, nil
	}
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	r0 := block(b.Page, "rows:s0:lines:0")
	if r0 == nil || r0.Label != "Lines, row 1" || r0.Class != "rows:lines" || r0.V["lines"] != "vl" {
		t.Fatalf("row block = %+v", r0)
	}
	fields, _ := r0.Props["fields"].([]any)
	qty, _ := fields[1].(map[string]any)
	if len(fields) != 3 || qty["field"] != "qty" || qty["raw"] != "2" || qty["kind"] != baseline.FieldKindNumber {
		t.Errorf("row fields = %+v", fields)
	}
	if c := b.Page.Classes["rows:lines"]; len(c.Edit) != 3 || c.Actions[0] != "rowdel:lines" {
		t.Errorf("row class = %+v", c)
	}
	set := actionByID(b.Page, "rowset:lines:qty")
	edit, _ := set.Props["edit"].(map[string]any)
	if set == nil || set.Optimistic != "set" || edit["input"] != "number" || edit["min"] != "0" || edit["step"] != "1" {
		t.Errorf("qty edit = %+v", set)
	}
	pre := map[string]string{"lines": "vl"}
	out := submit(t, ctx, b, halyard.Submit{Action: "rowset:lines:qty", Subject: "rows:s0:lines:1", Field: "qty",
		Values: map[string]any{"value": 5.0}, Preconditions: pre})
	if out.Outcome != halyard.Stored || json0(sent) != `{"preconditions":{"properties":{"lines":"vl"}},"properties":{"lines":`+
		`[{"kind":"a","qty":2,"what":"Bolts"},{"qty":5,"what":"Nuts"}]}}` {

		t.Errorf("set cell = %+v, body %s", out, json0(sent))
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: "rowset:lines:what", Subject: "rows:s0:lines:1", Field: "what",
		Values: map[string]any{"value": ""}, Preconditions: pre}); out.Outcome != halyard.Refused {
		t.Errorf("clearing a required cell = %+v", out)
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: "rowset:lines:qty", Subject: "rows:s0:lines:1", Field: "qty",
		Values: map[string]any{"value": 5.0}}); out.Refused[0].Code != halyard.CodeStale {
		t.Errorf("set without the token = %+v", out)
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: "rowset:lines:qty", Subject: "rows:s0:lines:1", Field: "qty",
		Values: map[string]any{}, Preconditions: pre}); out.Refused[0].Code != halyard.CodeNeedsInput {
		t.Errorf("set without a value = %+v", out)
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "rowdel:lines", Subject: "rows:s0:lines:0", Preconditions: pre})
	if out.Outcome != halyard.Stored || json0(sent["properties"]) != `{"lines":[{"what":"Nuts"}]}` {
		t.Errorf("remove = %+v, body %s", out, json0(sent))
	}
	out = submit(t, ctx, b, halyard.Submit{Action: "rowadd:lines", Preconditions: pre,
		Values: map[string]any{"what": "Washers", "kind": "b", "qty": ""}})
	if out.Outcome != halyard.Stored || json0(sent["properties"]) != `{"lines":[{"kind":"a","qty":2,"what":"Bolts"},`+
		`{"what":"Nuts"},{"kind":"b","what":"Washers"}]}` {

		t.Errorf("add = %+v, body %s", out, json0(sent))
	}
}

// TestRows_ReadOnlyAndFull pins that a row the user may not change has no
// class and the page no rows actions, and that a full list offers no add.
func TestRows_ReadOnlyAndFull(t *testing.T) {
	ctx := context.Background()
	b := entityBuild(t, rowsFake(true, 0), testConfig(), ctx, "/entity/ticket/TKT-1")
	if r := block(b.Page, "rows:s0:lines:0"); r == nil || r.Class != "" || actionByID(b.Page, "rowdel:lines") != nil ||
		actionByID(b.Page, "rowadd:lines") != nil {

		t.Errorf("read-only rows = %+v", r)
	}
	if out := submit(t, ctx, b, halyard.Submit{Action: "rowdel:lines", Subject: "rows:s0:lines:0"}); out.Outcome != halyard.Refused {
		t.Errorf("remove of a read-only row = %+v", out)
	}
	full := entityBuild(t, rowsFake(false, 2), testConfig(), ctx, "/entity/ticket/TKT-1")
	if actionByID(full.Page, "rowadd:lines") != nil {
		t.Error("a full list offers add")
	}
}
