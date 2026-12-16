package pages

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// The search page (S11): /search?q=<text>&page=<n> as a `table@1` page
// over GET /_search. rela matches the text, with its `type:` and `prop:`
// filters, over what the user may read. The page watches its own search
// path: rela runs a search inside the reader's scope, so it is live.

// searchLimit is the hits one search page shows.
const searchLimit = 50

func buildSearch(ctx context.Context, in Input) (Built, error) {
	t := in.Target
	q := strings.TrimSpace(t.Query.Get("q"))
	typ := strings.TrimSpace(t.Query.Get("type"))
	page := atoiOr(t.Query.Get("page"), 1)
	// limit lets the shell's search path (core 10.5) ask for the 20 hits a
	// command palette shows; a page never shows more than searchLimit.
	limit := min(max(atoiOr(t.Query.Get("limit"), searchLimit), 1), searchLimit)
	self := func(v url.Values) string { return queryWith(inSpace(t.Space, "/search"), v) }
	// keep is the query that every page of this search carries.
	keep := func() url.Values {
		v := url.Values{"q": {q}}
		if t.Read.World != "" {
			v.Set("world", t.Read.World)
		}
		if typ != "" {
			v.Set("type", typ)
		}
		if limit != searchLimit {
			v.Set("limit", strconv.Itoa(limit))
		}
		return v
	}
	schema, _ := in.Reads.Schema(ctx)
	// The row's label is its title, which the table draws as the first
	// column, and its key is the id, which the table draws beside the
	// title; so neither is a column of its own.
	cols := []vocab.Column{{Field: "type", Label: T(ctx, "Type")}}
	p := &halyard.Page{Title: T(ctx, "Search"), Lens: vocab.TypeTableV1, Blocks: []halyard.Block{},
		Props: vocab.TableV1{Columns: cols}.Encode()}
	form := []formInput{{Name: "q", Label: T(ctx, "Search"), Type: "text", Value: q}}
	if choices := searchTypeChoices(langOf(ctx), schema); len(choices) > 0 {
		form = append(form, formInput{Name: "type", Label: T(ctx, "Type"), Type: "choice", Value: typ, Choices: choices})
	}
	p.Actions = append(p.Actions, queryFormAction("search", T(ctx, "Search"), self(worldOnly(t.Read.World)), form))
	p.Actions[0].Key = "/"
	if q == "" && typ == "" {
		p.Blocks = append(p.Blocks, noteBlock("hint", T(ctx, "Type to search. Use type:<name> or <property>:<value> to filter.")))
		return Built{Page: withSide(p, t)}, nil
	}
	path := searchPath(q, typ, t.Read.World, limit, page)
	res, err := getJSON[v1.ListResponse](ctx, in.API, path)
	if err != nil {
		if pe := asInvalid(langOf(ctx), err); pe != "" {
			p.Warnings = append(p.Warnings, halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/q", Detail: pe})
			return Built{Page: withSide(p, t)}, nil
		}
		return Built{}, ReadError(err)
	}
	// The result count is rela's total, as the SPA shows it above the hits:
	// view text that leads the page. The shell's palette (with limit) lists
	// the hits only.
	p.Props = vocab.TableV1{Columns: cols}.Encode()
	if !t.Query.Has("limit") {
		leadText(p, "lead:count", T(ctx, "Results"), searchCount(langOf(ctx), res.Meta.Total, res.Meta.Capped))
	}
	stacks := listSubmit{api: in.API, lang: in.Lang, rows: map[string]*rowEntity{}}
	if !t.Query.Has("limit") && len(res.Data) > 0 {
		side, err := getJSON[v1.SidebarResponse](ctx, in.API, sidebarPath(t.Space))
		if err == nil && side.PilesAvailable && side.ListButtons.AddToPile {
			stacks.pileIn = stackInput(ctx, in.API)
		}
	}
	if a := stackAction(in, stacks.pileIn, &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}); a != nil {
		p.Classes = map[string]halyard.Class{"hit": {Select: "hit", Actions: []string{"pile"}}}
		p.Actions = append(p.Actions, *a)
	}
	for i, e := range res.Data {
		label := e.Type
		if schema != nil {
			if d, ok := schema.Entities[e.Type]; ok && d.Label != "" {
				label = d.Label
			}
		}
		row := rec{Key: e.ID, Fields: []baseline.Field{
			{Field: "type", Label: T(ctx, "Type"), Value: label},
		}}
		id := e.Type + "/" + e.ID
		hit := row.block(id, orStr(e.Title, e.ID))
		if stacks.pileIn != nil {
			hit.Class = "hit"
			stacks.rows[id] = &res.Data[i]
		}
		p.Blocks = append(p.Blocks, hit)
		open := navAction("open:"+id, T(ctx, "Open"), id, viewPath(t, nil, "entity", e.Type, rowAddr(&e)))
		if !t.Query.Has("limit") {
			// The search page opens a hit in the inspector; the shell's
			// palette (with limit) jumps to it as a screen.
			open = inPanel(open)
		}
		p.Actions = append(p.Actions, open)
	}
	switch {
	case len(res.Data) == 0:
		p.Blocks = append(p.Blocks, noteBlock("empty", Tf(ctx, "No results for %s.", strconv.Quote(strings.TrimSpace(q+" "+typ)))))
	case res.Meta.Capped:
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "capped",
			Detail: T(ctx, "More entities match than the search ranks. Refine the search to see them all.")})
	}
	if page > 1 {
		v := keep()
		if page > 2 {
			v.Set("page", strconv.Itoa(page-1))
		}
		p.Actions = append(p.Actions, pageNav("prev", T(ctx, "Previous page"), self(v)))
	}
	if res.Meta.HasMore {
		v := keep()
		v.Set("page", strconv.Itoa(page+1))
		p.Actions = append(p.Actions, pageNav("next", T(ctx, "Next page"), self(v)))
	}
	// rela runs the search in the reader's scope, so its own path is safe
	// to watch: a hidden write neither matches nor counts.
	b := Built{Page: withPanel(p, t), Live: []uihost.LiveSub{{Key: "search", Path: path}}}
	if stacks.pileIn != nil {
		b.Submit = stacks.submit
	}
	return b, nil
}

// searchCount is the result count line: "1 result", "19 results", or
// "100+ results" when rela capped the ranking.
func searchCount(l Lang, n int, capped bool) string {
	s := strconv.Itoa(n)
	if capped {
		s += "+"
	}
	if n == 1 && !capped {
		return T(l, "1 result")
	}
	return Tf(l, "%s results", s)
}

// searchTypeChoices are the entity types of the schema, by label, for the
// type filter. The empty choice searches every type.
func searchTypeChoices(l Lang, schema *v1.Schema) []choice {
	if schema == nil || len(schema.Entities) == 0 {
		return nil
	}
	out := []choice{{Value: "", Label: T(l, "All types")}}
	for _, name := range slices.Sorted(maps.Keys(schema.Entities)) {
		out = append(out, choice{Value: name, Label: orStr(schema.Entities[name].Label, name)})
	}
	slices.SortStableFunc(out[1:], func(a, b choice) int { return strings.Compare(a.Label, b.Label) })
	return out
}

// noteBlock is an entry@1 that says text.
func noteBlock(id, text string) halyard.Block {
	return halyard.Block{ID: id, Type: baseline.TypeEntryV1, Label: text,
		Props: baseline.EntryV1{Fields: []baseline.Field{}}.Encode()}
}

// asInvalid is the detail of a 400 or 422 from rela, which a search
// answers for a query it cannot parse; empty for any other error.
func asInvalid(l Lang, err error) string {
	p := sourceAPIError(err)
	if p == nil || (p.Status != 400 && p.Status != 422) {
		return ""
	}
	return orStr(p.Detail, orStr(p.Title, T(l, "The search is not valid.")))
}
