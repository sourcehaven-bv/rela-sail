package pages

import (
	"regexp"
	"slices"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
)

// A flow run's states as steps@1 (vocabulary 11.7), read from the Mermaid
// state diagram rela sends (internal/mermaid.StateDiagramAt): its states
// in declaration order, its transitions and the states it marks current.

var (
	mermaidState = regexp.MustCompile(`^\s*state "(.*)" as (s\d+)$`)
	mermaidEdge  = regexp.MustCompile(`^\s*(s\d+) --> (s\d+)(?:: .*)?$`)
	mermaidClass = regexp.MustCompile(`^\s*class ([s\d,]+) current$`)
)

// flowGraph is the state graph of a flow diagram.
type flowGraph struct {
	states  []string
	edges   [][2]string
	current []string
}

// parseFlowDiagram reads the states, transitions and current states of
// diagram. ok is false when it names no state.
func parseFlowDiagram(diagram string) (flowGraph, bool) {
	var g flowGraph
	names := map[string]string{}
	for line := range strings.SplitSeq(diagram, "\n") {
		if m := mermaidState.FindStringSubmatch(line); m != nil {
			names[m[2]] = m[1]
			g.states = append(g.states, m[1])
		} else if m := mermaidEdge.FindStringSubmatch(line); m != nil {
			from, ok1 := names[m[1]]
			to, ok2 := names[m[2]]
			if ok1 && ok2 {
				g.edges = append(g.edges, [2]string{from, to})
			}
		} else if m := mermaidClass.FindStringSubmatch(line); m != nil {
			for id := range strings.SplitSeq(m[1], ",") {
				if n, ok := names[id]; ok {
					g.current = append(g.current, n)
				}
			}
		}
	}
	return g, len(g.states) > 0
}

// stepsBlock is the steps@1 of g: the current states, the states a
// transition out of them leads to as next, the others to do.
func (g flowGraph) stepsBlock(l Lang) halyard.Block {
	next := map[string]bool{}
	for _, e := range g.edges {
		if slices.Contains(g.current, e[0]) {
			next[e[1]] = true
		}
	}
	steps := make([]vocab.Step, 0, len(g.states))
	for _, s := range g.states {
		st := vocab.StepStateTodo
		switch {
		case slices.Contains(g.current, s):
			st = vocab.StepStateCurrent
		case next[s]:
			st = vocab.StepStateNext
		}
		steps = append(steps, vocab.Step{Label: s, State: st})
	}
	return halyard.Block{ID: "states", Type: vocab.TypeStepsV1, Label: T(l, "States"),
		Props: vocab.StepsV1{Steps: steps}.Encode()}
}

// transitionsField lists g's transitions as "From → To", so loops and
// branches show in every client.
func (g flowGraph) transitionsField(l Lang) baseline.Field {
	parts := make([]string, 0, len(g.edges))
	for _, e := range g.edges {
		parts = append(parts, e[0]+" → "+e[1])
	}
	return baseline.Field{Field: "transitions", Label: T(l, "Transitions"), Value: strings.Join(parts, "; ")}
}
