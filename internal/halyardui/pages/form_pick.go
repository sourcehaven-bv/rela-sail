package pages

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// maxPick caps the choices a picker page lists.
const maxPick = 50

// maxPickTypes caps the types one picker lists. A relation may target
// many types (Atlas "gaat_over" has 16), and its inputs list them all.
const maxPickTypes = 32

// buildPick is the source page of relation inputs: the entities of the
// types in the path (comma separated) that match query `q`, as rela
// returns them for the user. Each block id is "type:id", the value a
// relation input sends.
func buildPick(ctx context.Context, in Input) (Built, error) {
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	types := strings.Split(in.Args["type"], ",")
	if len(types) > maxPickTypes {
		return Built{}, server.ErrNotFound
	}
	for _, t := range types {
		if d, ok := schema.Entities[t]; !ok || d.Plural == "" {
			return Built{}, server.ErrNotFound
		}
	}
	q := strings.TrimSpace(in.Target.Query.Get("q"))
	var rows []v1.Entity
	for _, t := range types {
		var res v1.ListResponse
		var path string
		if q != "" {
			path = source.PathWith(apiV1+"_search", url.Values{"q": {q}, "type": {t},
				"limit": {strconv.Itoa(maxPick)}})
		} else {
			path = source.PathWith(apiV1+url.PathEscape(schema.Entities[t].Plural),
				url.Values{"limit": {strconv.Itoa(maxPick)}, "sort": {"-updated"}})
		}
		if err := in.API.Do(ctx, http.MethodGet, path, nil, &res); err != nil {
			if optional(err) {
				continue
			}
			return Built{}, ReadError(err)
		}
		rows = append(rows, res.Data...)
	}
	// Every block of a source page is a choice (core 6.5.2): the page holds
	// the rows only, no search form and no "nothing found" note. The client
	// asks for the search text itself.
	p := &halyard.Page{
		Title:  Tf(ctx, "Pick %s", strings.Join(typeLabels(schema, types), T(ctx, " or "))),
		Blocks: []halyard.Block{},
		Lens:   vocab.TypeTableV1,
		Props:  vocab.TableV1{Columns: []vocab.Column{{Field: "id", Label: "ID"}, {Field: "type", Label: T(ctx, "Type")}}}.Encode(),
	}
	seen := map[string]bool{}
	for _, e := range rows {
		id := relValue(relTarget{Type: e.Type, ID: e.ID})
		if seen[id] || len(p.Blocks) == maxPick {
			continue
		}
		seen[id] = true
		r := rec{Key: e.ID, Fields: []baseline.Field{
			{Field: "id", Label: "ID", Value: e.ID}, {Field: "type", Label: T(ctx, "Type"), Value: labelOfType(schema, e.Type)},
		}}
		p.Blocks = append(p.Blocks, halyard.Block{ID: id, Type: vocab.TypeRecordV1, Label: cmp.Or(e.Title, e.ID),
			Props: r.props(), Decor: r.decor()})
	}
	return Built{Page: p}, nil
}

func typeLabels(schema *v1.Schema, types []string) []string {
	out := make([]string, len(types))
	for i, t := range types {
		out[i] = labelOfType(schema, t)
	}
	return out
}
