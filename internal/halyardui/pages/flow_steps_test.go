package pages

import (
	"slices"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
)

func TestParseFlowDiagram(t *testing.T) {
	// The diagram /api/v1/_flows/runs/{id} sends for draft -> review
	// (submit), review -> draft (reject), review -> done, at review.
	d := "stateDiagram-v2\n    state \"draft\" as s0\n    state \"review\" as s1\n    state \"done\" as s2\n" +
		"    [*] --> s0\n    s0 --> s1: submit\n    s1 --> s0: reject\n    s1 --> s2\n" +
		"    classDef current fill:#fde68a,stroke:#b45309,stroke-width:2px\n    class s1 current\n"
	g, ok := parseFlowDiagram(d)
	if !ok || !slices.Equal(g.states, []string{"draft", "review", "done"}) || !slices.Equal(g.current, []string{"review"}) ||
		len(g.edges) != 3 || g.edges[1] != [2]string{"review", "draft"} {

		t.Fatalf("graph = %+v from\n%s", g, d)
	}
	s, _, _ := vocab.DecodeStepsV1(g.stepsBlock(LangNL).Props)
	want := []string{vocab.StepStateNext, vocab.StepStateCurrent, vocab.StepStateNext}
	for i, st := range s.Steps {
		if st.State != want[i] {
			t.Errorf("step %s = %s, want %s", st.Label, st.State, want[i])
		}
	}
	if f := g.transitionsField(LangNL); f.Label != "Overgangen" || f.Value != "draft → review; review → draft; review → done" {
		t.Errorf("transitions = %+v", f)
	}
	if _, ok := parseFlowDiagram("stateDiagram-v2\n  check --> done"); ok {
		t.Error("a diagram without state lines has no graph")
	}
}

func TestFlowRunStates(t *testing.T) {
	run := flowRunAnswer()
	run["diagram"] = "stateDiagram-v2\n    state \"check\" as s0\n    state \"done\" as s1\n" +
		"    [*] --> s0\n    s0 --> s1\n" +
		"    classDef current fill:#fde68a,stroke:#b45309,stroke-width:2px\n    class s0 current\n"
	f := newAdmFake(map[string]any{"GET /api/v1/_flows": flowDefs, "GET /api/v1/_flows/runs/R1": run})
	b := admBuild(t, f, "/flows/runs/R1", "flow-run")
	st := admBlock(b.Page, "states")
	if st == nil || b.Page.Blocks[0].ID != "states" || b.Page.Blocks[1].ID != flowRunBlock {
		t.Fatalf("the states block does not lead the header: %+v", b.Page.Blocks)
	}
	if ok, code := vocab.CheckLens(b.Page); !ok {
		t.Errorf("CheckLens = %s", code)
	}
	run["_actions"] = map[string]any{"complete": false}
	f = newAdmFake(map[string]any{"GET /api/v1/_flows": flowDefs, "GET /api/v1/_flows/runs/R1": run})
	if admBlock(admBuild(t, f, "/flows/runs/R1", "").Page, "states") != nil {
		t.Error("a reader who does not manage the flow sees its states")
	}
}
