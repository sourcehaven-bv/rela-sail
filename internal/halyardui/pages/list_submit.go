package pages

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/sailconf"
	halyard "github.com/sourcehaven-bv/halyard/go"
)

// maxBulk is the most subjects one bulk submit takes (core 6.8).
const maxBulk = halyard.MaxSubjects

// listSubmit performs the actions of one built list page, with the rows
// and their version tokens the build read.
type listSubmit struct {
	style           sailconf.ListStyle
	orderByRelation *relationOrder
	positionPages   map[string]int
	lang            Lang
	api             API
	l               *listDef
	rows            map[string]*rowEntity
	order           []string
	restQuery       url.Values
	world           string
	query           url.Values
	self            func(url.Values) string
	// pileIn is the pile action's input, nil when it is not offered.
	pileIn *formInput
}

func (ls *listSubmit) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	if len(s.Subjects) > 0 {
		if a.ID == "pile" {
			if out := ls.checkSubjects(s.Subjects); out != nil {
				return out, nil
			}
			return ls.pileAdd(ctx, s.Subjects, s.Values, "")
		}
		return ls.submitMany(ctx, a, s.Subjects)
	}
	switch {
	case a.ID == "view-options" && ls.l.options != nil:
		out, err := ls.l.options.save(s)
		if err == nil && out.Outcome == halyard.Stored {
			q := cloneQuery(ls.query)
			q.Del("page")
			q.Del("sort")
			// A changed path invalidates the covered list on clients that retain their navigation stack.
			if q.Has("sail_view") {
				q.Del("sail_view")
			} else {
				q.Set("sail_view", "1")
			}
			out.To, out.Intent = ls.self(q), "replace"
		}
		return out, err
	case a.ID == "undo":
		return ls.undo(ctx, s)
	case strings.HasPrefix(a.ID, "tool:"):
		return runConfigAction(ctx, ls.api, strings.TrimPrefix(a.ID, "tool:"), nil, s.Subject)
	case a.ID == "move":
		return ls.move(ctx, s)
	}
	e, ok := ls.rows[s.Subject]
	if !ok {
		// core 7.1: a subject that left the query's results is unknown.
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	switch {
	case strings.HasPrefix(a.ID, "row:choose:"):
		for _, v := range ls.l.pillValues(ls.style, e) {
			if choiceID(v) == a.ID {
				return patchField(ctx, ls.api, ls.l.plural, e, ls.style.Control, v, s, ls.world)
			}
		}
		return unknownSubject(langOf(ctx), s.Subject), nil
	case a.ID == checkRow || a.ID == uncheckRow:
		id, value := ls.l.controlFor(ls.style, e)
		if id != a.ID {
			return unknownSubject(langOf(ctx), s.Subject), nil
		}
		return patchField(ctx, ls.api, ls.l.plural, e, ls.style.Control, value, s, ls.world)
	case a.ID == "delete":
		return ls.delete(ctx, rowAddr(e), s.Subject)
	case a.ID == "assign":
		return ls.assign(ctx, []string{s.Subject}, s.Subject)
	case a.ID == "pile":
		return ls.pileAdd(ctx, []string{s.Subject}, s.Values, s.Subject)
	case strings.HasPrefix(a.ID, "run:"):
		return runConfigAction(ctx, ls.api, strings.TrimPrefix(a.ID, "run:"),
			&actionRun{EntityID: rowAddr(e), EntityType: ls.l.typ}, s.Subject)
	case strings.HasPrefix(a.ID, "set:"):
		return ls.toggle(ctx, a, s, e)
	}
	return unknownSubject(langOf(ctx), s.Subject), nil
}

func unknownSubject(l Lang, subject string) *halyard.Outcome {
	return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: subject,
		Detail: T(l, "This action is not available here.")})
}

// submitMany performs bulk action a for subjects (core 6.8): delete,
// assign and configured actions. It refuses everything when a subject is
// not a row of the page; it stores for the rest when rela refuses one, with
// a warning for it. rela checks authority for each row.
func (ls *listSubmit) submitMany(ctx context.Context, a *halyard.Action, subjects []string) (*halyard.Outcome, error) {
	if out := ls.checkSubjects(subjects); out != nil {
		return out, nil
	}
	if a.ID == "assign" {
		return ls.assign(ctx, subjects, "")
	}
	out := &halyard.Outcome{Outcome: halyard.Stored}
	stored := 0
	for _, id := range subjects {
		var one *halyard.Outcome
		var err error
		switch {
		case a.ID == "delete":
			one, err = ls.deleteOne(ctx, ls.addrOf(id), id)
		case strings.HasPrefix(a.ID, "run:"):
			one, err = runConfigAction(ctx, ls.api, strings.TrimPrefix(a.ID, "run:"),
				&actionRun{EntityID: ls.addrOf(id), EntityType: ls.l.typ}, id)
		default:
			return unknownSubject(langOf(ctx), id), nil
		}
		if err != nil {
			return nil, err
		}
		if one.Outcome == halyard.Refused {
			out.Warnings = append(out.Warnings, one.Refused...)
			continue
		}
		stored++
		out.Warnings = append(out.Warnings, one.Warnings...)
	}
	if stored == 0 {
		return Refused(out.Warnings...), nil
	}
	return out, nil
}

// checkSubjects refuses a bulk submit whose subjects are too many, repeat,
// or are not rows of the page; nil when they are fine.
func (ls *listSubmit) checkSubjects(subjects []string) *halyard.Outcome {
	if len(subjects) == 0 || len(subjects) > maxBulk {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Detail: T(ls.lang, "Select between 1 and 500 rows.")})
	}
	seen := map[string]bool{}
	for _, id := range subjects {
		if seen[id] {
			return Refused(halyard.Problem{Code: halyard.CodeInvalid, Subject: id, Detail: T(ls.lang, "A row is selected twice.")})
		}
		seen[id] = true
		if _, ok := ls.rows[id]; !ok {
			return unknownSubject(ls.lang, id)
		}
	}
	return nil
}

// addrOf is the address of the face row id shows; id itself for a row the
// page did not read.
func (ls *listSubmit) addrOf(id string) string {
	if e := ls.rows[id]; e != nil {
		return rowAddr(e)
	}
	return id
}

// deleteOne deletes the face at addr, the face row subject shows.
func (ls *listSubmit) deleteOne(ctx context.Context, addr, subject string) (*halyard.Outcome, error) {
	if err := ls.api.Do(ctx, http.MethodDelete, apiPath(worldOnly(ls.world), ls.l.plural, addr), nil, nil); err != nil {
		return WriteOutcome(langOf(ctx), subject, err)
	}
	return Stored(subject, nil), nil
}

// delete deletes the face at id and opens the page with `deleted`, which
// offers the undo.
func (ls *listSubmit) delete(ctx context.Context, id, subject string) (*halyard.Outcome, error) {
	out, err := ls.deleteOne(ctx, id, subject)
	if err != nil || out.Outcome != halyard.Stored {
		return out, err
	}
	q := cloneQuery(ls.query)
	q.Set("deleted", id)
	out.To = ls.self(q)
	return relabel(out, subject), nil
}

// undo restores the row the page's `deleted` names, which rela keeps for a
// grace period after a delete.
func (ls *listSubmit) undo(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	id := ls.query.Get("deleted")
	if id == "" {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	if err := ls.api.Do(ctx, http.MethodPost, apiPath(nil, ls.l.plural, id, "restore"), nil, nil); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	q := cloneQuery(ls.query)
	q.Del("deleted")
	out := Stored(s.Subject, nil)
	out.To = ls.self(q)
	return out, nil
}

// assignChunk is the most ids one POST /_assign takes (rela's
// maxAssignEntities).
const assignChunk = 100

// assignResults is rela's answer to POST /_assign: one result per id.
type assignResults struct {
	Results []struct {
		ID     string `json:"id"`
		OK     bool   `json:"ok"`
		Status int    `json:"status,omitempty"`
		Code   string `json:"code,omitempty"`
	} `json:"results"`
}

// assign runs the list's assign block on rows ids, on the face each shows,
// at most assignChunk per request. A refused row is a warning on the stored
// outcome.
func (ls *listSubmit) assign(ctx context.Context, ids []string, subject string) (*halyard.Outcome, error) {
	out := Stored(subject, nil)
	rowOf := map[string]string{}
	for chunk := range slices.Chunk(ids, assignChunk) {
		addrs := make([]string, len(chunk))
		for i, id := range chunk {
			addrs[i] = ls.addrOf(id)
			rowOf[addrs[i]] = id
		}
		body := struct {
			List     string   `json:"list"`
			Entities []string `json:"entities"`
		}{List: ls.l.id, Entities: addrs}
		var res assignResults
		if err := ls.api.Do(ctx, http.MethodPost, "/api/v1/_assign", body, &res); err != nil {
			return WriteOutcome(langOf(ctx), subject, err)
		}
		for _, r := range res.Results {
			if !r.OK {
				out.Warnings = append(out.Warnings, halyard.Problem{Code: halyard.CodeInvalid, Subject: cmp.Or(rowOf[r.ID], r.ID),
					Detail: Tf(ls.lang, "Not assigned: %s.", cmp.Or(r.Code, http.StatusText(r.Status), "refused"))})
			}
		}
	}
	return out, nil
}

// toggle writes a toggle column: the on or off value with the row's token.
func (ls *listSubmit) toggle(ctx context.Context, a *halyard.Action, s *halyard.Submit, e *rowEntity) (*halyard.Outcome, error) {
	on, ok := s.Values["value"].(bool)
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/value", Subject: s.Subject,
			Detail: T(ctx, "A yes or no is required.")}), nil
	}
	field := a.Scope.Field
	var col *listColumn
	for _, c := range ls.l.columns() {
		if c.Property == field && ls.l.isToggle(c) {
			col = &c
			break
		}
	}
	if col == nil {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	var value any = on
	if col.On != "" || col.Off != "" {
		value = col.Off
		if on {
			value = col.On
		}
	}
	return patchField(ctx, ls.api, ls.l.plural, e, field, value, s, ls.world)
}

// patchField writes value to field of e with the precondition the submit
// carries for it. A row with a token for field needs one (core 7.1 rule 5).
func patchField(ctx context.Context, api API, plural string, e *rowEntity, field string, value any,
	s *halyard.Submit, world string) (*halyard.Outcome, error) {
	pre := map[string]string{}
	have := ""
	if e.Versions != nil {
		have = e.Versions.Properties[field]
	}
	t, sent := s.Preconditions[field]
	if have != "" && (!sent || t == "") {
		return Refused(halyard.Problem{Code: halyard.CodeStale, Path: "/fields/" + field, Subject: s.Subject,
			Detail: T(ctx, "The submit lacks the version you saw. Reload the page and try again.")}), nil
	}
	if sent {
		pre[field] = t
	}
	var res rowEntity
	err := api.Do(ctx, http.MethodPatch, apiPath(worldOnly(world), plural, rowAddr(e)),
		patchOf(map[string]any{field: value}, pre), &res)
	if err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, res.Warnings), nil
}

// move places a row before another visible row, or after the last visible
// row. A relation order belongs to the anchor and a manual order to the reader.
func (ls *listSubmit) move(ctx context.Context, s *halyard.Submit) (*halyard.Outcome, error) {
	if _, ok := ls.rows[s.Subject]; !ok {
		return unknownSubject(langOf(ctx), s.Subject), nil
	}
	before, _ := s.Values["before"].(string)
	body := struct {
		ID     string `json:"id"`
		Before string `json:"before,omitempty"`
		After  string `json:"after,omitempty"`
	}{ID: s.Subject}
	order := ls.orderByRelation
	position, requested := s.Values["position"]
	switch {
	case requested:
		token, _ := position.(string)
		page := ls.positionPages[token]
		if page == 0 || before != "" || s.Target != "rows" {
			return invalidPosition(ctx, s.Subject), nil
		}
		q := cloneQuery(ls.restQuery)
		q.Set("page", strconv.Itoa(page))
		dest, err := getJSON[listRead](ctx, ls.api, apiPath(q, ls.l.plural))
		if err != nil {
			return nil, ReadError(err)
		}
		if len(dest.Data) == 0 || dest.Meta.Page != page {
			return invalidPosition(ctx, s.Subject), nil
		}
		neighbour := dest.Data[0].ID
		if token == "next" {
			neighbour = dest.Data[len(dest.Data)-1].ID
			body.After = neighbour
		} else {
			body.Before = neighbour
		}
		if _, duplicate := ls.rows[neighbour]; duplicate || neighbour == "" {
			return invalidPosition(ctx, s.Subject), nil
		}
		other := dest.Meta.RelationOrder
		if order != nil {
			m := *order.meta
			if other == nil || !other.Movable || other.Anchor != m.Anchor || other.AnchorType != m.AnchorType || other.Relation != m.Relation || other.Direction != m.Direction {
				return invalidPosition(ctx, s.Subject), nil
			}
			m.Addresses = map[string]string{s.Subject: m.Addresses[s.Subject], neighbour: other.Addresses[neighbour]}
			order = &relationOrder{&m, order.plural}
		} else if !dest.Meta.ManualOrder || other != nil {
			return invalidPosition(ctx, s.Subject), nil
		}
	case before == s.Subject:
		return Stored(s.Subject, nil), nil
	case before != "":
		if _, ok := ls.rows[before]; !ok {
			return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/before", Subject: s.Subject,
				Detail: T(ctx, "That row is not in this list.")}), nil
		}
		body.Before = before
	default:
		last := ls.lastRow(s.Subject)
		if last == "" {
			return Stored(s.Subject, nil), nil
		}
		body.After = last
	}
	if order != nil {
		return order.move(ctx, ls.api, s.Subject, body.Before, body.After)
	}
	q := cloneQuery(ls.restQuery)
	q.Del("page")
	q.Del("per_page")
	if err := ls.api.Do(ctx, http.MethodPost, apiPath(q, "_list_order"), body, nil); err != nil {
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	return Stored(s.Subject, nil), nil
}

// lastRow is the last row of the page other than id.
func (ls *listSubmit) lastRow(id string) string {
	for i := len(ls.order) - 1; i >= 0; i-- {
		if ls.order[i] != id {
			return ls.order[i]
		}
	}
	return ""
}

// relabel sets the subject of out's problems to subject.
func relabel(out *halyard.Outcome, subject string) *halyard.Outcome {
	for i := range out.Warnings {
		out.Warnings[i].Subject = subject
	}
	return out
}

func invalidPosition(ctx context.Context, id string) *halyard.Outcome {
	return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/position", Subject: id, Detail: T(ctx, "That row is not in this list.")})
}

// Offer destinations by page, resolving the actual neighbour at submit time.
func (lb *listBuild) moveProps() map[string]any {
	props := map[string]any{"order": "manual"}
	if lb.l.grouped() {
		return props
	}
	m := lb.res.Meta
	page := max(m.Page, 1)
	lb.sub.positionPages = map[string]int{}
	var positions []map[string]string
	add := func(key, label string, n int) {
		lb.sub.positionPages[key] = n
		positions = append(positions, map[string]string{"label": label, "target": "rows", "value": key})
	}
	if page > 1 {
		add("prev", T(lb.in, "Start of previous page"), page-1)
	}
	if m.HasMore || m.PerPage > 0 && page*m.PerPage < m.Total {
		add("next", T(lb.in, "End of next page"), page+1)
	}
	if len(positions) > 0 {
		props["positions"] = positions
	}
	return props
}
