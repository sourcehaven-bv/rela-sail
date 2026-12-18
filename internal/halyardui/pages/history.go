package pages

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// The version history pages (entity and relation). Both read the timeline
// and the two compared versions as the user, and compute a text diff
// between two texts the user may read. The diff is no aggregate: it shows
// nothing that is not in the two versions. Like the SPA, they are not
// live.

// historyVersion is one row of a timeline (entity or relation).
type historyVersion struct {
	Version   int64  `json:"version"`
	Op        string `json:"op"`
	CreatedAt string `json:"created_at"`
	Principal struct {
		User string `json:"user"`
		Tool string `json:"tool"`
	} `json:"principal"`
	PrevID      string `json:"prev_id"`
	PrevFace    string `json:"prev_face"`
	PrevFrom    string `json:"prev_from"`
	PrevTo      string `json:"prev_to"`
	TriggeredBy string `json:"triggered_by"`
	Origin      *struct {
		Kind       string `json:"kind"`
		Source     string `json:"source"`
		Definition string `json:"definition"`
	} `json:"origin"`
}

// historySide is one compared side: its body and its properties.
type historySide struct {
	content string
	props   map[string]any
}

// historySpec is what differs between the entity and the relation page.
type historySpec struct {
	title    string
	subject  string
	base     string // Halyard path of the page, without query
	versions []historyVersion
	// current names the live side: "current" (entity) or "latest" (relation).
	current string
	// sideOf reads a version; v 0 is the live side.
	sideOf     func(ctx context.Context, v int64) (historySide, error)
	canRestore bool
	restore    func(ctx context.Context, v int64) error
	defaults   func() (int64, int64)
	back       halyard.Action
	keep       url.Values
}

// historySel parses a side of the query: "current" or a known version.
func historySel(raw string, versions []historyVersion, def int64) int64 {
	if raw == "current" {
		return 0
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return def
	}
	for _, v := range versions {
		if v.Version == n {
			return n
		}
	}
	return def
}

func historyUnavailable(err error) bool {
	p := source.AsAPIError(err)
	return p != nil && p.Status == http.StatusNotImplemented
}

func buildHistory(ctx context.Context, in Input) (Built, error) {
	typ, id := in.Args["type"], in.Args["id"]
	rd := source.Read{World: in.Target.Read.World}
	wq := url.Values{}
	if rd.World != "" {
		wq.Set("world", rd.World)
	}
	hpath := "_history/" + admSeg(typ) + "/" + admSeg(id)
	var tl struct {
		Versions        []historyVersion `json:"versions"`
		Face            string           `json:"face"`
		WorldFaceAbsent bool             `json:"world_face_absent"`
	}
	if err := admGet(ctx, in, hpath, wq, &tl); err != nil {
		if historyUnavailable(err) {
			p := admNotice(T(ctx, "Version history"), typ+" · "+id, T(ctx, "Version history is not available for this deployment."))
			p.Actions = []halyard.Action{admNav("back", T(ctx, "Back to entity"), admHalyardPath(EntityPath(in, typ, id), wq))}
			return Built{Page: p}, nil
		}
		return Built{}, ReadError(err)
	}
	schema, err := in.Reads.Schema(ctx)
	if err != nil {
		return Built{}, ReadError(err)
	}
	def := schema.Entities[typ]
	var cur *v1.Entity
	if def.Plural != "" {
		cur, _ = in.Reads.Entity(ctx, def.Plural, id, rd)
	}
	subject := admOr(def.Label, humanize(typ))
	if cur != nil {
		if cur.Title != "" && cur.Title != cur.ID {
			subject = cur.Title
		}
	}
	if rd.World != "" && tl.Face != "" {
		subject += " · " + tl.Face
	}
	addr := id
	if cur != nil && cur.Self != "" {
		if last, err := url.PathUnescape(cur.Self[strings.LastIndex(cur.Self, "/")+1:]); err == nil && last != "" {
			addr = last
		}
	}
	spec := historySpec{
		title: T(ctx, "Version history"), subject: subject, versions: tl.Versions, current: "current",
		base: inSpace(in.Target.Space, "/history/"+admSeg(typ)+"/"+admSeg(id)), keep: wq,
		canRestore: historyMayRestore(cur),
		back:       admNav("back", T(ctx, "Back to entity"), admHalyardPath(EntityPath(in, typ, id), wq)),
		sideOf: func(ctx context.Context, v int64) (historySide, error) {
			if v == 0 {
				if cur == nil {
					return historySide{}, nil
				}
				return historySide{content: cur.Content, props: cur.Properties}, nil
			}
			var snap struct {
				Entity v1.Entity `json:"entity"`
			}
			if err := admGet(ctx, in, hpath+"/"+strconv.FormatInt(v, 10), wq, &snap); err != nil {
				return historySide{}, err
			}
			return historySide{content: snap.Entity.Content, props: snap.Entity.Properties}, nil
		},
		restore: func(ctx context.Context, v int64) error {
			return admPost(ctx, in, "_history/"+admSeg(typ)+"/"+admSeg(addr)+"/"+strconv.FormatInt(v, 10)+"/restore", nil, nil)
		},
		defaults: func() (int64, int64) {
			if len(tl.Versions) == 0 {
				return 0, 0
			}
			return tl.Versions[len(tl.Versions)-1].Version, 0
		},
	}
	if tl.WorldFaceAbsent {
		p := admNotice(T(ctx, "Version history"), subject, Tf(ctx, "This entity has no %s face, so it has no history in that world.", rd.World))
		p.Actions = []halyard.Action{spec.back}
		return Built{Page: p}, nil
	}
	return historyPage(ctx, in, spec)
}

func buildRelationHistory(ctx context.Context, in Input) (Built, error) {
	a := in.Args
	rpath := "_relation_history/" + admSeg(a["fromType"]) + "/" + admSeg(a["from"]) + "/" + admSeg(a["relType"]) + "/" + admSeg(a["to"])
	var tl struct {
		Versions []historyVersion `json:"versions"`
	}
	if err := admGet(ctx, in, rpath, nil, &tl); err != nil {
		if historyUnavailable(err) {
			p := admNotice(T(ctx, "Relation history"), humanize(a["relType"]),
				T(ctx, "Relation version history is not available for this deployment."))
			p.Actions = []halyard.Action{admNav("back", T(ctx, "Back to entity"), EntityPath(in, a["fromType"], a["from"]))}
			return Built{Page: p}, nil
		}
		return Built{}, ReadError(err)
	}
	newest := func() int64 {
		if len(tl.Versions) == 0 {
			return 0
		}
		return tl.Versions[len(tl.Versions)-1].Version
	}
	spec := historySpec{
		title: T(ctx, "Relation history"), subject: humanize(a["relType"]),
		versions: tl.Versions, current: "latest", canRestore: true,
		base: inSpace(in.Target.Space, "/relation-history/"+admSeg(a["fromType"])+"/"+admSeg(a["from"])+"/"+admSeg(a["relType"])+"/"+admSeg(a["to"])),
		back: admNav("back", T(ctx, "Back to entity"), EntityPath(in, a["fromType"], a["from"])),
		sideOf: func(ctx context.Context, v int64) (historySide, error) {
			if v == 0 {
				v = newest()
			}
			if v == 0 {
				return historySide{}, nil
			}
			var snap struct {
				Relation struct {
					Content string         `json:"content"`
					Meta    map[string]any `json:"meta"`
				} `json:"relation"`
			}
			if err := admGet(ctx, in, rpath+"/"+strconv.FormatInt(v, 10), nil, &snap); err != nil {
				return historySide{}, err
			}
			return historySide{content: snap.Relation.Content, props: snap.Relation.Meta}, nil
		},
		restore: func(ctx context.Context, v int64) error {
			return admPost(ctx, in, rpath+"/"+strconv.FormatInt(v, 10)+"/restore", nil, nil)
		},
		defaults: func() (int64, int64) {
			if len(tl.Versions) < 2 {
				return 0, 0
			}
			return tl.Versions[len(tl.Versions)-2].Version, 0
		},
	}
	return historyPage(ctx, in, spec)
}

// historyBlock is the id of a history page's header block.
const historyBlock = "history"

func historyPage(ctx context.Context, in Input, h historySpec) (Built, error) {
	db, dt := h.defaults()
	base := historySel(in.Target.Query.Get("base"), h.versions, db)
	target := historySel(in.Target.Query.Get("target"), h.versions, dt)
	live := T(ctx, "Current")
	if h.current == "latest" {
		live = T(ctx, "Latest")
	}
	val := func(v int64) string {
		if v == 0 {
			return "current"
		}
		return strconv.FormatInt(v, 10)
	}
	label := func(v int64) string {
		if v == 0 {
			return live
		}
		return Tf(ctx, "Version %d", v)
	}
	p := &halyard.Page{Title: h.title, Lens: vocab.TypeItemV1, Subject: historyBlock, Props: vocab.ItemV1{}.Encode()}
	p.Blocks = append(p.Blocks, admHeader(historyBlock, h.subject, rec{}))
	// The way back is a button, as the SPA's "Terug naar item", not only
	// the shell's back chevron.
	back := h.back
	back.Weight = "main"
	p.Actions = append(p.Actions, back)
	selPath := func(b, t int64) string {
		q := url.Values{}
		maps.Copy(q, h.keep)
		q.Set("base", val(b))
		q.Set("target", val(t))
		return admHalyardPath(h.base, q)
	}
	if len(h.versions) == 0 {
		p.Blocks = append(p.Blocks, admText("empty", T(ctx, "Versions"), T(ctx, "No versions recorded yet"), ""))
		admGroup(p, 1, "p:versions", vocab.TypeGroupV1, T(ctx, "Versions"), nil)
		return Built{Page: p}, nil
	}
	// The compare form: a query form over base and target, newest first.
	p.Props = vocab.ItemV1{Navigate: []string{"changes"}}.Encode()
	opts := []choice{{Value: "current", Label: live}}
	for i := len(h.versions) - 1; i >= 0; i-- {
		v := h.versions[i]
		opts = append(opts, choice{Value: strconv.FormatInt(v.Version, 10), Label: Tf(ctx, "Version %d", v.Version)})
	}
	compareTo := admHalyardPath(h.base, h.keep)
	p.Actions = append(p.Actions,
		withForm(halyard.Action{Kind: halyard.KindOpen, ID: "compare", Label: T(ctx, "Compare"), Scope: halyard.Scope{Level: halyard.LevelPage}, To: compareTo},
			formInput{Name: "base", Label: T(ctx, "From"), Type: "choice", Required: true, Value: val(base), Choices: opts},
			formInput{Name: "target", Label: T(ctx, "To"), Type: "choice", Required: true, Value: val(target), Choices: opts},
		),
		halyard.Action{ID: "swap", Label: T(ctx, "Swap sides"), Kind: halyard.KindOpen,
			Scope: halyard.Scope{Level: halyard.LevelMarkup, Target: &halyard.Target{ID: formID("compare")}},
			To:    selPath(target, base), Intent: "replace", Props: map[string]any{"icon": "swap"}})
	// The timeline, oldest first as rela sends it.
	first := len(p.Blocks)
	var restorable = map[string]int64{}
	for _, v := range h.versions {
		id := "v:" + strconv.FormatInt(v.Version, 10)
		// The actor only, as in the entity's Changes: the tool means
		// nothing to a user.
		who := admOr(v.Principal.User, T(ctx, "unknown"))
		var notes []string
		if v.PrevID != "" {
			notes = append(notes, T(ctx, "Renamed"))
		}
		if v.PrevFrom != "" || v.PrevTo != "" {
			notes = append(notes, T(ctx, "Linked items changed"))
		}
		if v.TriggeredBy != "" {
			notes = append(notes, v.TriggeredBy)
		}
		if o := v.Origin; o != nil && o.Kind != "" {
			s := o.Kind
			if o.Source != "" {
				s += " from " + o.Source
			}
			if o.Definition != "" {
				s += " (" + o.Definition + ")"
			}
			notes = append(notes, s)
		}
		tone := vocab.ToneNeutral
		if v.Version == base {
			tone = vocab.ToneActive
		}
		p.Blocks = append(p.Blocks, admRow(id, "v"+strconv.FormatInt(v.Version, 10), rec{
			Key: v.Op, Tone: tone, Text: strings.Join(notes, "\n"),
			Fields: []baseline.Field{admField(T(ctx, "Who"), who), admInstantField(T(ctx, "When"), v.CreatedAt, "")},
		}))
		p.Actions = append(p.Actions, admOpen("select:"+id, Tf(ctx, "Compare from v%d", v.Version), id,
			selPath(v.Version, target)))
		if h.canRestore && v.Op != "delete" {
			aid := "restore:" + id
			p.Actions = append(p.Actions, admBlockSubmit(aid, T(ctx, "Restore"), id, nil))
			admAllow(p, &p.Blocks[len(p.Blocks)-1], aid)
			restorable[aid] = v.Version
		}
	}
	admGroup(p, first, "p:versions", vocab.TypeGroupV1, T(ctx, "Versions"), vocab.GroupV1{Count: int64(len(h.versions)), Collapsed: true}.Encode())
	// The diff between base and target.
	first = len(p.Blocks)
	if base == target {
		p.Blocks = append(p.Blocks, admText("diff:none", T(ctx, "Changes"), T(ctx, "Select two different sides to compare."), ""))
	} else {
		before, err := h.sideOf(ctx, base)
		if err != nil {
			return Built{}, ReadError(err)
		}
		after, err := h.sideOf(ctx, target)
		if err != nil {
			return Built{}, ReadError(err)
		}
		n := 0
		for _, k := range slices.Sorted(maps.Keys(historyKeys(before.props, after.props))) {
			b, ok1 := before.props[k]
			a, ok2 := after.props[k]
			bt, at := historyShow(b, ok1), historyShow(a, ok2)
			if bt == at {
				continue
			}
			n++
			op, tone := "changed", vocab.ToneWaiting
			switch {
			case !ok1 || b == nil:
				op, tone = "added", vocab.ToneSuccess
			case !ok2 || a == nil:
				op, tone = "removed", vocab.ToneDanger
			}
			p.Blocks = append(p.Blocks, admRow("prop:"+k, k, rec{Key: op, Tone: tone,
				Fields: []baseline.Field{admField(T(ctx, "Before"), bt), admField(T(ctx, "After"), at)}}))
		}
		if before.content != after.content {
			n++
			diff := vocab.DiffV1{Format: vocab.DiffV1FormatMarkdown, Hunks: admLineDiff(before.content, after.content)}
			p.Blocks = append(p.Blocks, halyard.Block{ID: "diff:content", Type: vocab.TypeDiffV1, Label: T(ctx, "Content"),
				Props: diff.Encode()})
		}
		if n == 0 {
			p.Blocks = append(p.Blocks, admText("diff:same", T(ctx, "Changes"), T(ctx, "These two are identical."), ""))
		}
	}
	admGroup(p, first, "p:diff", vocab.TypeGroupV1, label(base)+" → "+label(target), nil)
	submit := func(ctx context.Context, a *halyard.Action, s *halyard.Submit) (*halyard.Outcome, error) {
		v, ok := restorable[a.ID]
		if !ok {
			return Refused(halyard.Problem{Code: halyard.CodeUnknownAction, Subject: s.Subject,
				Detail: T(ctx, "This action is not available.")}), nil
		}
		if err := h.restore(ctx, v); err != nil {
			return WriteOutcome(langOf(ctx), s.Subject, err)
		}
		// After a restore the pair resets to the defaults, as in the SPA.
		return &halyard.Outcome{Outcome: halyard.Stored, To: admHalyardPath(h.base, h.keep), Intent: "replace"}, nil
	}
	return Built{Page: p, Submit: submit}, nil
}

// historyMayRestore follows rela's update affordance of the live entity:
// absent or true offers Restore, as in the SPA. rela checks the restore.
func historyMayRestore(cur *v1.Entity) bool {
	if cur == nil {
		return true
	}
	u, ok := cur.Actions["update"]
	return !ok || u
}

func historyKeys(a, b map[string]any) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// historyShow is a property value as the SPA shows it: ∅ for none.
func historyShow(v any, ok bool) string {
	if !ok || v == nil || v == "" {
		return "∅"
	}
	if l, isList := v.([]any); isList {
		parts := make([]string, len(l))
		for i, x := range l {
			parts[i] = valueText(x)
		}
		return strings.Join(parts, ", ")
	}
	return valueText(v)
}

// Diff limits. A diff of texts over admDiffMaxLines lines each, or one
// that would need more than admDiffMaxHunks hunks (the diff@1 limit),
// shows as one deletion and one insertion.
const (
	admDiffMaxLines = 2000
	admDiffMaxHunks = 2000
	admDiffMaxBytes = 256 << 10
)

// admLineDiff is the line diff of a and b as diff@1 hunks: a longest
// common subsequence over lines, after the common head and tail are cut.
func admLineDiff(a, b string) []vocab.Hunk {
	if len(a) > admDiffMaxBytes {
		a = a[:admDiffMaxBytes]
	}
	if len(b) > admDiffMaxBytes {
		b = b[:admDiffMaxBytes]
	}
	x, y := admLines(a), admLines(b)
	var hunks []vocab.Hunk
	add := func(op, text string) {
		if text == "" {
			return
		}
		if n := len(hunks); n > 0 && hunks[n-1].Op == op {
			hunks[n-1].Text += text
			return
		}
		hunks = append(hunks, vocab.Hunk{Op: op, Text: text})
	}
	head := 0
	for head < len(x) && head < len(y) && x[head] == y[head] {
		head++
	}
	tail := 0
	for tail < len(x)-head && tail < len(y)-head && x[len(x)-1-tail] == y[len(y)-1-tail] {
		tail++
	}
	add(vocab.HunkOpEqual, strings.Join(x[:head], ""))
	mx, my := x[head:len(x)-tail], y[head:len(y)-tail]
	if len(mx) > admDiffMaxLines || len(my) > admDiffMaxLines {
		add(vocab.HunkOpDelete, strings.Join(mx, ""))
		add(vocab.HunkOpInsert, strings.Join(my, ""))
	} else {
		// lcs[i][j] is the LCS length of mx[i:] and my[j:].
		lcs := make([][]int32, len(mx)+1)
		for i := range lcs {
			lcs[i] = make([]int32, len(my)+1)
		}
		for i := len(mx) - 1; i >= 0; i-- {
			for j := len(my) - 1; j >= 0; j-- {
				if mx[i] == my[j] {
					lcs[i][j] = lcs[i+1][j+1] + 1
				} else {
					lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
				}
			}
		}
		i, j := 0, 0
		for i < len(mx) || j < len(my) {
			switch {
			case i < len(mx) && j < len(my) && mx[i] == my[j]:
				add(vocab.HunkOpEqual, mx[i])
				i, j = i+1, j+1
			case i < len(mx) && (j == len(my) || lcs[i+1][j] >= lcs[i][j+1]):
				add(vocab.HunkOpDelete, mx[i])
				i++
			default:
				add(vocab.HunkOpInsert, my[j])
				j++
			}
		}
	}
	add(vocab.HunkOpEqual, strings.Join(x[len(x)-tail:], ""))
	if len(hunks) > admDiffMaxHunks {
		return []vocab.Hunk{{Op: vocab.HunkOpDelete, Text: a}, {Op: vocab.HunkOpInsert, Text: b}}
	}
	if hunks == nil {
		hunks = []vocab.Hunk{}
	}
	return hunks
}

// admLines splits s into lines that keep their line break.
func admLines(s string) []string {
	if s == "" {
		return nil
	}
	out := strings.SplitAfter(s, "\n")
	if out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}
