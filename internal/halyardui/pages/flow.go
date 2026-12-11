package pages

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// The flow pages (TKT-ZAXRXND): my tasks, the run list and one run. They
// decode rela's /_flows answers into the local types below, which mirror
// internal/flowview for the fields the pages show. Every answer passed the
// user's row gate in rela; `_actions` decides which controls a run offers.

type flowDef struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Subject string `json:"subject"`
}

type flowTask struct {
	Run          string `json:"run"`
	Flow         string `json:"flow"`
	FlowLabel    string `json:"flow_label"`
	State        string `json:"state"`
	StateLabel   string `json:"state_label"`
	Subject      string `json:"subject"`
	SubjectTitle string `json:"subject_title"`
	Started      string `json:"started"`
	Branch       string `json:"branch"`
}

type flowTaskPage struct {
	Tasks           []flowTask `json:"tasks"`
	Failed          []flowTask `json:"failed"`
	FailedTruncated bool       `json:"failed_truncated"`
	Total           int        `json:"total"`
	Truncated       bool       `json:"truncated"`
}

type flowJob struct {
	Phase    string `json:"phase"`
	Failed   int    `json:"failed"`
	Attempts int    `json:"attempts"`
	FailKind string `json:"fail_kind"`
	Error    string `json:"error"`
}

type flowPending struct {
	Failures    int      `json:"failures"`
	NextAttempt string   `json:"next_attempt"`
	Job         *flowJob `json:"job"`
}

type flowBranch struct {
	To     string   `json:"to"`
	Fork   []string `json:"fork"`
	Label  string   `json:"label"`
	Roles  []string `json:"roles"`
	Guard  string   `json:"guard"`
	Holds  bool     `json:"holds"`
	Failed bool     `json:"failed"`
	Fields []string `json:"fields"`
}

type flowTimer struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	To    string `json:"to"`
	Due   string `json:"due"`
}

type flowWaiting struct {
	Roles       []string     `json:"roles"`
	YouHold     bool         `json:"you_hold"`
	Form        string       `json:"form"`
	Fields      []string     `json:"fields"`
	FormProblem string       `json:"form_problem"`
	Timers      []flowTimer  `json:"timers"`
	Branches    []flowBranch `json:"branches"`
	Pending     *flowPending `json:"pending"`
	ClaimedBy   string       `json:"claimed_by"`
	Stranded    bool         `json:"stranded"`
}

type flowEvent struct {
	At      string `json:"at"`
	State   string `json:"state"`
	Label   string `json:"label"`
	Via     string `json:"via"`
	Timer   string `json:"timer"`
	By      string `json:"by"`
	ByTitle string `json:"by_title"`
	Branch  string `json:"branch"`
}

type flowPlace struct {
	Branch     string       `json:"branch"`
	State      string       `json:"state"`
	StateLabel string       `json:"state_label"`
	Status     string       `json:"status"`
	Generation int64        `json:"generation"`
	Arrived    bool         `json:"arrived"`
	Waiting    *flowWaiting `json:"waiting"`
	Complete   bool         `json:"complete"`
}

type flowRun struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	Flow          string       `json:"flow"`
	FlowLabel     string       `json:"flow_label"`
	Subject       string       `json:"subject"`
	SubjectTitle  string       `json:"subject_title"`
	State         string       `json:"state"`
	StateLabel    string       `json:"state_label"`
	Status        string       `json:"status"`
	Generation    int64        `json:"generation"`
	Started       string       `json:"started"`
	Completed     string       `json:"completed"`
	Active        bool         `json:"active"`
	Waiting       *flowWaiting `json:"waiting"`
	Log           []flowEvent  `json:"log"`
	Diagram       string       `json:"diagram"`
	Parallel      []flowPlace  `json:"parallel"`
	FailedMessage string       `json:"failed_message"`
	Actions       struct {
		Complete bool `json:"complete"`
		Manage   bool `json:"manage"`
		Cancel   bool `json:"cancel"`
		Retry    bool `json:"retry"`
	} `json:"_actions"`
}

type flowRunPage struct {
	Runs      []flowRun `json:"runs"`
	Total     int       `json:"total"`
	Truncated bool      `json:"truncated"`
}

type flowCompleted struct {
	Written  []string `json:"written"`
	Moved    bool     `json:"moved"`
	Finished bool     `json:"finished"`
	Problem  string   `json:"problem"`
	Warnings []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"warnings"`
}

// flowStatuses are the run statuses in the order the filter offers them.
var flowStatuses = [][2]string{
	{"input_required", "Waiting for input"}, {"working", "Working"}, {"completed", "Completed"},
	{"cancelled", "Cancelled"}, {"failed", "Failed"},
}

func flowStatusLabel(l Lang, s string) string {
	for _, st := range flowStatuses {
		if st[0] == s {
			return T(l, st[1])
		}
	}
	return s
}

func flowStatusTone(s string) string {
	switch s {
	case "working":
		return vocab.ToneActive
	case "input_required":
		return vocab.ToneWaiting
	case "completed":
		return vocab.ToneSuccess
	case "failed":
		return vocab.ToneDanger
	}
	return vocab.ToneNeutral
}

// flowList reads the flows of flows.yaml. A project without flows answers
// 404, which the caller maps.
func flowList(ctx context.Context, in Input) ([]flowDef, error) {
	var out struct {
		Data []flowDef `json:"data"`
	}
	if err := admGet(ctx, in, "_flows", nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

func flowNamed(flows []flowDef, name string) flowDef {
	for _, f := range flows {
		if f.Name == name {
			return f
		}
	}
	return flowDef{}
}

// flowFilter is the query form of the flow lists: a flow choice and, for
// runs, a status choice. Each input shows the current filter.
func flowFilter(l Lang, flows []flowDef, q url.Values, to string, status bool) halyard.Action {
	opts := make([][2]string, 0, len(flows))
	for _, f := range flows {
		opts = append(opts, [2]string{f.Name, admOr(f.Label, f.Name)})
	}
	form := []formInput{{Name: "flow", Label: T(l, "Flow"), Type: "choice", Value: q.Get("flow"),
		Choices: admChoices(T(l, "All flows"), opts...)}}
	if status {
		form = append(form, formInput{Name: "status", Label: T(l, "Status"), Type: "choice",
			Value: q.Get("status"), Choices: admChoices(T(l, "All statuses"), translated(l, flowStatuses)...)})
	}
	return withForm(halyard.Action{Kind: halyard.KindOpen, ID: "filter", Label: T(l, "Filter"), Scope: halyard.Scope{Level: halyard.LevelPage},
		To: to}, form...)
}

// flowQuery is the rela query of a flow list page.
func flowQuery(q url.Values, status bool) (rq url.Values, page int) {
	page = admPage(q)
	out := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(admPerPage)}}
	if f := q.Get("flow"); f != "" {
		out.Set("flow", f)
	}
	if s := q.Get("status"); status && s != "" {
		out.Set("status", s)
	}
	return out, page
}

// flowKeep is the query of a list page that the filter and paging keep.
func flowKeep(q url.Values, status bool) url.Values {
	out := url.Values{}
	if f := q.Get("flow"); f != "" {
		out.Set("flow", f)
	}
	if s := q.Get("status"); status && s != "" {
		out.Set("status", s)
	}
	return out
}

func flowRunPath(id string) string { return "/flows/runs/" + admSeg(id) }

func buildFlowTasks(ctx context.Context, in Input) (Built, error) {
	flows, err := flowList(ctx, in)
	if err != nil {
		return Built{}, ReadError(err)
	}
	rq, page := flowQuery(in.Target.Query, false)
	var res flowTaskPage
	if err := admGet(ctx, in, "_flows/tasks", rq, &res); err != nil {
		return Built{}, ReadError(err)
	}
	p := admTablePage(T(ctx, "Flow tasks"), admCol("flow", T(ctx, "Flow")), admCol("state", T(ctx, "State")),
		admCol("subject", T(ctx, "Item")), admCol("started", T(ctx, "Started")))
	p.Actions = append(p.Actions, flowFilter(langOf(ctx), flows, in.Target.Query, "/flows/tasks", false))
	retry := map[string]string{}
	add := func(prefix string, tasks []flowTask, retryable bool) {
		for i, t := range tasks {
			id := prefix + strconv.Itoa(i)
			state := admOr(t.StateLabel, t.State)
			if t.Branch != "" {
				state += " (branch " + t.Branch + ")"
			}
			tone := vocab.ToneWaiting
			if retryable {
				tone = vocab.ToneDanger
			}
			b := admRow(id, admOr(t.FlowLabel, t.Flow), rec{Tone: tone, Fields: []baseline.Field{
				admField("flow", admOr(t.FlowLabel, t.Flow)), admField("state", state),
				admField("subject", admOr(t.SubjectTitle, t.Subject)), admInstantField("started", t.Started, ""),
			}})
			p.Blocks = append(p.Blocks, b)
			p.Actions = append(p.Actions, admOpen("open:"+id, T(ctx, "Open run"), id, flowRunPath(t.Run)))
			if typ := flowNamed(flows, t.Flow).Subject; typ != "" && t.Subject != "" {
				p.Actions = append(p.Actions, admOpen("subject:"+id, Tf(ctx, "Open %s", admOr(t.SubjectTitle, t.Subject)), id,
					admEntityPath(typ, t.Subject)))
			}
			if retryable {
				p.Actions = append(p.Actions, admBlockSubmit("retry:"+id, T(ctx, "Retry"), id, nil))
				admAllow(p, &p.Blocks[len(p.Blocks)-1], "retry:"+id)
				retry["retry:"+id] = t.Run
			}
		}
	}
	if len(res.Failed) > 0 {
		first := len(p.Blocks)
		add("failed:", res.Failed, true)
		admGroup(p, first, "g:failed", vocab.TypeGroupV1, T(ctx, "Failed runs"),
			vocab.GroupV1{Count: int64(len(res.Failed))}.Encode(), toneDecor(vocab.ToneDanger)...)
	}
	first := len(p.Blocks)
	add("task:", res.Tasks, false)
	if len(res.Failed) > 0 && len(res.Tasks) > 0 {
		admGroup(p, first, "g:tasks", vocab.TypeGroupV1, T(ctx, "Waiting for you"),
			vocab.GroupV1{Count: int64(res.Total)}.Encode(), toneDecor(vocab.ToneWaiting)...)
	}
	if len(res.Tasks) == 0 && len(res.Failed) == 0 {
		p.Blocks = append(p.Blocks, admEntry("empty", T(ctx, "Nothing waits for you"), T(ctx, "Nothing waits for you.")))
	}
	if res.Truncated || res.FailedTruncated {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "truncated",
			Detail: T(ctx, "Not every task could be read. Pick a flow to see the rest.")})
	}
	admPaging(langOf(ctx), p, "/flows/tasks", flowKeep(in.Target.Query, false), page, res.Total)
	submit := func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		run, ok := retry[a.ID]
		if !ok {
			return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
				Detail: T(ctx, "This action is not available.")}), nil
		}
		if err := admPost(ctx, in, "_flows/runs/"+admSeg(run)+"/_retry", nil, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored}, nil
	}
	return Built{Page: p, Submit: submit, Live: []uihost.LiveSub{
		{Key: "tasks", Path: source.PathWith(admAPI+"_flows/tasks", rq)},
	}}, nil
}

func buildFlowRuns(ctx context.Context, in Input) (Built, error) {
	flows, err := flowList(ctx, in)
	if err != nil {
		return Built{}, ReadError(err)
	}
	rq, page := flowQuery(in.Target.Query, true)
	var res flowRunPage
	if err := admGet(ctx, in, "_flows/runs", rq, &res); err != nil {
		return Built{}, ReadError(err)
	}
	p := admTablePage(T(ctx, "Flow runs"), admCol("flow", T(ctx, "Flow")), admCol("state", T(ctx, "State")), admCol("status", T(ctx, "Status")),
		admCol("subject", T(ctx, "Item")), admCol("started", T(ctx, "Started")))
	p.Actions = append(p.Actions, flowFilter(langOf(ctx), flows, in.Target.Query, "/flows/runs", true))
	for _, r := range res.Runs {
		id := "run:" + r.ID
		subject := admOr(r.SubjectTitle, r.Subject)
		if r.Subject == "" {
			subject = T(ctx, "Not visible to you")
		}
		p.Blocks = append(p.Blocks, admRow(id, admOr(r.FlowLabel, r.Flow), rec{
			Tone: flowStatusTone(r.Status),
			Fields: []baseline.Field{
				admField("flow", admOr(r.FlowLabel, r.Flow)), admField("state", admOr(r.StateLabel, r.State)),
				admField("status", flowStatusLabel(langOf(ctx), r.Status)), admField("subject", subject),
				admInstantField("started", r.Started, ""),
			}}))
		p.Actions = append(p.Actions, admOpen("open:"+id, T(ctx, "Open run"), id, flowRunPath(r.ID)))
		if typ := flowNamed(flows, r.Flow).Subject; typ != "" && r.Subject != "" {
			p.Actions = append(p.Actions, admOpen("subject:"+id, Tf(ctx, "Open %s", subject), id, admEntityPath(typ, r.Subject)))
		}
	}
	if len(res.Runs) == 0 {
		p.Blocks = append(p.Blocks, admEntry("empty", T(ctx, "No runs found"), T(ctx, "No runs found.")))
	}
	if res.Truncated {
		p.Warnings = append(p.Warnings, halyard.Problem{Code: "truncated",
			Detail: T(ctx, "Not every run could be read. Pick a flow or a status to see the rest.")})
	}
	admPaging(langOf(ctx), p, "/flows/runs", flowKeep(in.Target.Query, true), page, res.Total)
	return Built{Page: p, Live: []uihost.LiveSub{{Key: "runs", Path: source.PathWith(admAPI+"_flows/runs", rq)}}}, nil
}

// flowRunBlock is the id of the run page's header block.
const flowRunBlock = "run"

func buildFlowRun(ctx context.Context, in Input) (Built, error) {
	id := in.Args["id"]
	var run flowRun
	if err := admGet(ctx, in, "_flows/runs/"+admSeg(id), nil, &run); err != nil {
		return Built{}, ReadError(err)
	}
	flows, err := flowList(ctx, in)
	if err != nil {
		return Built{}, ReadError(err)
	}
	subjectType := flowNamed(flows, run.Flow).Subject
	fr := flowRunPage2{in: in, run: &run, subjectType: subjectType}
	return fr.build(ctx)
}

// flowRunPage2 builds one run page and performs its actions.
type flowRunPage2 struct {
	in          Input
	run         *flowRun
	subjectType string
	plural      string
	// steps maps a complete action id to the step it completes.
	steps map[string]flowStep
}

// flowStep is one step form: the waiting it completes and its inputs.
type flowStep struct {
	waiting *flowWaiting
	gen     int64
	loaded  map[string]any
	types   map[string]string
}

func (fr *flowRunPage2) build(ctx context.Context) (Built, error) {
	run := fr.run
	title := admOr(run.Title, admOr(run.FlowLabel, run.Flow))
	p := &halyard.Page{Title: title, Lens: vocab.TypeItemV1, Subject: flowRunBlock,
		Props: vocab.ItemV1{}.Encode(), Blocks: []halyard.Block{}}
	fields := []baseline.Field{admField(T(ctx, "State"), admOr(run.StateLabel, run.State)),
		admField(T(ctx, "Status"), flowStatusLabel(langOf(ctx), run.Status))}
	if run.Started != "" {
		fields = append(fields, admInstantField(T(ctx, "Started"), run.Started, ""))
	}
	if run.Completed != "" {
		fields = append(fields, admInstantField(T(ctx, "Ended"), run.Completed, ""))
	}
	subject := T(ctx, "Not visible to you")
	if run.Subject != "" {
		subject = admOr(run.SubjectTitle, run.Subject)
	}
	fields = append(fields, admField(T(ctx, "Item"), subject))
	graph, graphOK := parseFlowDiagram(run.Diagram)
	graphOK = graphOK && run.Actions.Manage
	if graphOK && len(graph.edges) > 0 {
		fields = append(fields, graph.transitionsField(langOf(ctx)))
	}
	head := admHeader(flowRunBlock, title, rec{Key: admOr(run.FlowLabel, run.Flow),
		Tone: flowStatusTone(run.Status), Fields: fields})
	head.V = map[string]string{"generation": strconv.FormatInt(run.Generation, 10)}
	// The steps lead the page, before the header (vocabulary 1, Lead).
	if graphOK {
		p.Blocks = append(p.Blocks, graph.stepsBlock(langOf(ctx)))
	}
	p.Blocks = append(p.Blocks, head)
	// The run's own path: rela replays it on every `_flow-run` write, so a
	// completed step, a retry or a cancel by someone else shows at once.
	live := []uihost.LiveSub{{Key: "run", Path: admAPI + "_flows/runs/" + admSeg(fr.in.Args["id"])}}
	if run.Subject != "" && fr.subjectType != "" {
		p.Actions = append(p.Actions, admNav("subject", Tf(ctx, "Open %s", subject), admEntityPath(fr.subjectType, run.Subject)))
		if schema, err := fr.in.Reads.Schema(ctx); err == nil {
			fr.plural = schema.Entities[fr.subjectType].Plural
		}
		if fr.plural != "" {
			live = append(live, uihost.LiveSub{Key: "subject", Path: source.EntityPath(fr.plural, run.Subject, source.Read{})})
		}
	}
	manage := run.Actions.Manage
	var places []flowPlace
	var waiting *flowWaiting
	if run.Active {
		places = run.Parallel
		if len(places) == 0 {
			waiting = run.Waiting
		}
	}
	showStep := waiting != nil && run.Actions.Complete && fr.subjectType != ""
	if waiting != nil && (manage || !showStep) {
		first := len(p.Blocks)
		p.Blocks = append(p.Blocks, flowWaitingBlock(langOf(ctx), "waiting", waiting, manage, showStep, run.FailedMessage))
		admGroup(p, first, "p:waiting", vocab.TypeGroupV1, T(ctx, "Why it waits"), nil)
	}
	fr.steps = map[string]flowStep{}
	if len(places) > 0 {
		first := len(p.Blocks)
		for _, pl := range places {
			bid := "branch:" + pl.Branch
			text := ""
			if pl.Arrived {
				text = T(ctx, "Done. Waits for the other branches.")
			} else if pl.Waiting != nil {
				text = flowWaitingText(langOf(ctx), pl.Waiting, manage, pl.Complete, run.FailedMessage)
			}
			p.Blocks = append(p.Blocks, admRow(bid, Tf(ctx, "Branch %s", pl.Branch), rec{
				Key: admOr(pl.StateLabel, pl.State), Tone: flowStatusTone(pl.Status), Text: text,
				Fields: []baseline.Field{admField(T(ctx, "Status"), flowStatusLabel(langOf(ctx), pl.Status))},
			}))
			if pl.Waiting != nil && pl.Complete && fr.subjectType != "" {
				aid := "complete:" + pl.Branch
				if a, ok := fr.stepAction(ctx, aid, T(ctx, "Complete step"), pl.Waiting, pl.Generation); ok {
					a.Scope = halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: bid}}
					p.Actions = append(p.Actions, a)
					admAllow(p, &p.Blocks[len(p.Blocks)-1], aid)
				}
			}
		}
		admGroup(p, first, "p:parallel", vocab.TypeGroupV1, T(ctx, "Parallel branches"), nil)
	}
	if showStep {
		first := len(p.Blocks)
		if a, ok := fr.stepAction(ctx, "complete", T(ctx, "Complete step"), waiting, run.Generation); ok {
			// A page action, so its subject is the header block whose
			// generation token the client sends as a precondition.
			a.Scope = halyard.Scope{Level: halyard.LevelPage}
			a.Touches = []string{"generation"}
			p.Actions = append(p.Actions, a)
			p.Blocks = append(p.Blocks, admText("step", T(ctx, "Step"), T(ctx, "This step is waiting for you."), ""))
		} else {
			p.Blocks = append(p.Blocks, admText("step", T(ctx, "Step"), Tf(ctx, "This step cannot be completed: its form %s cannot be used. Ask an administrator to fix data-entry.yaml.", waiting.Form), ""))
		}
		admGroup(p, first, "p:step", vocab.TypeGroupV1, T(ctx, "Step"), nil)
	}
	if run.Actions.Retry {
		p.Actions = append(p.Actions, halyard.Action{ID: "retry", Label: T(ctx, "Retry"), Kind: halyard.KindSubmit,
			Scope: halyard.Scope{Level: halyard.LevelPage}})
	}
	if run.Actions.Cancel {
		p.Actions = append(p.Actions, halyard.Action{ID: "cancel", Label: T(ctx, "Cancel run"), Weight: "danger",
			Kind: halyard.KindSubmit, Scope: halyard.Scope{Level: halyard.LevelPage},
			Help:    Tf(ctx, "The %s run stops and cannot be resumed.", admOr(run.FlowLabel, run.Flow)),
			Confirm: T(ctx, "Cancel this run?")})
	}
	if manage && run.Diagram != "" {
		first := len(p.Blocks)
		p.Blocks = append(p.Blocks, admText("diagram", T(ctx, "Diagram"), run.Diagram, "```mermaid\n"+run.Diagram+"\n```"))
		admGroup(p, first, "p:diagram", vocab.TypeGroupV1, T(ctx, "Diagram"), nil)
	}
	if manage && len(run.Log) > 0 {
		first := len(p.Blocks)
		for i := len(run.Log) - 1; i >= 0; i-- {
			e := run.Log[i]
			by := admOr(e.ByTitle, e.By)
			tone := vocab.ToneNeutral
			switch e.Via {
			case "failed":
				tone = vocab.ToneDanger
			case "timer":
				tone = vocab.ToneWaiting
			}
			p.Blocks = append(p.Blocks, admRow("log:"+strconv.Itoa(i), flowEventSummary(e), rec{
				Tone: tone, Fields: []baseline.Field{admInstantField(T(ctx, "At"), e.At, ""), admField(T(ctx, "By"), by)},
			}))
		}
		admGroup(p, first, "p:timeline", vocab.TypeGroupV1, T(ctx, "Timeline"), nil)
	}
	return Built{Page: p, Live: live, Submit: fr.submit}, nil
}

// flowWaitingBlock is a text@1 block saying why a run waits.
func flowWaitingBlock(l Lang, id string, w *flowWaiting, detailed, canComplete bool, failedMessage string) halyard.Block {
	return admText(id, T(l, "Why it waits"), flowWaitingText(l, w, detailed, canComplete, failedMessage), "")
}

// flowWaitingText says why a run waits, as the SPA's FlowWaiting does:
// one plain line for a reader who does not manage the flow, the roles,
// job, guards and timers for one who does.
func flowWaitingText(l Lang, w *flowWaiting, detailed, canComplete bool, failedMessage string) string {
	if w.Stranded {
		return T(l, "This run cannot go on: its state or its flow no longer exists.")
	}
	if !detailed {
		switch {
		case w.Pending != nil && w.Pending.Job != nil && w.Pending.Job.Phase == "failed":
			return admOr(failedMessage, T(l, "Something went wrong at this step. It continues once the team behind this process has solved it."))
		case w.Pending != nil:
			return T(l, "This step is being processed.")
		case len(w.Roles) > 0 && !w.YouHold:
			return T(l, "This step is waiting for someone else.")
		case len(w.Roles) > 0 && canComplete:
			return T(l, "This step is waiting for you.")
		}
		return T(l, "This step is waiting.")
	}
	var lines []string
	if len(w.Roles) > 0 {
		hold := T(l, "You do not have one of these roles.")
		if w.YouHold {
			hold = T(l, "You have one of these roles.")
		}
		lines = append(lines, Tf(l, "Waits for: %s.", strings.Join(w.Roles, ", "))+" "+hold)
	} else if w.Pending == nil {
		lines = append(lines, T(l, "Waits for no one. A change, a timer or the system moves it on."))
	}
	if w.ClaimedBy != "" {
		lines = append(lines, Tf(l, "%s is completing this step now.", w.ClaimedBy))
	}
	if w.Pending != nil {
		if j := w.Pending.Job; j != nil {
			lines = append(lines, flowJobLine(l, j, w.Pending.NextAttempt))
			if j.Error != "" {
				lines = append(lines, Tf(l, "Last error: %s", j.Error))
			}
		} else {
			line := Tf(l, "The outputs of this state are not written yet. Failed attempts: %d.", w.Pending.Failures)
			if w.Pending.NextAttempt != "" {
				line += " " + Tf(l, "Next attempt: %s.", admInstant(w.Pending.NextAttempt))
			}
			lines = append(lines, line)
		}
	}
	if len(w.Branches) > 0 {
		lines = append(lines, T(l, "Moves on when:"))
		for _, b := range w.Branches {
			line := "- " + Tf(l, "to %s", admOr(b.Label, b.To))
			if len(b.Fork) > 0 {
				line = "- " + Tf(l, "to %s at the same time", strings.Join(b.Fork, ", "))
			}
			if b.Guard != "" {
				line += " [" + b.Guard + "]"
			}
			switch {
			case b.Failed:
				line += ": " + T(l, "condition could not be checked")
			case b.Holds:
				line += ": " + T(l, "condition is met")
			default:
				line += ": " + T(l, "condition is not met yet")
			}
			if len(b.Roles) > 0 {
				line += " " + Tf(l, "(by: %s)", strings.Join(b.Roles, ", "))
			}
			lines = append(lines, line)
		}
	}
	if len(w.Timers) > 0 {
		lines = append(lines, T(l, "Timers:"))
		for _, t := range w.Timers {
			line := "- " + admOr(t.Label, t.Name) + ": " + Tf(l, "to %s", t.To)
			if t.Due != "" {
				line += " " + Tf(l, "at %s", admInstant(t.Due))
			}
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func flowJobLine(l Lang, j *flowJob, next string) string {
	attempt := min(j.Failed+1, j.Attempts)
	switch j.Phase {
	case "failed":
		why := map[string]string{
			"permanent": "another attempt cannot fix the error",
			"timeout":   "an attempt timed out, and its outcome is unknown",
			"lost":      "the worker stopped, and the outcome is unknown",
		}[j.FailKind]
		// The reasons have Dutch entries; see nl.
		return Tf(l, "The job of this step failed after %d failed attempts: %s. Retry the run to start again.",
			j.Failed, admOr(T(l, why), T(l, "no attempts are left")))
	case "waiting":
		if next != "" {
			if j.Failed > 0 {
				return Tf(l, "The job of this step failed and is retried: attempt %d of %d, at %s.", attempt, j.Attempts, admInstant(next))
			}
			return Tf(l, "The job of this step waits for attempt %d of %d, at %s.", attempt, j.Attempts, admInstant(next))
		}
		if j.Failed > 0 {
			return Tf(l, "The job of this step failed and is retried: attempt %d of %d.", attempt, j.Attempts)
		}
		return Tf(l, "The job of this step waits for attempt %d of %d.", attempt, j.Attempts)
	}
	return Tf(l, "The job of this step runs: attempt %d of %d.", attempt, j.Attempts)
}

func flowEventSummary(e flowEvent) string {
	state := admOr(e.Label, e.State)
	var s string
	switch e.Via {
	case "start":
		s = "started in " + state
	case "done":
		s = "moved to " + state + " when the step was done"
	case "change":
		s = "moved to " + state + " after a change"
	case "timer":
		s = "moved to " + state + " when timer " + e.Timer + " ran out"
	case "join":
		s = "joined in " + state
	case "cancel":
		s = "cancelled in " + state
	case "failed":
		s = "the job of " + state + " failed"
	default:
		s = "moved to " + state
	}
	if e.Branch != "" {
		s += " (branch " + e.Branch + ")"
	}
	return s
}

// stepAction is the complete action of the step w at generation gen: one
// input per field rela lets the step send, in the order of the step's
// data-entry form, filled from the subject as the user may read it. ok is
// false when the form cannot be used.
func (fr *flowRunPage2) stepAction(ctx context.Context, id, label string, w *flowWaiting, gen int64) (halyard.Action, bool) {
	if w.FormProblem != "" {
		return halyard.Action{}, false
	}
	var form *formFields
	if w.Form != "" {
		if fr.in.Config == nil {
			return halyard.Action{}, false
		}
		f, ok := fr.in.Config.Forms[w.Form]
		if !ok {
			return halyard.Action{}, false
		}
		form = &formFields{labels: map[string]string{}}
		all := slices.Clone(f.Fields)
		for _, st := range f.Steps {
			all = append(all, st.Fields...)
		}
		for _, ff := range all {
			if ff.Property == "" || ff.Hidden || slices.Contains(form.order, ff.Property) {
				continue
			}
			form.order = append(form.order, ff.Property)
			form.labels[ff.Property] = ff.Label
		}
	}
	writable := w.Fields
	names := writable
	if form != nil {
		names = nil
		for _, n := range form.order {
			if slices.Contains(writable, n) {
				names = append(names, n)
			}
		}
	}
	step := flowStep{waiting: w, gen: gen, loaded: map[string]any{}, types: map[string]string{}}
	var defs map[string]v1.PropertyDef
	var customs map[string]v1.CustomType
	if schema, err := fr.in.Reads.Schema(ctx); err == nil {
		defs = schema.Entities[fr.subjectType].Properties
		customs = schema.Types
	}
	if fr.plural != "" && fr.run.Subject != "" && len(names) > 0 {
		if e, err := fr.in.Reads.Entity(ctx, fr.plural, fr.run.Subject, source.Read{}); err == nil {
			for _, n := range names {
				step.loaded[n] = e.Properties[n]
			}
		}
	}
	a := halyard.Action{ID: id, Label: label, Weight: "main", Kind: halyard.KindSubmit}
	for _, n := range names {
		def := defs[n]
		lbl := n
		if form != nil && form.labels[n] != "" {
			lbl = form.labels[n]
		} else if def.Label != "" {
			lbl = def.Label
		}
		input, typ := admInputFor(n, lbl, def, customs, step.loaded[n])
		step.types[n] = typ
		addInputs(&a, input)
	}
	fr.steps[id] = step
	return a, true
}

type formFields struct {
	order  []string
	labels map[string]string
}

// admInputFor is the form input for property name with label, typed after
// def, at value v. typ names how a submitted value converts back.
func admInputFor(name, label string, def v1.PropertyDef, customs map[string]v1.CustomType,
	v any,
) (in formInput, typ string) {
	in = formInput{Name: name, Label: label, Type: "text", Required: def.Required}
	values := def.Values
	if c, ok := customs[def.Type]; ok && len(values) == 0 {
		values = c.Values
	}
	switch {
	case def.List:
		in.Type = "multichoice"
		var cur []string
		if l, ok := v.([]any); ok {
			for _, x := range l {
				cur = append(cur, valueText(x))
			}
		}
		for _, val := range values {
			in.Choices = append(in.Choices, choice{Value: val, Label: admOr(def.Labels[val], val)})
		}
		if len(values) == 0 {
			in.Type = "longtext"
			in.Value = strings.Join(cur, "\n")
			return in, "lines"
		}
		in.Value = cur
		return in, "list"
	case len(values) > 0:
		in.Type = "choice"
		in.Choices = []choice{{Value: "", Label: ""}}
		for _, val := range values {
			in.Choices = append(in.Choices, choice{Value: val, Label: admOr(def.Labels[val], val)})
		}
		in.Value = valueText(v)
		return in, "text"
	case def.Type == "boolean":
		in.Type = "boolean"
		b, _ := v.(bool)
		in.Value = b
		in.Required = false
		return in, "boolean"
	case def.Type == "integer" || def.Type == "decimal" || def.Type == "number":
		in.Type = "number"
		in.Value = valueText(v)
		return in, def.Type
	case def.Type == "date":
		in.Type = "date"
		in.Value = valueText(v)
		return in, "text"
	case def.Type == "text" || def.Type == "markdown":
		in.Type = "longtext"
		in.Value = valueText(v)
		return in, "text"
	}
	in.Value = valueText(v)
	return in, "text"
}

// admConvert converts a submitted form value to the JSON value rela stores
// for a property of kind typ (see admInputFor). ok is false for a value of
// the wrong shape.
func admConvert(v any, typ string) (any, bool) {
	switch typ {
	case "boolean":
		b, ok := v.(bool)
		return b, ok
	case "list":
		l, ok := v.([]any)
		if !ok {
			return nil, false
		}
		out := make([]string, 0, len(l))
		for _, x := range l {
			s, ok := x.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	case "lines":
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		out := []string{}
		for l := range strings.SplitSeq(s, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				out = append(out, l)
			}
		}
		return out, true
	case "integer":
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		if strings.TrimSpace(s) == "" {
			return nil, true
		}
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return n, err == nil
	case "decimal", "number":
		s, ok := v.(string)
		if !ok {
			return nil, false
		}
		if strings.TrimSpace(s) == "" {
			return nil, true
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return n, err == nil
	}
	s, ok := v.(string)
	if ok && s == "" {
		return nil, true
	}
	return s, ok
}

// admSame reports whether a converted value equals the stored one.
func admSame(a, stored any) bool {
	if a == nil {
		return stored == nil || stored == "" || stored == false
	}
	return valueText(a) == valueText(stored)
}

func (fr *flowRunPage2) submit(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
	run := fr.run
	runPath := "_flows/runs/" + admSeg(run.ID)
	switch a.ID {
	case "retry":
		if err := admPost(ctx, fr.in, runPath+"/_retry", nil, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored}, nil
	case "cancel":
		if err := admPost(ctx, fr.in, runPath+"/_cancel", nil, nil); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		return &halyard.Outcome{Outcome: halyard.Stored}, nil
	}
	step, ok := fr.steps[a.ID]
	if !ok {
		return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
			Detail: T(ctx, "This action is not available.")}), nil
	}
	gen := step.gen
	if a.ID == "complete" {
		// The generation the user saw: rela refuses with 409 when the run
		// moved on since.
		seen, ok := flowGeneration(s)
		if !ok {
			return Refused(halyard.Problem{Code: halyard.CodeStale, Subject: s.Subject,
				Detail: T(ctx, "The submit lacks the version you saw. Reload the page and try again.")}), nil
		}
		gen = seen
	}
	props := map[string]any{}
	for _, in := range formInputs(a) {
		raw, sent := s.Values[in.Name]
		if !sent {
			continue
		}
		v, ok := admConvert(raw, step.types[in.Name])
		if !ok {
			return admInvalid(s, in.Name, T(ctx, "This value is not valid.")), nil
		}
		// Only what the user changed, so a value edited elsewhere meanwhile
		// is not overwritten with the one the form showed.
		if !admSame(v, step.loaded[in.Name]) {
			props[in.Name] = v
		}
	}
	var done flowCompleted
	err := admPost(ctx, fr.in, runPath+"/_complete", map[string]any{"generation": gen, "properties": props}, &done)
	if err != nil {
		if p := source.AsAPIError(err); p != nil && p.Status == 409 {
			return Refused(halyard.Problem{Code: halyard.CodeStale, Subject: s.Subject,
				Detail: T(ctx, "The run moved on before your step was saved. It has been reloaded.")}), nil
		}
		return WriteOutcome(langOf(ctx), s.Subject, err)
	}
	out := &halyard.Outcome{Outcome: halyard.Stored}
	for _, w := range done.Warnings {
		out.Warnings = append(out.Warnings, halyard.Problem{Code: "warning", Path: "/values/" + w.Field,
			Subject: s.Subject, Detail: w.Message})
	}
	if msg := map[string]string{
		"guard":    T(ctx, "The step was saved, but a condition of the next step could not be checked."),
		"moved":    T(ctx, "The step was saved, but the run had moved on meanwhile."),
		"settling": T(ctx, "The step was saved. The run's outputs are still being written and are retried."),
		"blocked":  T(ctx, "The run stays at this step: the condition of the next step does not hold yet."),
	}[done.Problem]; msg != "" {
		out.Warnings = append(out.Warnings, halyard.Problem{Code: done.Problem, Subject: s.Subject, Detail: msg})
	}
	return out, nil
}

// flowGeneration is the run generation the user saw, from the submit's
// precondition. ok is false when it is missing or not a number: a stale
// view, not a fault.
func flowGeneration(s *halyard.Submit) (gen int64, ok bool) {
	n, err := strconv.ParseInt(s.Preconditions["generation"], 10, 64)
	return n, err == nil
}

// translated is pairs with the second of each translated into l.
func translated(l Lang, pairs [][2]string) [][2]string {
	out := make([][2]string, len(pairs))
	for i, p := range pairs {
		out[i] = [2]string{p[0], T(l, p[1])}
	}
	return out
}
