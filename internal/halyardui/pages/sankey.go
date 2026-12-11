package pages

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
)

// The sankey page (S10) draws GET /api/v1/_sankeys/{id} as one flow@1
// block, then a section per column with an entry per node, so every node
// can be opened and read as text. Every link counts 1, as the config
// defines; links run from the lower column to the higher one.

const (
	flowMaxNodes = 500
	flowMaxEdges = 2000
)

func buildSankey(ctx context.Context, in Input) (Built, error) {
	if err := viewRequireConfig(in); err != nil {
		return Built{}, err
	}
	id := in.Args["id"]
	cfg, ok := in.Config.Sankeys[id]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	title, _ := titled(in.Config.Sankeys, id)
	var res v1.SankeyResponse
	if err := in.API.Do(ctx, "GET", viewAPIPath(nil, in.Target.Read, "_sankeys", id), nil, &res); err != nil {
		return Built{}, viewErrorf("sankey", err)
	}
	column := map[string]int{}
	for i, col := range cfg.Columns {
		for _, t := range col {
			column[t] = i
		}
	}
	p := &halyard.Page{Title: title, Blocks: []halyard.Block{}}
	if res.Truncated {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "truncated", Detail: T(ctx, "The diagram holds more items than one answer carries.")})
	}
	nodes := res.Nodes
	if len(nodes) > flowMaxNodes {
		nodes = nodes[:flowMaxNodes]
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "truncated", Detail: T(ctx, "Only the first 500 items are drawn.")})
	}
	sf := sankeyFlow(nodes, res.Links, column)
	if sf.cut {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "truncated", Detail: T(ctx, "Only the first 2000 links are drawn.")})
	}
	p.Blocks = append(p.Blocks, halyard.Block{ID: "flow", Type: vocab.TypeFlowV1, Label: title, Props: sf.flow.Encode()})
	classes := sankeySections(langOf(ctx), p, cfg, nodes, sf)
	p.Actions = viewOpenActions(langOf(ctx), in.Target, classes)

	// The sankey's own path: rela replays it as the reader and wakes the
	// page when the diagram it draws moved.
	live := []uihost.LiveSub{{Key: "sankey", Path: viewAPIPath(nil, in.Target.Read, "_sankeys", id)}}
	return Built{Page: withPanel(p, in.Target), Live: live}, nil
}

func colorByLabel(l Lang, prop string) string {
	if prop == "" {
		return T(l, "Tone")
	}
	return prop
}

func viewOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// sankeyDrawn is the flow of a sankey and what its sections need.
type sankeyDrawn struct {
	flow    vocab.FlowV1
	address map[string]string
	titles  map[string]string
	cut     bool
}

// sankeyFlow draws nodes and links as a flow. Every link counts 1 and runs
// from the lower column to the higher one.
func sankeyFlow(nodes []v1.SankeyNode, links []v1.SankeyLink, column map[string]int) sankeyDrawn {
	d := sankeyDrawn{address: map[string]string{}, titles: map[string]string{}}
	types := map[string]string{}
	for _, n := range nodes {
		types[n.ID] = n.Type
		a := viewAddress(n.ID, n.Face)
		d.address[n.ID] = a
		d.titles[n.ID] = viewOr(n.Title, n.ID)
		d.flow.Nodes = append(d.flow.Nodes, vocab.Node{Id: a, Label: d.titles[n.ID]})
	}
	for _, l := range links {
		from, to := l.Source, l.Target
		if _, ok := d.address[from]; !ok {
			continue
		}
		if _, ok := d.address[to]; !ok {
			continue
		}
		if column[types[to]] < column[types[from]] {
			from, to = to, from
		}
		if len(d.flow.Edges) == flowMaxEdges {
			d.cut = true
			break
		}
		d.flow.Edges = append(d.flow.Edges, vocab.Edge{From: d.address[from], To: d.address[to], Value: 1})
		d.flow.Fields = append(d.flow.Fields, baseline.Field{Label: d.titles[from] + " to " + d.titles[to], Value: l.Relation})
	}
	return d
}

// sankeySections adds a section per column with an entry per node, and
// returns the classes of the entries (class to entity type).
func sankeySections(l Lang, p *halyard.Page, cfg uiconf.Sankey, nodes []v1.SankeyNode,
	d sankeyDrawn) map[string]string {
	classes := map[string]string{}
	for ci, col := range cfg.Columns {
		first := len(p.Blocks)
		for _, t := range col {
			for _, n := range nodes {
				if n.Type != t {
					continue
				}
				cls := viewClass(n.Type, false)
				classes[cls] = n.Type
				p.Blocks = append(p.Blocks, halyard.Block{
					ID: d.address[n.ID], Type: baseline.TypeEntryV1, Label: d.titles[n.ID],
					Class: cls, Props: baseline.EntryV1{Fields: sankeyFields(l, n, cfg.Types[t].ColorBy)}.Encode()})
			}
		}
		if len(p.Blocks) > first {
			p.Markup = append(p.Markup, halyard.Markup{ID: "col:" + strconv.Itoa(ci), Kind: baseline.TypeSectionV1,
				Label: strings.Join(col, ", "), Start: p.Blocks[first].ID, End: p.Blocks[len(p.Blocks)-1].ID})
		}
	}
	return classes
}

func sankeyFields(l Lang, n v1.SankeyNode, colorBy string) []baseline.Field {
	var fields []baseline.Field
	if n.Tone != "" {
		fields = append(fields, baseline.Field{Label: colorByLabel(l, colorBy), Value: n.Tone})
	}
	if len(n.Pips) > 0 {
		names := make([]string, 0, len(n.Pips))
		for _, pip := range n.Pips {
			names = append(names, viewOr(pip.Title, pip.ID))
		}
		v := strings.Join(names, ", ")
		if n.PipsMore > 0 {
			v += fmt.Sprintf(" and %d more", n.PipsMore)
		}
		fields = append(fields, baseline.Field{Label: T(l, "Related"), Value: v})
	}
	return fields
}
