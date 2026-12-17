package pages

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// adminRoutes are the routes of flows, analysis, the audit log, version
// history, merge conflicts, remotes and settings (slices S12 and S13).
// Their paths mirror the SPA routes.
func adminRoutes() []Route {
	return []Route{
		{Pattern: "flows/tasks", Build: buildFlowTasks},
		{Pattern: "flows/runs", Build: buildFlowRuns},
		{Pattern: "flows/runs/{id}", Build: buildFlowRun},
		{Pattern: "analyze", Build: buildAnalyze},
		{Pattern: "audit", Build: buildAudit},
		{Pattern: "history/{type}/{id}", Build: buildHistory},
		{Pattern: "relation-history/{fromType}/{from}/{relType}/{to}", Build: buildRelationHistory},
		{Pattern: "conflicts", Build: buildConflicts},
		{Pattern: "conflicts/...", Build: buildConflict},
		{Pattern: "remotes", Build: buildRemotes},
		{Pattern: "remotes/{name}", Build: buildRemoteConflicts},
		{Pattern: "configure", Build: buildConfigure},
		{Pattern: "settings", Build: buildSettings},
	}
}

// admAPI is the prefix of every rela path the admin pages read.
const admAPI = "/api/v1/"

// admPerPage is the page size of the paged admin lists, as in the SPA.
const admPerPage = 25

// admSeg escapes one path segment of a rela or Halyard path.
func admSeg(s string) string { return url.PathEscape(s) }

// admGet reads path under /api/v1/ as the user into out.
func admGet(ctx context.Context, in Input, path string, q url.Values, out any) error {
	return in.API.Do(ctx, http.MethodGet, source.PathWith(admAPI+path, q), nil, out)
}

// admPost writes body to path under /api/v1/ as the user and decodes the
// answer into out (nil: discarded).
func admPost(ctx context.Context, in Input, path string, body, out any) error {
	if body == nil {
		body = struct{}{}
	}
	return in.API.Do(ctx, http.MethodPost, admAPI+path, body, out)
}

// admHalyardPath is a Halyard path with an optional query.
func admHalyardPath(path string, q url.Values) string {
	return source.PathWith(path, q)
}

// admTablePage is an empty table@1 page with the columns.
func admTablePage(title string, cols ...vocab.Column) *halyard.Page {
	return &halyard.Page{
		Title: title, Lens: vocab.TypeTableV1,
		Props:  vocab.TableV1{Columns: cols}.Encode(),
		Blocks: []halyard.Block{},
	}
}

// admCol is a table column for row field key with a heading.
func admCol(field, label string) vocab.Column {
	return vocab.Column{Field: field, Label: label, Align: vocab.ColumnAlignStart}
}

// admField is a labeled value of a row whose key fills the column of the
// same name: a table matches a column to a field by its field key.
func admField(key, value string) baseline.Field {
	return baseline.Field{Field: key, Label: key, Value: value}
}

// admRow is a record@1 block.
func admRow(id, label string, r rec) halyard.Block {
	return r.block(id, label)
}

// admText is a text@1 block. markdown may be empty.
func admText(id, label, text, markdown string) halyard.Block {
	return halyard.Block{ID: id, Type: vocab.TypeTextV1, Label: label,
		Props: vocab.TextV1{Text: text, Markdown: markdown}.Encode()}
}

// admEntry is an entry@1 block with text, for notices.
func admEntry(id, label, text string) halyard.Block {
	return halyard.Block{ID: id, Type: baseline.TypeEntryV1, Label: label,
		Props: baseline.EntryV1{Fields: []baseline.Field{}, Text: text}.Encode()}
}

// admHeader is the header record@1 of an item page.
func admHeader(id, label string, h rec) halyard.Block {
	return h.block(id, label)
}

// admGroup appends markup of kind over the blocks from index first to the
// end of p, at the root. With no block after first it is empty markup at the
// end of the page.
func admGroup(p *halyard.Page, first int, id, kind, label string, props map[string]any, decor ...halyard.Decoration) {
	m := halyard.Markup{ID: id, Kind: kind, Label: label, Props: props, Decor: decor}
	if first < len(p.Blocks) {
		m.Start, m.End = p.Blocks[first].ID, p.Blocks[len(p.Blocks)-1].ID
	}
	p.Markup = append(p.Markup, m)
}

// admOpen is a navigation action on one block: the row's first navigation
// action, which Enter opens.
func admOpen(id, label, block, to string) halyard.Action {
	return halyard.Action{Kind: halyard.KindOpen, ID: id, Label: label,
		Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: block}}, To: to}
}

// admNav is a navigation action on the page.
func admNav(id, label, to string) halyard.Action {
	return halyard.Action{Kind: halyard.KindOpen, ID: id, Label: label,
		Scope: halyard.Scope{Level: halyard.LevelPage}, To: to}
}

// admBlockSubmit is a submit action on one block. The block's class must
// list id.
func admBlockSubmit(id, label, block string, form []formInput) halyard.Action {
	a := halyard.Action{ID: id, Label: label, Kind: halyard.KindSubmit,
		Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: block}}}
	if len(form) > 0 {
		a = withForm(a, form...)
	}
	return a
}

// admAllow lets block b offer the submit actions ids, through a class of
// its own.
func admAllow(p *halyard.Page, b *halyard.Block, ids ...string) {
	if len(ids) == 0 {
		return
	}
	if p.Classes == nil {
		p.Classes = map[string]halyard.Class{}
	}
	b.Class = "c:" + b.ID
	p.Classes[b.Class] = halyard.Class{Actions: ids}
}

// admNoticePage is a page that says text under a section titled title,
// for a refusal rela explained, as the SPA shows it in place.
func admNoticePage(title, text string) *halyard.Page {
	return admNotice(title, "", text)
}

// admNotice is an item page that says text under a header with title and
// the subtitle sub, as the SPA's empty state does: the title once, then the
// message. The caller adds actions such as a way back.
func admNotice(title, sub, text string) *halyard.Page {
	return &halyard.Page{
		Title: title, Lens: vocab.TypeItemV1, Subject: "notice-head", Props: vocab.ItemV1{}.Encode(),
		Blocks: []halyard.Block{admHeader("notice-head", title, rec{Text: sub}), noteBlock("notice", text)},
	}
}

// admForbidden reports whether err is rela's 403.
func admForbidden(err error) bool {
	p := source.AsAPIError(err)
	return p != nil && p.Status == http.StatusForbidden
}

// admPage reads the 1-based page number of the query; anything else is 1.
func admPage(q url.Values) int {
	n, err := strconv.Atoi(q.Get("page"))
	if err != nil || n < 1 || n > 1_000_000 {
		return 1
	}
	return n
}

// admPaging adds Previous and Next page actions to p for a list of total
// items, the query q of the page at base.
func admPaging(l Lang, p *halyard.Page, base string, q url.Values, page, total int) {
	last := max(1, (total+admPerPage-1)/admPerPage)
	at := func(n int) string {
		next := url.Values{}
		maps.Copy(next, q)
		next.Del("page")
		if n > 1 {
			next.Set("page", strconv.Itoa(n))
		}
		return admHalyardPath(base, next)
	}
	if page > 1 {
		p.Actions = append(p.Actions, admNav("page:prev", T(l, "Previous page"), at(min(page-1, last))))
	}
	if page < last {
		p.Actions = append(p.Actions, admNav("page:next", T(l, "Next page"), at(page+1)))
	}
}

// admInstant formats an RFC 3339 instant as minutes in UTC. The server
// does not know the reader's zone; the label says which zone it is.
func admInstant(s string) string {
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return s
	}
	return t.UTC().Format("2006-01-02 15:04") + " UTC"
}

// admInstantField is field key showing RFC 3339 instant s as admInstant
// does, or none when s is empty. It carries the instant as raw, so a
// client can show it in the reader's time zone.
func admInstantField(key, s, none string) baseline.Field {
	f := admField(key, admOr(admInstant(s), none))
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		f.Kind, f.Raw = baseline.FieldKindInstant, t.UTC().Format(time.RFC3339Nano)
	}
	return f
}

// admOr returns s, or alt when s is empty.
func admOr(s, alt string) string {
	if s != "" {
		return s
	}
	return alt
}

// admEntityPath is the Halyard path of the entity page of id of type typ.
func admEntityPath(typ, id string) string {
	return "/entity/" + admSeg(typ) + "/" + admSeg(id)
}

// admChoices are choices with one empty choice labeled none first.
func admChoices(none string, values ...[2]string) []choice {
	out := []choice{{Value: "", Label: none}}
	for _, v := range values {
		out = append(out, choice{Value: v[0], Label: v[1]})
	}
	return out
}

// admValue is the trimmed text of a submitted form value; any other value
// type is empty.
func admValue(s *halyard.Submit, name string) string {
	v, _ := s.Values[name].(string)
	return strings.TrimSpace(v)
}

// admInvalid is a refused outcome with one invalid problem on input name.
func admInvalid(s *halyard.Submit, name, detail string) *halyard.Outcome {
	p := halyard.Problem{Code: halyard.CodeInvalid, Subject: s.Subject, Detail: detail}
	if name != "" {
		p.Path = "/values/" + name
	}
	return Refused(p)
}
