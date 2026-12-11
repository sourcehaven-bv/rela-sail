package pages

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// remoteSummary mirrors one remote of GET /_remotes. The counts are rela's,
// over the entries the user may read.
type remoteSummary struct {
	Name           string `json:"name"`
	URL            string `json:"url"`
	CredentialKind string `json:"credential_kind"`
	Push           bool   `json:"push"`
	Conflict       string `json:"conflict"`
	LastRun        string `json:"last_run"`
	NextRun        string `json:"next_run"`
	NextRetry      string `json:"next_retry"`
	Running        bool   `json:"running"`
	Failures       int    `json:"failures"`
	Linked         int    `json:"linked"`
	Conflicts      struct {
		Total    int            `json:"total"`
		ByReason map[string]int `json:"by_reason"`
	} `json:"conflicts"`
}

type remoteEntry struct {
	Kind               string          `json:"kind"`
	Local              string          `json:"local"`
	Type               string          `json:"type"`
	Address            string          `json:"address"`
	Field              string          `json:"field"`
	Fields             []string        `json:"fields"`
	Reason             string          `json:"reason"`
	Cause              string          `json:"cause"`
	Status             int             `json:"status"`
	Fallback           string          `json:"fallback"`
	Since              string          `json:"since"`
	RemoteValue        json.RawMessage `json:"remote_value"`
	RemoteValueOmitted bool            `json:"remote_value_omitted"`
	Superseded         *struct {
		Winner            string          `json:"winner"`
		LocalValue        json.RawMessage `json:"local_value"`
		LocalValueOmitted bool            `json:"local_value_omitted"`
		LostValueKept     bool            `json:"lost_value_kept"`
	} `json:"superseded"`
	Actions map[string]bool `json:"_actions"`
}

type remoteConflictPage struct {
	Data  []remoteEntry `json:"data"`
	Total int           `json:"total"`
}

var remoteReasons = map[string]string{
	"both_changed": "Both changed", "refused": "Refused", "uncertain": "Uncertain create",
	"superseded": "Superseded", "local_deleted": "Deleted here", "remote_deleted": "Deleted on the remote",
}

var remoteCauses = map[string]string{
	"edited": "The other side changed the row", "refused": "The remote refused the write",
	"server_error": "The remote failed to answer", "no_new_row": "The remote created no row",
	"already_linked": "The remote row is already linked", "cancelled": "The push was cancelled",
	"timeout": "The push timed out", "no_answer": "The remote did not answer",
}

var remoteFallbacks = map[string]string{
	"time_withheld":  "held: a last-updated time is not served",
	"time_untrusted": "held: a time lies too far in the future",
	"same_time":      "held: both sides changed at the same time",
}

const remoteNeedPermission = "The remotes page needs the remote:sync permission. Ask an administrator to grant it."

func remotePath(name string) string { return "/remotes/" + admSeg(name) }

// buildRemotes lists the remotes with their run health and conflict counts.
func buildRemotes(ctx context.Context, in Input) (Built, error) {
	var res struct {
		Data []remoteSummary `json:"data"`
	}
	if err := admGet(ctx, in, "_remotes", nil, &res); err != nil {
		if admForbidden(err) {
			return Built{Page: admNoticePage(T(ctx, "Remotes"), T(ctx, remoteNeedPermission))}, nil
		}
		return Built{}, ReadError(err)
	}
	p := admTablePage(T(ctx, "Remotes"), admCol("name", T(ctx, "Name")), admCol("status", T(ctx, "Status")), admCol("last", T(ctx, "Last run")),
		admCol("next", T(ctx, "Next run")), admCol("push", T(ctx, "Push")), admCol("rule", T(ctx, "Conflict rule")),
		admCol("conflicts", T(ctx, "Conflicts")), admCol("linked", T(ctx, "Linked rows")))
	for _, r := range res.Data {
		id := "remote:" + r.Name
		state, tone := T(ctx, "OK"), vocab.ToneSuccess
		switch {
		case r.Running:
			state, tone = T(ctx, "Running"), vocab.ToneActive
		case r.Failures > 0:
			state, tone = Tf(ctx, "Failed %d times in a row", r.Failures), vocab.ToneDanger
		case r.LastRun == "":
			state, tone = T(ctx, "Not run yet"), vocab.ToneNeutral
		}
		text := r.URL
		if r.CredentialKind != "" {
			text += "\n" + Tf(ctx, "Credential: %s", r.CredentialKind)
		}
		if r.NextRetry != "" {
			text += "\n" + Tf(ctx, "Next try %s", admInstant(r.NextRetry))
		}
		conflicts := strconv.Itoa(r.Conflicts.Total)
		if r.Conflicts.Total > 0 {
			var parts []string
			for _, k := range slices.Sorted(maps.Keys(r.Conflicts.ByReason)) {
				parts = append(parts, admOr(T(ctx, remoteReasons[k]), k)+": "+strconv.Itoa(r.Conflicts.ByReason[k]))
			}
			if len(parts) > 0 {
				conflicts += " (" + strings.Join(parts, ", ") + ")"
			}
		}
		push := T(ctx, "Off")
		if r.Push {
			push = T(ctx, "On")
		}
		p.Blocks = append(p.Blocks, admRow(id, r.Name, rec{Tone: tone, Text: text,
			Fields: []baseline.Field{
				admField("name", r.Name), admField("status", state),
				admInstantField("last", r.LastRun, T(ctx, "Never")),
				admInstantField("next", r.NextRun, T(ctx, "Not scheduled")),
				admField("push", push), admField("rule", r.Conflict), admField("conflicts", conflicts),
				admField("linked", strconv.Itoa(r.Linked)),
			}}))
		p.Actions = append(p.Actions, admOpen("open:"+id, Tf(ctx, "Conflicts on %s", r.Name), id, remotePath(r.Name)))
	}
	if len(res.Data) == 0 {
		p.Blocks = append(p.Blocks, admEntry("empty", T(ctx, "Remotes"), T(ctx, "No remotes are set up. Add one to .rela/remotes.yaml.")))
	}
	return Built{Page: p}, nil
}

// The reasons, causes and fallbacks above have Dutch entries; see nl.

// remoteValue is a remote or local value as text.
func remoteValue(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	return valueText(v)
}

// buildRemoteConflicts is one remote's conflict list, paged, with the
// actions `_actions` allows on each entry.
func buildRemoteConflicts(ctx context.Context, in Input) (Built, error) {
	name := in.Args["name"]
	page := admPage(in.Target.Query)
	var res remoteConflictPage
	q := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(admPerPage)}}
	if err := admGet(ctx, in, "_remotes/"+admSeg(name)+"/conflicts", q, &res); err != nil {
		if admForbidden(err) {
			return Built{Page: admNoticePage(Tf(ctx, "Conflicts on %s", name), T(ctx, remoteNeedPermission))}, nil
		}
		return Built{}, ReadError(err)
	}
	p := admTablePage(Tf(ctx, "Conflicts on %s", name), admCol("row", T(ctx, "Row")), admCol("field", T(ctx, "Field")),
		admCol("reason", T(ctx, "Reason")), admCol("remote", T(ctx, "Remote value")), admCol("since", T(ctx, "Since")))
	p.Actions = append(p.Actions, admNav("back", T(ctx, "All remotes"), "/remotes"))
	entries := map[string]remoteEntry{}
	for i, e := range res.Data {
		id := "entry:" + strconv.Itoa(i)
		field := e.Field
		if field == "" {
			field = T(ctx, "Whole row")
			if len(e.Fields) > 0 {
				field += " (" + strings.Join(e.Fields, ", ") + ")"
			}
		}
		why := []string{admOr(T(ctx, remoteReasons[e.Reason]), e.Reason)}
		if e.Cause != "" {
			why = append(why, admOr(T(ctx, remoteCauses[e.Cause]), e.Cause))
		}
		if e.Status != 0 {
			why = append(why, "HTTP "+strconv.Itoa(e.Status))
		}
		if e.Fallback != "" {
			why = append(why, admOr(T(ctx, remoteFallbacks[e.Fallback]), e.Fallback))
		}
		if s := e.Superseded; s != nil {
			if s.Winner == "remote" {
				why = append(why, T(ctx, "The remote value was taken"))
			} else {
				why = append(why, T(ctx, "The local value was kept"))
			}
			switch {
			case !s.LostValueKept:
				why = append(why, T(ctx, "The overwritten value was not kept"))
			case s.LocalValueOmitted:
				why = append(why, T(ctx, "Too large to show"))
			default:
				why = append(why, Tf(ctx, "Overwritten value: %s", remoteValue(s.LocalValue)))
			}
		}
		val := T(ctx, "No value")
		switch {
		case e.RemoteValueOmitted:
			val = T(ctx, "Too large to show")
		case len(e.RemoteValue) > 0:
			val = remoteValue(e.RemoteValue)
		}
		text := e.Type
		if e.Address != "" {
			text += "\n" + e.Address
		}
		p.Blocks = append(p.Blocks, admRow(id, e.Local, rec{Key: e.Type, Tone: vocab.ToneDanger, Text: text,
			Fields: []baseline.Field{
				admField("row", e.Local), admField("field", field), admField("reason", strings.Join(why, ". ")),
				admField("remote", val), admInstantField("since", e.Since, ""),
			}}))
		if e.Kind != "relation" && e.Type != "" {
			p.Actions = append(p.Actions, admOpen("open:"+id, Tf(ctx, "Open %s", e.Local), id, admEntityPath(e.Type, e.Local)))
		}
		var allowed []string
		add := func(action, label string, form []formInput) {
			aid := action + ":" + id
			a := admBlockSubmit(aid, label, id, form)
			if action == "local" && remoteSendsAgain(e) {
				a.Help = T(ctx, "The first create may have reached the remote. Sending the row again then makes a second copy there. If the row exists on the remote, link it instead.")
				a.Confirm = T(ctx, "Send the row again?")
			}
			p.Actions = append(p.Actions, a)
			allowed = append(allowed, aid)
		}
		if e.Actions["resolve_local"] {
			add("local", T(ctx, "Keep local"), nil)
		}
		if e.Actions["resolve_remote"] {
			add("remote", T(ctx, "Take remote"), nil)
		}
		if e.Actions["dismiss"] {
			add("dismiss", T(ctx, "Dismiss"), nil)
		}
		if e.Actions["link"] {
			add("link", T(ctx, "Link"), []formInput{{Name: "address", Label: T(ctx, "Remote row (type/id)"), Type: "text", Required: true}})
		}
		admAllow(p, &p.Blocks[len(p.Blocks)-1], allowed...)
		entries[id] = e
	}
	if len(res.Data) == 0 {
		p.Blocks = append(p.Blocks, admEntry("empty", Tf(ctx, "Conflicts on %s", name), T(ctx, "The conflict list is empty.")))
	}
	admPaging(langOf(ctx), p, remotePath(name), url.Values{}, page, res.Total)
	submit := func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		action, id, _ := strings.Cut(a.ID, ":")
		e, ok := entries[id]
		if !ok {
			return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
				Detail: T(ctx, "This action is not available.")}), nil
		}
		base := "_remotes/" + admSeg(name) + "/conflicts/"
		k := map[string]any{"local": e.Local, "field": e.Field}
		var err error
		switch action {
		case "local", "remote":
			k["take"] = action
			err = admPost(ctx, in, base+"_resolve", k, nil)
		case "dismiss":
			err = admPost(ctx, in, base+"_dismiss", k, nil)
		case "link":
			addr := admValue(s, "address")
			if addr == "" {
				return admInvalid(s, "address", T(ctx, "Name the remote row as type/id.")), nil
			}
			err = admPost(ctx, in, base+"_link", map[string]any{"local": e.Local, "address": addr}, nil)
		}
		if err != nil {
			if p := source.AsAPIError(err); p != nil && p.Status == 409 && p.Code == "remote_busy" {
				return Refused(halyard.Problem{Code: halyard.CodeConflict, Subject: s.Subject,
					Detail: T(ctx, "A sync is running on this remote. Try again shortly.")}), nil
			}
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored}, nil
	}
	return Built{Page: p, Submit: submit}, nil
}

// remoteSendsAgain reports whether Keep local sends an uncertain create
// again, which the SPA confirms first.
func remoteSendsAgain(e remoteEntry) bool {
	return e.Reason == "uncertain"
}
