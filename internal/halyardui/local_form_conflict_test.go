package halyardui_test

import (
	"slices"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"
)

// Two editors start at the same revision. Check the stored values both
// after a stale save and after retrying the same edit on a fresh form.
func TestLocal_ConcurrentFormEdits(t *testing.T) {
	for _, tc := range []struct {
		name, input, value, stalePath string
	}{
		{"multi-link", "r+:implements", "feature:FEAT-2", ""},
		{"single-link", "r:implements", "feature:FEAT-2", ""},
		{"points", "p:points", "4", "/values/p:points"},
		{"status", "p:status", "done", "/values/p:status"},
		{"title", "p:title", "First edit", "/values/p:title"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := ticketSchema
			if tc.name == "single-link" {
				schema += "    max_outgoing: 1\n"
			}
			project := openProject(t, fixture{schema: schema, dataEntry: `app:
  name: Concurrency
forms:
  edit_ticket:
    entity_type: ticket
    title: Edit ticket
    fields:
      - property: title
      - property: status
      - property: points
    relations:
      - relation: implements
        direction: outgoing
`, entities: []testEntity{
				ent("TKT-1", "ticket", "title", "Before", "points", 1, "status", "open"),
				ent("FEAT-1", "feature", "title", "First"),
				ent("FEAT-2", "feature", "title", "Second"),
			}, relations: [][3]string{{"TKT-1", "implements", "FEAT-1"}}})
			const path = "/form/edit_ticket/TKT-1"
			const caps = "nav@1,many@1,edit@1"
			read := func() *halyard.Page { return decodePage(t, halyardPage(project.handler, path, caps)) }
			values := func(p *halyard.Page, updates map[string]any) map[string]any {
				t.Helper()
				r, err := action.NewResolver(p)
				if err != nil {
					t.Fatal(err)
				}
				v, err := r.FormValues("form:save", updates)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
			send := func(p *halyard.Page, updates map[string]any) *halyard.Outcome {
				t.Helper()
				return submit(t, project.handler, halyard.Submit{Path: path, Position: p.Position, Subject: "form:save", Action: "save", Preconditions: p.Markup[0].V, Values: values(p, updates)}, caps)
			}
			first, second := read(), read()
			if out := send(first, map[string]any{tc.input: tc.value}); out.Outcome != halyard.Stored {
				t.Fatalf("first save: %+v", out)
			}
			field, original, changed := "p:title", "Before", "Renamed"
			if tc.input == field {
				field, original, changed = "p:points", "1", "3"
			}
			edit := map[string]any{field: changed}
			check := func(want string) {
				t.Helper()
				v := values(read(), nil)
				if v[field] != want {
					t.Errorf("%s = %v, want %s", field, v[field], want)
				}
				if tc.name == "multi-link" {
					links, _ := v["r:implements"].([]string)
					if len(links) != 2 || !slices.Contains(links, "feature:FEAT-1") || !slices.Contains(links, tc.value) {
						t.Fatalf("saved links = %v", links)
					}
				} else if v[tc.input] != tc.value {
					t.Fatalf("%s = %v, want %s", tc.input, v[tc.input], tc.value)
				}
			}
			out := send(second, edit)
			if out.Outcome != halyard.Refused || len(out.Refused) != 1 {
				t.Fatalf("stale save: %+v", out)
			}
			if p := out.Refused[0]; p.Code != halyard.CodeStale || p.Subject != "form:save" || p.Path != tc.stalePath {
				t.Errorf("stale problem = %+v, want path %q", p, tc.stalePath)
			}
			check(original)
			if out := send(read(), edit); out.Outcome != halyard.Stored {
				t.Fatalf("refreshed save: %+v", out)
			}
			check(changed)
		})
	}
}
