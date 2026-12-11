package pages

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// The job page: /job/{id}, a task screen that follows one command run.
// rela runs the command as a job (POST /api/v1/_jobs) and keeps its output;
// the page draws GET /api/v1/_jobs/{id} as a log@1 block and watches that
// path, so rela wakes it as output arrives and when the run ends. A job is
// its starter's alone: anyone else gets rela's 404.
//
// The SPA's command runner (CommandModal) streams the same run over
// /api/command/{id}; the job keeps the run when the page or the stream
// goes away, which a Halyard stream needs.

// jobView is GET /api/v1/_jobs/{id}.
type jobView struct {
	ID      string   `json:"id"`
	Command string   `json:"command"`
	Label   string   `json:"label"`
	Lines   []string `json:"lines"`
	Dropped int64    `json:"dropped"`
	Done    bool     `json:"done"`
	Success bool     `json:"success"`
	Error   string   `json:"error"`
	Files   []struct {
		Label string `json:"label"`
		Token string `json:"token"`
	} `json:"files"`
}

func jobAPIPath(id string) string { return apiV1 + "_jobs/" + url.PathEscape(id) }

// JobPath is the Halyard path of the job page, inside space.
func JobPath(space, id string) string { return inSpace(space, "/job/"+url.PathEscape(id)) }

func jobRoutes() []Route {
	return []Route{{Pattern: "job/{id}", Build: buildJob}}
}

func buildJob(ctx context.Context, in Input) (Built, error) {
	id := in.Args["id"]
	var j jobView
	if err := in.API.Do(ctx, http.MethodGet, jobAPIPath(id), nil, &j); err != nil {
		return Built{}, ReadError(err)
	}
	status, tone, state := T(ctx, "running"), vocab.ToneActive, vocab.LogV1StateRunning
	switch {
	case j.Done && j.Success:
		status, tone, state = T(ctx, "done"), vocab.ToneSuccess, vocab.LogV1StateSucceeded
	case j.Done:
		status, tone, state = T(ctx, "failed"), vocab.ToneDanger, vocab.LogV1StateFailed
	}
	label := orStr(j.Label, j.Command)
	head := admHeader("job", label, rec{Key: j.Command, Tone: tone,
		Fields: []baseline.Field{{Field: "status", Label: T(ctx, "Status"), Value: status}}})
	// rela usually writes the failure into the output; when it did not,
	// the log ends with Error so the reader sees why the run failed.
	lines := append([]string{}, j.Lines...)
	if j.Error != "" && !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, j.Error) }) {
		lines = append(lines, "Error: "+j.Error)
	}
	p := &halyard.Page{Title: Tf(ctx, "Run %s", label), Subject: "job", Blocks: []halyard.Block{
		head,
		{ID: "log", Type: vocab.TypeLogV1, Label: T(ctx, "Output"),
			Props: vocab.LogV1{Lines: lines, Dropped: j.Dropped, State: state}.Encode()},
	}}
	for i, f := range j.Files {
		// The file is listed; rela serves its download at
		// /api/command-file/{token}, outside the API loopback, so the page
		// cannot offer it yet (a gap in the notes).
		p.Blocks = append(p.Blocks, halyard.Block{ID: "file:" + strconv.Itoa(i), Type: baseline.TypeEntryV1,
			Label: orStr(f.Label, T(ctx, "File")), Props: baseline.EntryV1{Fields: []baseline.Field{}, Text: T(ctx, "File made by the run.")}.Encode()})
	}
	if !j.Done {
		p.Actions = append(p.Actions, halyard.Action{ID: "cancel", Label: T(ctx, "Cancel"), Weight: "danger", Confirm: T(ctx, "Cancel this job?"),
			Scope: halyard.Scope{Level: halyard.LevelPage}, Kind: halyard.KindSubmit})
	}
	submit := func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		if a.ID != "cancel" {
			return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
				Detail: T(ctx, "This action is not available.")}), nil
		}
		if err := in.API.Do(ctx, http.MethodPost, jobAPIPath(id)+"/_cancel", struct{}{}, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored}, nil
	}
	return Built{Page: p, Submit: submit, Live: []uihost.LiveSub{{Key: "job", Path: jobAPIPath(id)}}}, nil
}

// startJob starts command id as a job, for the entity addr when the
// command runs in the entity context, and opens its page.
func startJob(ctx context.Context, api API, space string, c command, addr, subject string) (*halyard.Outcome, error) {
	q := url.Values{"command": {c.ID}}
	if strings.EqualFold(c.Context, "entity") {
		q.Set("entity_id", addr)
	}
	var j jobView
	if err := api.Do(ctx, http.MethodPost, apiV1+"_jobs?"+q.Encode(), struct{}{}, &j); err != nil {
		return WriteOutcome(langOf(ctx), subject, err)
	}
	return &halyard.Outcome{Outcome: halyard.Stored, To: JobPath(space, j.ID), Intent: "task"}, nil
}
