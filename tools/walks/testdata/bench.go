package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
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
