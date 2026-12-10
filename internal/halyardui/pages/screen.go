package pages

import (
	"context"
	"net/url"
	"slices"

	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
)

// Screens of `ui.sail:` (/screen/<id>): an operator-defined view over a rela
// named query. The page reuses the list and board builders; only the read
// differs: it names the query and its params, and rela applies the rest
// (condition, filters, scope, ACL), so rela-sail sends no filter of its
// own.

// namedRead is the named query a list or board reads its rows from.
type namedRead struct {
	query  string
	params map[string][]string
	screen string
}

// namedPassThrough are the list and board read params a query read keeps.
var namedPassThrough = []string{
	"page", "per_page", "per_group", "include", "field_verdicts", "comment_counts", "world", "group_by", "sort", "q",
}

// apply rewrites a list or board read rq into a query read. Nil n returns
// rq unchanged.
func (n *namedRead) apply(rq url.Values) url.Values {
	if n == nil {
		return rq
	}
	out := url.Values{"query_id": {n.query}}
	for _, k := range namedPassThrough {
		if v, ok := rq[k]; ok {
			out[k] = v
		}
	}
	for k, vs := range n.params {
		out["p."+k] = vs
	}
	return out
}

// entry is the menu path of the page: its screen for a named read, else
// the configured view's.
func (l *listDef) entry(kind, id string) string {
	if l.named != nil {
		return EntryPath("screen", l.named.screen)
	}
	return EntryPath(kind, id)
}

func buildScreen(ctx context.Context, in Input) (Built, error) {
	id := in.Args["id"]
	sc, ok := in.Sail.Screens[id]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	q, ok := in.Sail.Queries[sc.Show.Query]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	def, ok := schema.Entities[q.EntityType]
	if !ok || def.Plural == "" {
		return Built{}, server.ErrNotFound
	}
	base := listDef{
		id: id, typ: q.EntityType, plural: def.Plural, def: def, schema: schema,
		named: &namedRead{query: sc.Show.Query, params: sc.Show.ParamValues(), screen: id},
	}
	title := orStr(sc.Title, id)
	if sc.Show.As == sailconf.AsBoard {
		b := &boardDef{listDef: base, id: id, col: sc.Show.Group,
			board: kanbanCfg{Title: title, CardFields: cardFields(sc.Show.Fields)}}
		return buildBoardOf(ctx, in, b)
	}
	base.cfg = v1.List{List: uiconf.List{
		EntityType: q.EntityType, Title: title, Columns: listColumns(def.Primary, sc.Show.Fields), Sort: q.Sort,
	}}
	if sc.Show.Group != "" {
		base.cfg.GroupBy = &uiconf.ListGroupBy{Property: sc.Show.Group}
	}
	lb, path, err := makeListOf(ctx, in, &base)
	if err != nil {
		return Built{}, err
	}
	return listBuilt(lb, path, in), nil
}

func listColumns(primary string, fields []string) []uiconf.ListColumn {
	var out []uiconf.ListColumn
	if primary != "" && !slices.Contains(fields, primary) {
		out = append(out, uiconf.ListColumn{Property: primary})
	}
	for _, f := range fields {
		out = append(out, uiconf.ListColumn{Property: f})
	}
	return out
}

func cardFields(fields []string) []uiconf.KanbanCardField {
	out := make([]uiconf.KanbanCardField, 0, len(fields))
	for _, f := range fields {
		out = append(out, uiconf.KanbanCardField{Property: f})
	}
	return out
}
