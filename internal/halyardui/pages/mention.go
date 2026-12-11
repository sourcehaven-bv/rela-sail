package pages

import (
	"context"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// The mention page (core 6.5.2): the suggestions of `@` in a Markdown
// input. /mention?q=<text> lists the items rela's search finds for the
// text, over what the user may read, each with the inline code of its id
// as the text to insert, as rela's own editor writes a reference.

// mentionLimit is the suggestions one mention list shows.
const mentionLimit = 20

// mentionSuggest is the `suggest` of a Markdown input in space.
func mentionSuggest(space string) []baseline.Suggest {
	return []baseline.Suggest{{Trigger: "@", Source: inSpace(space, "/mention")}}
}

func buildMention(ctx context.Context, in Input) (Built, error) {
	t := in.Target
	q := strings.TrimSpace(t.Query.Get("q"))
	p := &halyard.Page{Title: T(ctx, "Mention an item"), Blocks: []halyard.Block{}}
	if q == "" {
		return Built{Page: p}, nil
	}
	res, err := getJSON[v1.ListResponse](ctx, in.API, searchPath(q, "", t.Read.World, mentionLimit, 1))
	if err != nil {
		if asInvalid(langOf(ctx), err) != "" {
			// A query rela cannot parse, such as an unknown `type:`, finds
			// nothing; the list stays empty while the user types on.
			return Built{Page: p}, nil
		}
		return Built{}, ReadError(err)
	}
	seen := map[string]bool{}
	for _, e := range res.Data {
		if !mentionable(e.ID) || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		label := e.ID
		if e.Title != "" && e.Title != e.ID {
			label += " " + e.Title
		}
		p.Blocks = append(p.Blocks, halyard.Block{ID: e.ID, Type: baseline.TypeEntryV1, Label: label,
			Props: map[string]any{"insert": "`" + e.ID + "`"}})
	}
	return Built{Page: p}, nil
}

// mentionable reports whether id can be written as inline code: it is
// not empty and holds no backtick, line break or other control character.
func mentionable(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if r == '`' || r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return false
		}
	}
	return true
}
