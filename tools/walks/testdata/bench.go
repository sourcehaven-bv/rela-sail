package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	h "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/client/session"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
	e "github.com/vloothuis-lieuwes/halyard/go/explore"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	caps, _ := manifest.NewCaps(h.NavCap, h.ManyCap, h.EditCap)
	for _, strategy := range os.Args[3:] {
		variants := []e.Mutation{}
		for _, b := range []string{"title", "points", "status", "mapping", "stale"} {
			failure := "property/stored inputs/save"
			if b == "mapping" {
				failure = "property/form problems name inputs"
			}
			if b == "stale" {
				failure = "property/concurrent edits"
			}
			variants = append(variants, e.Mutation{b, failure})
		}
		run := func(ctx context.Context, b string) (e.Report, error) {
			reset := func(ctx context.Context) error {
				conn, err := net.DialTimeout("unix", os.Args[1], 10*time.Second)
				if err != nil {
					return err
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(30 * time.Second))
				fmt.Fprintln(conn, b)
				data, err := io.ReadAll(conn)
				if string(data) != "ok" {
					return fmt.Errorf("reset %s failed: %s", b, data)
				}
				return err
			}
			if err := reset(ctx); err != nil {
				panic(err)
			}
			c, err := e.HTTP(ctx, os.Args[2], caps, "", "")
			if err != nil {
				panic(err)
			}
			c.Start = "/form/edit_ticket/TKT-1"
			c.Write = true
			c.Properties = func() []e.Property {
				return []e.Property{e.FormProblems(), e.StoredInputs("save")}
			}
			c.Reset = reset
			if b == "clean" && (strategy == "short" || strategy == "pairs") {
				if err := c.CheckRegressions(ctx, os.DirFS(filepath.Join(os.Getenv("SAIL"), "tools/walks/testdata/regressions"))); err != nil {
					panic(err)
				}
			}
			if b == "clean" && strategy == "pairs" {
				checkWrites(ctx, c)
				if err := reset(ctx); err != nil {
					panic(err)
				}
			}
			t := e.Trace{Seed: 42}
			for i, values := range []h.SubmitValues{{"p:title": "renamed"}, {"p:points": "8"}, {"p:status": "done"}} {
				t.Steps = append(t.Steps, e.Step{Actor: i % 2, Action: "save", Subject: "form:save", Values: values})
			}
			if strategy == "recovery" {
				read := func(ctx context.Context, _ session.Client) (map[string]string, error) {
					fresh, err := e.HTTP(ctx, os.Args[2], caps, "")
					if err != nil {
						return nil, err
					}
					p, err := fresh.Clients[0].Page(ctx, c.Start)
					if err != nil {
						return nil, err
					}
					facts := map[string]string{}
					for _, bl := range p.Blocks {
						if name, ok := bl.Props["name"].(string); ok {
							facts[name] = fmt.Sprint(bl.Props["value"])
						}
					}
					return facts, nil
				}
				for _, fault := range []e.Fault{{DropRequest: true}, {Timeout: true}, {LoseReply: true}, {Delay: time.Millisecond * 20}, {Duplicate: true}} {
					for _, s := range t.Steps {
						err := c.CheckRecovery(ctx, s, fault, read)
						if err != nil {
							fmt.Fprintln(os.Stderr, b, fault, err)
							if strings.Contains(err.Error(), "form problems name inputs") {
								return e.Report{Failure: "property/form problems name inputs"}, err
							}
							if !strings.Contains(err.Error(), "stored inputs/save") {
								return e.Report{}, err
							}
							return e.Report{Failure: "property/stored inputs/save"}, err
						}
					}
				}
				fmt.Println(b, "15 recovery checks passed")
				return e.Report{}, nil
			}
			for i, s := range t.Steps {
				if i > 0 {
					if err := reset(ctx); err != nil {
						panic(err)
					}
				}
				r, err := c.Replay(ctx, e.Trace{Steps: []e.Step{s}})
				if err != nil {
					fmt.Fprintln(os.Stderr, b, err)
					if strategy == "harvest" || b == "clean" {
						_, err2 := c.HarvestTo(ctx, r, "cases")
						if err2 != nil {
							panic(err2)
						}

						old := b
						b = "clean"
						if err2 = c.CheckRegressions(ctx, os.DirFS("cases")); err2 != nil {
							panic(err2)
						}
						b = old
					}
					return r, err
				}
			}
			if strategy == "pairs" || strategy == "short" {
				t.Steps = t.Steps[:2]
				rs, err := c.CheckEdits(ctx, t)
				if err != nil {
					fmt.Fprintln(os.Stderr, b, err)
					if rs[1].Failure == "" {
						return rs[0], err
					}
				}
				return rs[1], err
			}
			return e.Report{}, nil
		}
		if strategy == "short" {
			if _, err := run(ctx, "clean"); err != nil {
				panic(err)
			}
			continue
		}
		results, err := e.Score(ctx, "clean", variants, run)
		if err != nil {
			panic(err)
		}
		fmt.Println(strategy)
		json.NewEncoder(os.Stdout).Encode(results)
		for _, r := range results {
			want := strategy == "pairs" || (r.Build != "stale" && (strategy == "recovery" || r.Build != "mapping"))
			if want && r.Failure == "" {
				panic(fmt.Sprintf("unexpected %s detection for %s", strategy, r.Build))
			}
		}
	}
}

// Compare both stale serial orders with two outstanding HTTP requests.
// Read only the fields under test, since tokens change after every reset.
func checkWrites(ctx context.Context, c e.Config) {
	for _, field := range []string{"p:title", "p:points"} {
		for attempt := range 3 {
			prepare := func(ctx context.Context) ([2]h.Submit, error) {
				var pair [2]h.Submit
				for i, cl := range c.Clients {
					p, err := cl.Page(ctx, c.Start)
					if err != nil {
						return pair, err
					}
					name, value := "p:title", "first"
					if i == 1 {
						name = field
						value = "second"
						if name == "p:points" {
							value = "8"
						}
					}
					for _, m := range p.Markup {
						if m.ID == "form:save" {
							pair[i] = h.Submit{Path: c.Start, Position: p.Position, Subject: m.ID, Action: "save", Values: h.SubmitValues{name: value}, Preconditions: m.V}
						}
					}
					if pair[i].Preconditions[name] == "" {
						return pair, fmt.Errorf("no token for %s", name)
					}
				}
				return pair, nil
			}
			read := func(ctx context.Context) (map[string]string, error) {
				p, err := c.Clients[0].Page(ctx, c.Start)
				if err != nil {
					return nil, err
				}
				facts := map[string]string{}
				for _, bl := range p.Blocks {
					if name, ok := bl.Props["name"].(string); ok && (name == "p:title" || name == "p:points") {
						facts[name] = fmt.Sprint(bl.Props["value"])
					}
				}
				if len(facts) != 2 {
					return nil, fmt.Errorf("missing race facts %v", facts)
				}
				return facts, nil
			}
			runs, err := c.CheckRace(ctx, prepare, read)
			fmt.Println("race", field, attempt, runs)
			if err != nil && !errors.Is(err, e.ErrDifference) {
				panic(err)
			}
			for i, r := range runs {
				expected := map[string]string{"p:points": "1", "p:title": "ticket 1"}
				stored := 0
				for actor, outcome := range r.Outcomes {
					if outcome == h.Stored {
						stored++
						if actor == 0 {
							expected["p:title"] = "first"
						} else if field == "p:title" {
							expected[field] = "second"
						} else {
							expected[field] = "8"
						}
					} else if outcome != h.Refused || !slices.Equal(r.Problems[actor], []string{"stale"}) {
						panic("unexpected refusal")
					}
				}
				if stored == 0 || (field == "p:title" && stored != 1) || (field == "p:points" && i < 2 && stored != 2) || !maps.Equal(expected, r.Facts) {
					panic("race did not preserve acknowledged writes")
				}
			}
			if err != nil {
				// A simultaneous disjoint edit can explicitly refuse stale. Acknowledge
				// only this case after checking both the winner and the untouched field.
				if field != "p:points" || runs[2].Outcomes[0] == runs[2].Outcomes[1] {
					panic(err)
				}
				fmt.Println("disjoint write explicitly refused as stale")
			}
		}
	}
}
