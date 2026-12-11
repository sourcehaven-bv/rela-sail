package pages

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// The grid page (S10) draws a record grid as a table@1: a column per day
// of one week (UTC dates), a row per owner or, with `row_field`, per value
// of that field for one owner. Each editable cell has a field action. A
// cell shows the value of its one record. A cell with several records is
// read-only and shows their sum. Every sum comes from rela's
// /_records/{type}/_aggregate: per cell (bucket day, per owner, by the
// row field), per row, per day and in all; the mapper adds nothing up.
//
// A cell's version token names its record and revision, so a save over a
// cell that changed since the page was drawn is refused as stale and the
// page shows the other value; a 409 from rela is refused the same way.

const (
	daysPerWeek    = 7
	gridOwnersPage = 100
	gridTotal      = "total"
)

type gridRecord struct {
	ID       string         `json:"id"`
	Owner    string         `json:"owner"`
	TS       time.Time      `json:"ts"`
	Revision int64          `json:"revision"`
	Fields   map[string]any `json:"fields"`
}

type gridTypeInfo struct {
	Key    string `json:"key"`
	Fields map[string]struct {
		Type   string   `json:"type"`
		Label  string   `json:"label"`
		Values []string `json:"values"`
	} `json:"fields"`
}

// gridCell is what a save needs of one cell.
type gridCell struct {
	owner    string
	rowValue string
	day      time.Time
	records  []gridRecord
}

func buildGrid(ctx context.Context, in Input) (Built, error) {
	if err := viewRequireConfig(in); err != nil {
		return Built{}, err
	}
	id := in.Args["id"]
	cfg, ok := in.Config.Grids[id]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	title, _ := titled(in.Config.Grids, id)
	list, ok := in.Config.Lists[cfg.Owners]
	if !ok {
		return Built{}, server.ErrNotFound
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	def, ok := schema.Entities[list.EntityType]
	if !ok || def.Plural == "" {
		return Built{}, server.ErrNotFound
	}
	rtype, err := gridRecordType(ctx, in, cfg.Records)
	if err != nil {
		return Built{}, err
	}

	q := in.Target.Query
	monday := gridWeek(q.Get("week"))
	ownersPage, _ := strconv.Atoi(q.Get("owners_page"))
	ownersPage = max(ownersPage, 0)

	// The owners: the rows of the owners list, as the user sees them.
	oq := url.Values{"list_id": {cfg.Owners}, "per_page": {"100"}, "page": {strconv.Itoa(ownersPage + 1)}}
	var static []staticFilter
	for _, f := range list.Filters {
		static = append(static, staticFilter(f))
	}
	setStatic(oq, static, list.QueryScope)
	ownersPath := viewAPIPath(oq, source.Read{}, def.Plural)
	var owners v1.ListResponse
	if err = in.API.Do(ctx, "GET", ownersPath, nil, &owners); err != nil {
		return Built{}, viewErrorf("grid owners", err)
	}
	g := gridBuilder{in: in, cfg: cfg, rtype: rtype, monday: monday, cells: map[string]gridCell{}}
	p := &halyard.Page{Title: title, Lens: vocab.TypeTableV1, Blocks: []halyard.Block{}}
	g.page = p

	byField := cfg.RowField != ""
	owner, ownerIDs := gridOwners(owners.Data, byField, q.Get("owner"))
	batch, err := gridBatch(ctx, in, cfg.Records, monday, ownerIDs)
	if err != nil {
		return Built{}, err
	}
	g.editable = !batch.Truncated && in.Target.Read.AsOf == ""
	if batch.Truncated {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "truncated",
			Detail: T(ctx, "This week holds more records than one read carries, so the grid is read-only.")})
	}

	var rows []gridRow
	if byField {
		rows = g.fieldRows(batch.Records, owner, q.Get("row"))
	} else {
		rows = ownerRows(owners.Data)
	}
	totals := g.totals(ctx, ownerIDs, byField)
	for _, r := range rows {
		var recs []gridRecord
		for _, rec := range batch.Records {
			if rec.Owner == r.owner && (!byField || viewValue(rec.Fields[cfg.RowField]) == r.value) {
				recs = append(recs, rec)
			}
		}
		g.row(r.key, r.label, r.owner, r.value, recs, totals)
	}
	g.totalRow(totals)
	if len(p.Blocks) == 0 {
		p.Blocks = append(p.Blocks, viewText("empty", T(ctx, "No rows"), T(ctx, "The owners list shows no rows.")))
	}

	p.Props = vocab.TableV1{Columns: gridColumns(langOf(ctx), monday)}.Encode()
	p.Actions = g.actions(id, owners, owner, ownersPage, byField)
	// The owners list and the week's rows: a record write by anyone moves
	// the rows (and so the totals, which rela folds from the same rows),
	// and rela wakes the page through the records service.
	live := []uihost.LiveSub{{Key: "owners", Path: ownersPath}}
	if len(ownerIDs) > 0 {
		live = append(live, uihost.LiveSub{Key: "rows", Path: gridBatchPath(cfg.Records, monday, ownerIDs)})
	}
	return Built{Page: p, Live: live, Submit: g.submit}, nil
}

// gridWeek is the Monday of the week holding the date raw, or of today.
func gridWeek(raw string) time.Time {
	d, _, ok := viewDay(raw)
	if !ok {
		d = viewToday()
	}
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// isNumber reports whether raw is empty or a number.
func isNumber(raw string) bool {
	_, err := strconv.ParseFloat(raw, 64)
	return raw == "" || err == nil
}

// gridColumns are a column per day of the week and the total.
func gridColumns(l Lang, monday time.Time) []vocab.Column {
	cols := make([]vocab.Column, 0, daysPerWeek+1)
	for d := range daysPerWeek {
		day := monday.AddDate(0, 0, d)
		cols = append(cols, vocab.Column{Field: gridField(day), Label: fmtDayShort(l, day), Align: vocab.ColumnAlignEnd})
	}
	return append(cols, vocab.Column{Field: gridTotal, Label: T(l, "Total"), Align: vocab.ColumnAlignEnd})
}

func gridField(day time.Time) string { return "d" + day.Format(viewDayLayout) }

type gridBuilder struct {
	in       Input
	cfg      uiconf.Grid
	rtype    gridTypeInfo
	monday   time.Time
	page     *halyard.Page
	editable bool
	cells    map[string]gridCell
}

func cellKey(row, field string) string { return row + "\x00" + field }

func (g *gridBuilder) row(key, label, owner, value string, recs []gridRecord, totals gridTotals) {
	fields := make([]baseline.Field, 0, 8)
	v := map[string]string{}
	var edit []string
	for d := range daysPerWeek {
		day := g.monday.AddDate(0, 0, d)
		f := gridField(day)
		var in []gridRecord
		for _, r := range recs {
			if r.TS.UTC().Format(viewDayLayout) == day.Format(viewDayLayout) {
				in = append(in, r)
			}
		}
		shown := ""
		switch len(in) {
		case 0:
		case 1:
			shown = viewValue(in[0].Fields[g.cfg.Value])
		default:
			shown = totals.byCell[cellSumKey(owner, value, f)]
		}
		fld := baseline.Field{Field: f, Label: fmtDayShort(g.in.Lang, day), Value: shown}
		if len(in) == 1 && shown != "" && isNumber(shown) {
			// The inline edit starts from the raw number (vocabulary 5.2).
			fld.Kind, fld.Raw = baseline.FieldKindNumber, shown
		}
		fields = append(fields, fld)
		switch len(in) {
		case 0:
			v[f] = "empty"
		case 1:
			v[f] = in[0].ID + ":" + strconv.FormatInt(in[0].Revision, 10)
		default:
			continue
		}
		if g.editable {
			edit = append(edit, f)
			g.cells[cellKey(key, f)] = gridCell{owner: owner, rowValue: value, day: day, records: in}
		}
	}
	fields = append(fields, baseline.Field{Field: gridTotal, Label: T(g.in, "Total"), Value: totals.byRow[cellSumKey(owner, value, "")]})
	b := rec{Fields: fields}.block(key, label)
	b.V = v
	if len(edit) > 0 {
		cls := "cells:" + strings.Join(edit, ",")
		b.Class = cls
		if g.page.Classes == nil {
			g.page.Classes = map[string]halyard.Class{}
		}
		g.page.Classes[cls] = halyard.Class{Edit: edit}
	}
	g.page.Blocks = append(g.page.Blocks, b)
}

// gridTotals are rela's sums over the week: per row, per cell, per day and
// in all. A row and a cell are keyed by cellSumKey.
type gridTotals struct {
	byRow  map[string]string
	byCell map[string]string
	byDay  map[string]string
	all    string
}

// cellSumKey keys a sum of the records of owner with row field value value,
// on the day of field f, or over the week when f is empty.
func cellSumKey(owner, value, f string) string { return owner + "\x00" + value + "\x00" + f }

func (g *gridBuilder) totals(ctx context.Context, owners []string, byField bool) gridTotals {
	t := gridTotals{byRow: map[string]string{}, byCell: map[string]string{}, byDay: map[string]string{}}
	if len(owners) == 0 {
		return t
	}
	read := func(bucket string, perRow bool) []struct {
		Owner string    `json:"owner"`
		Key   string    `json:"key"`
		Start time.Time `json:"start"`
		Sum   string    `json:"sum"`
	} {
		q := url.Values{"field": {g.cfg.Value}, "from": {g.monday.Format(time.RFC3339)},
			"to": {g.monday.AddDate(0, 0, daysPerWeek).Format(time.RFC3339)}}
		if bucket != "" {
			q.Set("bucket", bucket)
		}
		if perRow {
			q.Set("per_owner", "true")
			if byField {
				q.Set("by", g.cfg.RowField)
			}
		}
		for _, o := range owners {
			q.Add("owner", o)
		}
		var res struct {
			Points []struct {
				Owner string    `json:"owner"`
				Key   string    `json:"key"`
				Start time.Time `json:"start"`
				Sum   string    `json:"sum"`
			} `json:"points"`
		}
		if err := g.in.API.Do(ctx, "GET", viewAPIPath(q, source.Read{}, "_records", g.cfg.Records, "_aggregate"), nil, &res); err != nil {
			return nil
		}
		return res.Points
	}
	for _, pt := range read("", true) {
		t.byRow[cellSumKey(pt.Owner, pt.Key, "")] = pt.Sum
	}
	for _, pt := range read("day", true) {
		t.byCell[cellSumKey(pt.Owner, pt.Key, gridField(pt.Start.UTC()))] = pt.Sum
	}
	for _, pt := range read("day", false) {
		t.byDay[gridField(pt.Start.UTC())] = pt.Sum
	}
	for _, pt := range read("", false) {
		t.all = pt.Sum
	}
	return t
}

func (g *gridBuilder) totalRow(t gridTotals) {
	fields := make([]baseline.Field, 0, 8)
	for d := range daysPerWeek {
		day := g.monday.AddDate(0, 0, d)
		fields = append(fields, baseline.Field{Field: gridField(day), Label: fmtDayShort(g.in.Lang, day), Value: t.byDay[gridField(day)]})
	}
	fields = append(fields, baseline.Field{Field: gridTotal, Label: T(g.in, "Total"), Value: t.all})
	g.page.Blocks = append(g.page.Blocks, rec{Fields: fields}.block("totals", T(g.in, "Total")))
}

func (g *gridBuilder) actions(id string, owners v1.ListResponse, owner string, ownersPage int,
	byField bool) []halyard.Action {
	t := g.in.Target
	keep := func(week time.Time, page int) url.Values {
		q := url.Values{"week": {week.Format(viewDayLayout)}}
		if owner != "" && byField {
			q.Set("owner", owner)
		}
		if page > 0 {
			q.Set("owners_page", strconv.Itoa(page))
		}
		return q
	}
	scope := halyard.Scope{Level: halyard.LevelPage}
	out := []halyard.Action{
		{Kind: halyard.KindOpen, ID: "prev", Label: T(g.in, "Previous week"), Key: "[", Scope: scope, To: viewPath(t, keep(g.monday.AddDate(0, 0, -daysPerWeek), ownersPage), "grid", id)},
		{Kind: halyard.KindOpen, ID: "thisweek", Label: T(g.in, "This week"), Scope: scope, To: viewPath(t, keep(gridWeek(""), ownersPage), "grid", id)},
		{Kind: halyard.KindOpen, ID: "next", Label: T(g.in, "Next week"), Key: "]", Scope: scope, To: viewPath(t, keep(g.monday.AddDate(0, 0, daysPerWeek), ownersPage), "grid", id)},
	}
	if byField {
		choices := make([]choice, 0, len(owners.Data))
		for _, o := range owners.Data {
			label := o.Title
			if label == "" {
				label = o.ID
			}
			choices = append(choices, choice{Value: o.ID, Label: label})
		}
		week := url.Values{"week": {g.monday.Format(viewDayLayout)}}
		out = append(out, withForm(halyard.Action{Kind: halyard.KindOpen, ID: "owner", Label: T(g.in, "Owner"), Scope: scope, To: viewPath(t, week, "grid", id)},
			formInput{Name: "owner", Label: T(g.in, "Owner"), Type: "choice", Value: owner, Choices: choices}))
		if len(g.rtype.Fields[g.cfg.RowField].Values) == 0 {
			wq := url.Values{"week": {g.monday.Format(viewDayLayout)}, "owner": {owner}}
			out = append(out, withForm(halyard.Action{Kind: halyard.KindOpen, ID: "addrow", Label: T(g.in, "Add row"), Scope: scope, To: viewPath(t, wq, "grid", id)},
				formInput{Name: "row", Label: g.cfg.RowField, Type: "text", Required: true}))
		}
	} else {
		if ownersPage > 0 {
			out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "owners:prev", Label: T(g.in, "Previous owners"), Scope: scope,
				To: viewPath(t, keep(g.monday, ownersPage-1), "grid", id)})
		}
		if owners.Meta.HasMore {
			out = append(out, halyard.Action{Kind: halyard.KindOpen, ID: "owners:next", Label: T(g.in, "More owners"), Scope: scope,
				To: viewPath(t, keep(g.monday, ownersPage+1), "grid", id)})
		}
	}
	if g.editable {
		// rela's record fields carry a type but no bounds: a whole-number
		// field steps by one, any other number is free.
		edit := vocab.Edit{Input: vocab.EditInputNumber}
		in := formInput{Name: "value", Label: g.cfg.Value, Type: "number"}
		if t := g.rtype.Fields[g.cfg.Value].Type; t == "integer" || t == "int" {
			edit.Step, in.Step = "1", new(1.0)
		}
		for d := range daysPerWeek {
			day := g.monday.AddDate(0, 0, d)
			f := gridField(day)
			out = append(out, inlineForm(halyard.Action{ID: "cell:" + f, Label: Tf(g.in, "Set %s", fmtDayShort(g.in.Lang, day)),
				Scope:   halyard.Scope{Level: halyard.LevelField, Field: f},
				Touches: []string{f}, Optimistic: "set", Kind: halyard.KindSubmit},
				edit, in))
		}
	}
	return out
}

// submit saves one cell: an append into an empty cell, a change of its
// one record, or a delete when the value is cleared.
func (g *gridBuilder) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	if a.Scope.Level != halyard.LevelField {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject, Detail: T(ctx, "This action is not available.")}), nil
	}
	if out := viewCheckVersions(g.page, a, s); out != nil {
		return out, nil
	}
	cell, ok := g.cells[cellKey(s.Subject, a.Scope.Field)]
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject, Detail: T(ctx, "This cell cannot be changed.")}), nil
	}
	path := "/values/value"
	raw := ""
	switch v := s.Values["value"].(type) {
	case string:
		raw = strings.TrimSpace(v)
	case float64:
		raw = strconv.FormatFloat(v, 'f', -1, 64)
	case nil:
	default:
		return viewInvalid(s.Subject, path, T(ctx, "The value is not a number.")), nil
	}
	if !isNumber(raw) {
		return viewInvalid(s.Subject, path, T(ctx, "The value is not a number.")), nil
	}
	value := json.Number(raw)
	var err error
	switch {
	case len(cell.records) == 0 && raw == "":
		return &halyard.Outcome{Outcome: halyard.Stored}, nil
	case len(cell.records) == 0:
		fields := map[string]any{g.cfg.Value: value}
		if g.cfg.RowField != "" && cell.rowValue != "" {
			fields[g.cfg.RowField] = cell.rowValue
		}
		body := map[string]any{"rows": []map[string]any{{"owner": cell.owner, "ts": cell.day.Format(time.RFC3339), "fields": fields}}}
		err = g.in.API.Do(ctx, http.MethodPost, viewAPIPath(nil, source.Read{}, "_records", g.cfg.Records), body, nil)
	case raw == "":
		r := cell.records[0]
		q := url.Values{"revision": {strconv.FormatInt(r.Revision, 10)}}
		err = g.in.API.Do(ctx, http.MethodDelete, viewAPIPath(q, source.Read{}, "_records", g.cfg.Records, r.ID), nil, nil)
	default:
		r := cell.records[0]
		body := map[string]any{"revision": r.Revision, "fields": map[string]any{g.cfg.Value: value}}
		err = g.in.API.Do(ctx, http.MethodPatch, viewAPIPath(nil, source.Read{}, "_records", g.cfg.Records, r.ID), body, nil)
	}
	if err != nil {
		if p := source.AsAPIError(err); p != nil && p.Status == http.StatusConflict {
			return Refused(halyard.Problem{Code: halyard.CodeStale, Subject: s.Subject, Path: "/fields/" + a.Scope.Field,
				Detail: T(ctx, "Changed by someone else. The grid shows the other value now.")}), nil
		}
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return &halyard.Outcome{Outcome: halyard.Stored}, nil
}

func gridRecordType(ctx context.Context, in Input, key string) (gridTypeInfo, error) {
	var types struct {
		Types []gridTypeInfo `json:"types"`
	}
	if err := in.API.Do(ctx, "GET", "/api/v1/_records", nil, &types); err != nil {
		return gridTypeInfo{}, viewErrorf("record types", err)
	}
	ti := slices.IndexFunc(types.Types, func(t gridTypeInfo) bool { return t.Key == key })
	if ti < 0 {
		return gridTypeInfo{}, server.ErrNotFound
	}
	return types.Types[ti], nil
}

// gridOwners is the owner shown and the owners whose records are read: the
// chosen owner (else the first) for a grid by field, else every owner.
func gridOwners(owners []v1.Entity, byField bool, chosen string) (owner string, ids []string) {
	if !byField {
		ids = make([]string, 0, len(owners))
		for _, o := range owners {
			ids = append(ids, o.ID)
		}
		return "", ids
	}
	if !slices.ContainsFunc(owners, func(e v1.Entity) bool { return e.ID == chosen }) && len(owners) > 0 {
		chosen = owners[0].ID
	}
	if chosen == "" {
		return "", nil
	}
	return chosen, []string{chosen}
}

type gridBatchResult struct {
	Records   []gridRecord `json:"records"`
	Truncated bool         `json:"truncated"`
}

func gridBatch(ctx context.Context, in Input, records string, monday time.Time,
	owners []string) (gridBatchResult, error) {
	var batch gridBatchResult
	if len(owners) == 0 {
		return batch, nil
	}
	if err := in.API.Do(ctx, "GET", gridBatchPath(records, monday, owners), nil, &batch); err != nil {
		return batch, viewErrorf("grid records", err)
	}
	return batch, nil
}

// gridBatchPath is the rela path of the week's rows of owners.
func gridBatchPath(records string, monday time.Time, owners []string) string {
	bq := url.Values{"from": {monday.Format(time.RFC3339)},
		"to": {monday.AddDate(0, 0, daysPerWeek).Format(time.RFC3339)}}
	for _, o := range owners {
		bq.Add("owner", o)
	}
	return viewAPIPath(bq, source.Read{}, "_records", records, "_batch")
}

type gridRow struct{ key, label, owner, value string }

// fieldRows are the rows of a grid by field: the field's declared values,
// the values the owner's records hold, an added row and the empty value.
func (g *gridBuilder) fieldRows(recs []gridRecord, owner, extra string) []gridRow {
	keys := append([]string{}, g.rtype.Fields[g.cfg.RowField].Values...)
	for _, r := range recs {
		if v := viewValue(r.Fields[g.cfg.RowField]); r.Owner == owner && !slices.Contains(keys, v) {
			keys = append(keys, v)
		}
	}
	if extra != "" && !slices.Contains(keys, extra) {
		keys = append(keys, extra)
	}
	if !slices.Contains(keys, "") {
		keys = append(keys, "")
	}
	rows := make([]gridRow, 0, len(keys))
	for _, k := range keys {
		label := k
		if k == "" {
			label = "(no value)"
		}
		rows = append(rows, gridRow{key: "v:" + k, label: label, owner: owner, value: k})
	}
	return rows
}

func ownerRows(owners []v1.Entity) []gridRow {
	rows := make([]gridRow, 0, len(owners))
	for _, o := range owners {
		rows = append(rows, gridRow{key: o.ID, label: viewOr(o.Title, o.ID), owner: o.ID})
	}
	return rows
}
