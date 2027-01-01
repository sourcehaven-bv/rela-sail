package pages

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"testing"

	"github.com/sourcehaven-bv/halyard-components/go/vocab"
	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/domain/action"
	"github.com/sourcehaven-bv/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// autoAPI is the fake API with an entity page whose properties section
// holds one field of every autosave kind, a read-only field, a list of
// lines and a relation.
func autoAPI() *entityFakeAPI {
	f := newFakeAPI()
	f.schema.Entities["ticket"].Properties["labels"] = v1.PropertyDef{Type: "status", List: true}
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		e := testEntity()
		e.Properties["labels"] = []any{"open"}
		e.Properties["done"] = true
		v := testView(e)
		v.Sections[0].Fields = []v1.SectionField{
			{Property: "title", Label: "Title", Values: []string{"One"}},
			{Property: "status", Label: "Status", Values: []string{"open"}},
			{Property: "points", Label: "Points", Values: []string{"3"}},
			{Property: "done", Label: "Done", Values: []string{"true"}},
			{Property: "due", Label: "Due"},
			{Property: "labels", Label: "Labels", Values: []string{"open"}},
			{Property: "secret", Label: "Secret", Values: []string{"s"}},
			{Property: "tags", Label: "Tags"},
			{Relation: "affects", Label: "Affects", Targets: []v1.SectionFieldTarget{{ID: "c1", Title: "Concept one"}}},
		}
		return v, nil
	}
	return f
}

const (
	autoForm0 = "form:props:s0"
	autoSave0 = "save:s0"
)

func TestEntityAutosave_Shape(t *testing.T) {
	b := entityBuild(t, autoAPI(), testConfig(), WithLang(context.Background(), LangNL), "/entity/ticket/TKT-1")
	p := b.Page
	m := markupOf(p, autoForm0)
	if m == nil || m.Kind != baseline.TypeFormV1 || m.Label == "" || m.Label != p.Title || len(m.Decor) == 0 || m.Decor[0].Name != vocab.TypeImpliedV1 {
		t.Fatalf("form = %+v", m)
	}
	if want := map[string]string{"title": "vt", "status": "vs", "points": "vp"}; !mapsEqual(m.V, want) {
		t.Errorf("form v = %v, want %v", m.V, want)
	}
	a := actionByID(p, autoSave0)
	if a == nil || a.Kind != halyard.KindSubmit || a.Commit != action.CommitChange || a.Weight != "" ||
		a.Label != "Opslaan" || a.Confirm != "" || a.Scope.Level != halyard.LevelMarkup || a.Scope.Target.ID != autoForm0 {

		t.Fatalf("save action = %+v", a)
	}
	names := []string{"title", "status", "points", "done", "due", "labels"}
	if !slices.Equal(a.Touches, names) {
		t.Errorf("touches = %v, want %v", a.Touches, names)
	}
	r, err := action.NewResolver(p)
	if err != nil {
		t.Fatal(err)
	}
	if auto := r.AutosaveAction(autoForm0); auto == nil || auto.ID != autoSave0 {
		t.Errorf("autosave action = %+v", auto)
	}
	ins := inputsOf(p, a)
	var got, types []string
	for _, in := range ins {
		got, types = append(got, in.Name), append(types, in.Type)
		if in.Readonly {
			t.Errorf("input %s is readonly", in.Name)
		}
	}
	if !slices.Equal(got, names) ||
		!slices.Equal(types, []string{"text", "choice", "number", "boolean", "date", "multichoice"}) {

		t.Errorf("inputs = %v %v", got, types)
	}
	if !ins[0].Required || ins[0].Value != "One" || ins[3].Value != "true" || !slices.Equal(ins[5].Value.([]string), []string{"open"}) {
		t.Errorf("input values = %+v", ins)
	}
	// Status lists the current value and the allowed transitions only.
	var st []string
	for _, c := range ins[1].Choices {
		st = append(st, c.Value)
	}
	if !slices.Equal(st, []string{"open", "in-progress"}) || ins[1].Choices[0].Label != "To do" {
		t.Errorf("status choices = %+v, want open and in-progress", ins[1].Choices)
	}
	// The secret and lines stay outside autosave. The relation has its own group.
	row := block(p, "props:s0")
	if row == nil || markupOf(p, autoForm0).End == row.ID {
		t.Fatalf("display row = %+v", row)
	}
	if got := p.Classes[row.Class].Edit; !slices.Equal(got, []string{"tags"}) {
		t.Errorf("field actions = %v, want tags", got)
	}
	for _, name := range append(names, "secret") {
		if actionByID(p, "set:"+name) != nil && name != "title" {
			t.Errorf("field action set:%s on the detail page", name)
		}
	}
	if block(p, autoForm0+":secret") != nil {
		t.Errorf("the read-only secret is an input")
	}
}

func TestEntityAutosave_NoTransitionsAndPast(t *testing.T) {
	f := autoAPI()
	view := f.handlers["GET /api/v1/_views/ticket/TKT-1"]
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(q url.Values, body map[string]any) (any, error) {
		v, _ := view(q, body)
		vr := v.(v1.ViewResponse)
		vr.Entry.Transitions = nil
		return vr, nil
	}
	p := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1").Page
	ins := inputsOf(p, actionByID(p, autoSave0))
	if len(ins[1].Choices) != 3 {
		t.Errorf("status without a machine = %+v, want every value", ins[1].Choices)
	}
	past := entityBuild(t, autoAPI(), testConfig(), context.Background(), "/entity/ticket/TKT-1?as_of=2026-01-01").Page
	if actionByID(past, autoSave0) != nil || markupOf(past, autoForm0) != nil {
		t.Errorf("a page of the past has an autosave form")
	}
}

func autoSubmit(values map[string]any, pre map[string]string) halyard.Submit {
	return halyard.Submit{Action: autoSave0, Subject: autoForm0, Values: values, Preconditions: pre}
}

func TestEntityAutosave_SubmitOne(t *testing.T) {
	f := autoAPI()
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	out := submit(t, ctx, b, autoSubmit(map[string]any{"points": 5.0}, map[string]string{"points": "vp"}))
	if out.Outcome != halyard.Stored || out.To != "" || out.Dismiss {
		t.Fatalf("one field = %+v", out)
	}
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if json0(c.body["properties"]) != `{"points":5}` || c.body["properties_unset"] != nil ||
		json0(c.body["preconditions"]) != `{"properties":{"points":"vp"}}` {

		t.Errorf("patch = %+v", c.body)
	}
	// A field without a token is sent without a precondition.
	submit(t, ctx, b, autoSubmit(map[string]any{"done": false}, nil))
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); json0(c.body["properties"]) != `{"done":false}` ||
		c.body["preconditions"] != nil {

		t.Errorf("boolean patch = %+v", c.body)
	}
	// Clearing an optional field unsets it.
	submit(t, ctx, b, autoSubmit(map[string]any{"labels": []any{}}, nil))
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); json0(c.body["properties_unset"]) != `["labels"]` ||
		c.body["properties"] != nil {

		t.Errorf("clear patch = %+v", c.body)
	}
}

func TestEntityAutosave_SubmitAll(t *testing.T) {
	f := autoAPI()
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	// A client that does not know autosave sends the whole form.
	out := submit(t, ctx, b, autoSubmit(map[string]any{
		"title": "One", "status": "in-progress", "points": "4", "done": true, "due": "", "labels": []any{"open", "done"},
	}, map[string]string{"title": "vt", "status": "vs", "points": "vp"}))
	if out.Outcome != halyard.Stored {
		t.Fatalf("whole form = %+v", out)
	}
	c := f.last("PATCH", "/api/v1/tickets/TKT-1")
	if json0(c.body["properties"]) != `{"done":true,"labels":["open","done"],"points":4,"status":"in-progress","title":"One"}` ||
		json0(c.body["properties_unset"]) != `["due"]` ||
		json0(c.body["preconditions"]) != `{"properties":{"points":"vp","status":"vs","title":"vt"}}` {

		t.Errorf("patch = %+v", c.body)
	}
}

func TestEntityAutosave_Refusals(t *testing.T) {
	f := autoAPI()
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	refused := func(name string, s halyard.Submit, code, path string) {
		t.Helper()
		n := len(f.calls)
		out := submit(t, ctx, b, s)
		if out.Outcome != halyard.Refused || len(out.Refused) != 1 || out.Refused[0].Code != code ||
			out.Refused[0].Path != path {

			t.Errorf("%s = %+v, want %s at %q", name, out, code, path)
		}
		for _, c := range f.calls[n:] {
			if c.method == http.MethodPatch {
				t.Errorf("%s wrote %+v", name, c.body)
			}
		}
	}
	refused("unknown name", autoSubmit(map[string]any{"nosuch": "x"}, nil), halyard.CodeInvalid, "/values/nosuch")
	refused("read-only field", autoSubmit(map[string]any{"secret": "x"}, nil), halyard.CodeInvalid, "/values/secret")
	refused("no values", autoSubmit(map[string]any{}, nil), halyard.CodeInvalid, "")
	refused("required cleared", autoSubmit(map[string]any{"title": " "}, map[string]string{"title": "vt"}),
		halyard.CodeInvalid, "/values/title")
	refused("bad value", autoSubmit(map[string]any{"points": "many"}, map[string]string{"points": "vp"}),
		halyard.CodeInvalid, "/values/points")
	refused("no token", autoSubmit(map[string]any{"points": 5.0}, nil), halyard.CodeStale, "/fields/points")
	wrong := autoSubmit(map[string]any{"points": 5.0}, map[string]string{"points": "vp"})
	wrong.Subject = "props:s0"
	refused("wrong subject", wrong, halyard.CodeUnknownAction, "")

	// The handler checks names itself too, behind the core's check.
	es := &entitySubmit{ec: &entityCtx{e: &v1.Entity{Actions: map[string]bool{"update": true}}}}
	out, err := es.saveSection(ctx, autoForm{id: autoForm0}, &halyard.Submit{Subject: autoForm0,
		Values: map[string]any{"a/b": "x"}})
	if err != nil || out.Refused[0].Path != "/values/a~1b" {
		t.Errorf("handler unknown name = %+v %v", out, err)
	}
	out, err = es.saveSection(ctx, autoForm{id: autoForm0}, &halyard.Submit{Subject: autoForm0})
	if err != nil || out.Refused[0].Code != halyard.CodeInvalid {
		t.Errorf("handler no values = %+v %v", out, err)
	}

	// A newer version in rela is refused as stale at the field.
	f.handlers["PATCH /api/v1/tickets/TKT-1"] = func(url.Values, map[string]any) (any, error) {
		return nil, &source.APIError{Status: http.StatusPreconditionFailed,
			Conflicts: &v1.FieldConflicts{Properties: map[string]v1.Conflict{"points": {}}}}
	}
	out = submit(t, ctx, b, autoSubmit(map[string]any{"points": 5.0}, map[string]string{"points": "old"}))
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeStale || out.Refused[0].Path != "/fields/points" ||
		out.Refused[0].Subject != autoForm0 {

		t.Errorf("stale = %+v", out)
	}
}

// A properties section with a heading has its own form inside its
// section; a field listed twice is one input.
func TestEntityAutosave_HeadedSection(t *testing.T) {
	f := autoAPI()
	view := f.handlers["GET /api/v1/_views/ticket/TKT-1"]
	f.handlers["GET /api/v1/_views/ticket/TKT-1"] = func(q url.Values, body map[string]any) (any, error) {
		v, _ := view(q, body)
		vr := v.(v1.ViewResponse)
		vr.Sections = append(vr.Sections, v1.ViewSection{Heading: "Planning", SectionID: "plan", Display: "properties",
			Fields: []v1.SectionField{{Property: "due", Label: "Due"}, {Property: "due", Label: "Due again"}}})
		return vr, nil
	}
	p := entityBuild(t, f, testConfig(), context.Background(), "/entity/ticket/TKT-1").Page
	m := markupOf(p, "form:props:plan")
	a := actionByID(p, "save:plan")
	if m == nil || m.Parent != "tab:plan" || m.Label != "Planning" || m.V != nil || a == nil ||
		!slices.Equal(a.Touches, []string{"due"}) || actionByID(p, autoSave0) == nil {

		t.Fatalf("headed form = %+v, action %+v", m, a)
	}
	if ins := inputsOf(p, a); len(ins) != 1 || ins[0].Label != "Due" {
		t.Errorf("inputs = %+v", ins)
	}
}

// TestEntityAutosave_TagLists pins the multi-value fields of the detail
// page: tags from a fixed set, the property's own values here, are a
// multichoice input of the autosave form, while free tags keep their field
// action (a list of lines in a dialog), since a form has no input for a
// list of free values.
func TestEntityAutosave_TagLists(t *testing.T) {
	f := autoAPI()
	f.schema.Entities["ticket"].Properties["tags"] = v1.PropertyDef{Type: "string", List: true,
		Values: []string{"ui", "api"}, Labels: map[string]string{"api": "API"}}
	ctx := context.Background()
	b := entityBuild(t, f, testConfig(), ctx, "/entity/ticket/TKT-1")
	p := b.Page
	ins := inputsOf(p, actionByID(p, autoSave0))
	tags := ins[len(ins)-1]
	if tags.Name != "tags" || tags.Type != "multichoice" || len(tags.Choices) != 2 || tags.Choices[1].Label != "API" {
		t.Fatalf("tags input = %+v", tags)
	}
	if row := block(p, "props:s0"); row != nil && len(p.Classes[row.Class].Edit) > 0 {
		t.Errorf("field actions = %v, want none", p.Classes[row.Class].Edit)
	}
	out := submit(t, ctx, b, autoSubmit(map[string]any{"tags": []any{"api", "ui"}}, nil))
	if c := f.last("PATCH", "/api/v1/tickets/TKT-1"); out.Outcome != halyard.Stored ||
		json0(c.body["properties"]) != `{"tags":["api","ui"]}` {

		t.Errorf("tags patch = %+v %+v", out, c.body)
	}
}

// A choice input gets looks@1 with the color each value has in
// field views (Values.Swatch); values without a style get none, and other
// inputs get no decoration.
func TestEntityAutosave_ChoiceColors(t *testing.T) {
	cfg := testConfig()
	cfg.Styles = map[string]map[string]string{"status": {"open": "badge-blue", "in-progress": "badge-orange"}}
	b := entityBuild(t, autoAPI(), cfg, context.Background(), "/entity/ticket/TKT-1")
	var status, labels *halyard.Block
	for i, bl := range b.Page.Blocks {
		if bl.Type != baseline.TypeInputV1 {
			continue
		}
		in, _, _ := baseline.DecodeInputV1(bl.Props)
		if in.Name == "status" {
			status = &b.Page.Blocks[i]
		} else if in.Name == "labels" {
			labels = &b.Page.Blocks[i]
		} else if len(bl.Decor) > 0 {
			t.Errorf("input %s has decor %v", in.Name, bl.Decor)
		}
	}
	if status == nil || len(status.Decor) != 1 || status.Decor[0].Name != vocab.TypeLooksV1 {
		t.Fatalf("status decor = %+v", status)
	}
	got := vocab.DecorLooks(status.Decor)
	want := []vocab.Look{vocab.ColorLook("open", *swatch(1, 3)), vocab.ColorLook("in-progress", *swatch(2, 3))}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("colors = %+v, want %+v", got, want)
	}

	if labels == nil || !reflect.DeepEqual(vocab.DecorLooks(labels.Decor), want) {
		t.Errorf("multichoice colors = %+v", labels)
	}
	// Without styles no input is decorated.
	b = entityBuild(t, autoAPI(), testConfig(), context.Background(), "/entity/ticket/TKT-1")
	for _, bl := range b.Page.Blocks {
		if len(bl.Decor) > 0 && bl.Type == baseline.TypeInputV1 {
			t.Errorf("input %s has decor without styles", bl.ID)
		}
	}
}
