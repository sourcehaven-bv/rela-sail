package pages

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/page"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// configAPI is fakeAPI with a Configure save that answers saved.
type configAPI struct {
	*fakeAPI
	result configResult
	drafts []map[string]any
}

func (f *configAPI) Do(ctx context.Context, method, path string, in, out any) error {
	if method == http.MethodPost && path == configurePath+"/save" {
		if e := f.fail[method+" "+path]; e != nil {
			return e
		}
		b, _ := json.Marshal(in)
		var d map[string]any
		_ = json.Unmarshal(b, &d)
		f.drafts = append(f.drafts, d)
		b, _ = json.Marshal(f.result)
		return json.Unmarshal(b, out)
	}
	return f.fakeAPI.Do(ctx, method, path, in, out)
}

func addColumnBoard(t *testing.T, canConfigure bool, listed bool) (*configAPI, Built) {
	t.Helper()
	rest := "/api/v1/tickets?field_verdicts=status&group_by=status&kanban_id=b&per_group=25"
	board := map[string]any{"entity": "ticket", "column_property": "status", "quick_add": true, "add_column": true}
	if listed {
		board["columns"] = []any{map[string]any{"value": "open", "label": "Open"}}
	}
	schema, ok := configValue("{entities: {ticket: {properties: {status: {type: enum, values: [open, doing], labels: {doing: Bezig}}}}}}")
	if !ok {
		t.Fatal("invalid schema fixture")
	}
	dataEntry, ok := configValue(json0(map[string]any{"kanbans": map[string]any{"b": board}}))
	if !ok {
		t.Fatal("invalid board fixture")
	}
	api := &configAPI{fakeAPI: &fakeAPI{schema: navSchema(), gets: map[string]any{
		rest:          v1.ListResponse{Data: []v1.Entity{ticketRow("T-1", "open", false)}},
		"/api/v1/_me": map[string]any{"user": "ann", "can_configure": canConfigure},
		configurePath: map[string]any{"version": "v7",
			"schema": schema, "data_entry": dataEntry,
		},
	}}, result: configResult{Saved: true}}
	cfg := &v1.Config{}
	b, _ := json.Marshal(board)
	_ = json.Unmarshal([]byte(`{"kanbans":{"b":`+string(b)+`}}`), cfg)
	r, err := New(api)
	if err != nil {
		t.Fatal(err)
	}
	tg, _ := ParseTarget("/kanban/b")
	built, err := r.Build(context.Background(), cfg, tg)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.Validate(built.Page); err != nil {
		t.Fatal(err)
	}
	return api, built
}

func TestKanbanAddColumn(t *testing.T) {
	if _, b := addColumnBoard(t, false, false); act(b.Page, actAddCol) != nil {
		t.Fatal("add column offered to a user who may not configure")
	}
	api, b := addColumnBoard(t, true, false)
	a := act(b.Page, actAddCol)
	if a == nil || a.Props["lane"] != "" || a.Weight != "main" {
		t.Fatalf("add column = %+v", a)
	}
	for _, c := range []struct{ name, code string }{
		{" ?! ", halyard.CodeInvalid}, {"OPEN", halyard.CodeInvalid}, {"bezig", halyard.CodeInvalid},
	} {
		out := submitOn(t, b, halyard.Submit{Action: actAddCol, Subject: "form:" + actAddCol, Values: map[string]any{"name": c.name}})
		if out.Outcome != halyard.Refused || out.Refused[0].Code != c.code || out.Refused[0].Path != "/values/name" {
			t.Errorf("add %q = %+v", c.name, out)
		}
	}
	out := submitOn(t, b, halyard.Submit{Action: actAddCol, Subject: "form:" + actAddCol, Values: map[string]any{"name": "Klaar voor test"}})
	if out.Outcome != halyard.Stored || out.Frame == nil || !out.Frame.Reload || len(api.drafts) != 1 {
		t.Fatalf("add = %+v, drafts %v", out, api.drafts)
	}
	d := api.drafts[0]
	status, _ := mapPath(d["schema"], "entities", "ticket", "properties", "status")
	if d["base_version"] != "v7" || json0(configGet(status, "values")) != `["open","doing","klaar_voor_test"]` ||
		configGet(configGet(status, "labels"), "klaar_voor_test") != "Klaar voor test" || d["data_entry"] != nil {

		t.Errorf("draft = %+v", d)
	}

	api.result = configResult{Problems: []struct {
		Message string `json:"message"`
	}{{Message: "no"}}}
	out = submitOn(t, b, halyard.Submit{Action: actAddCol, Subject: "form:" + actAddCol, Values: map[string]any{"name": "X"}})
	if out.Outcome != halyard.Refused || out.Refused[0].Detail != "no" {
		t.Errorf("refused save = %+v", out)
	}
	api.fail = map[string]*source.APIError{"POST " + configurePath + "/save": {Status: http.StatusForbidden}}
	out = submitOn(t, b, halyard.Submit{Action: actAddCol, Subject: "form:" + actAddCol, Values: map[string]any{"name": "X"}})
	if out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeForbidden {
		t.Errorf("forbidden save = %+v", out)
	}
}

func TestKanbanAddColumn_Listed(t *testing.T) {
	api, b := addColumnBoard(t, true, true)
	out := submitOn(t, b, halyard.Submit{Action: actAddCol, Subject: "form:" + actAddCol, Values: map[string]any{"name": "Bezig"}})
	if out.Outcome != halyard.Stored || len(api.drafts) != 1 {
		t.Fatalf("add = %+v", out)
	}
	d := api.drafts[0]
	board, _ := mapPath(d["data_entry"], "kanbans", "b")
	if d["schema"] != nil || json0(configGet(board, "columns")) != `[{"$m":[["label","Open"],["value","open"]]},{"$m":[["value","doing"],["label","Bezig"]]}]` {
		t.Errorf("draft = %+v", d)
	}
	out = submitOn(t, b, halyard.Submit{Action: actAddCol, Subject: "form:" + actAddCol, Values: map[string]any{"name": "Open"}})
	if out.Outcome != halyard.Refused {
		t.Errorf("listed column = %+v", out)
	}
}

func TestMachineName(t *testing.T) {
	for in, want := range map[string]string{"Klaar voor test": "klaar_voor_test", " Café--Crème ": "cafe_creme", "?!": "", "A1": "a1"} {
		if got := machineName(in); got != want {
			t.Errorf("machineName(%q) = %q, want %q", in, got, want)
		}
	}
	if _, _, ok := addEnumColumn(map[string]any{}, "t", "p", "b", "x", "x"); ok {
		t.Error("no enum property")
	}
}
