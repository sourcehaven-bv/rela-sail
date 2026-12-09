package pages

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
)

// analyzeResult mirrors rela's APIAnalysisResult. The counts are rela's:
// the page shows them as sent and computes none.
type analyzeResult struct {
	Errors   int            `json:"errors"`
	Warnings int            `json:"warnings"`
	ByCheck  map[string]int `json:"byCheck"`
	Issues   []struct {
		EntityID    string   `json:"entityId"`
		Face        string   `json:"face"`
		EntityType  string   `json:"entityType"`
		Title       string   `json:"title"`
		Message     string   `json:"message"`
		RuleMessage string   `json:"ruleMessage"`
		Severity    string   `json:"severity"`
		CheckType   string   `json:"checkType"`
		Detail      []string `json:"detail"`
	} `json:"issues"`
	TruncatedChecks []string `json:"truncatedChecks"`
}

// analyzeChecks are the checks in the order rela runs them, with the
// SPA's labels and descriptions.
var analyzeChecks = [][3]string{
	{"Properties", "Properties", "Property validation errors (required fields, invalid values, ID patterns)"},
	{"Cardinality", "Cardinality", "Relation cardinality constraint violations"},
	{"Validations", "Validations", "Custom validation rules defined in the metamodel"},
	{"Orphans", "Orphans", "Entities with no incoming or outgoing relations"},
	{"Duplicates", "Duplicates", "Entities with identical titles"},
	{"ID Gaps", "ID Gaps", "Missing numbers in auto-generated ID sequences"},
}

// buildAnalyze is the analysis page: one group per check with rela's
// count, its description and its issues. It is read-only and, as in the
// SPA, not live: Refresh runs the analysis again.
func buildAnalyze(ctx context.Context, in Input) (Built, error) {
	var res analyzeResult
	if err := admGet(ctx, in, "_analyze", nil, &res); err != nil {
		return Built{}, ReadError(err)
	}
	cols := []vocab.Column{admCol("entity", T(ctx, "Entity")), admCol("type", T(ctx, "Type")),
		admCol("message", T(ctx, "Message")), admCol("severity", T(ctx, "Severity"))}
	p := admTablePage(T(ctx, "Analysis"), cols...)
	p.Actions = append(p.Actions, admNav("refresh", T(ctx, "Refresh"), "/analyze"))
	var summary []string
	if res.Errors > 0 {
		summary = append(summary, admCount(res.Errors, T(ctx, "1 error"), Tf(ctx, "%d errors", res.Errors)))
	}
	if res.Warnings > 0 {
		summary = append(summary, admCount(res.Warnings, T(ctx, "1 warning"), Tf(ctx, "%d warnings", res.Warnings)))
	}
	text := T(ctx, "Validation checks across all entities and relations.")
	if len(summary) > 0 {
		text += " " + strings.Join(summary, ", ") + "."
	}
	// The summary is the table's view text: a table draws no entry text.
	p.Props = vocab.TableV1{Columns: cols}.Encode()
	for _, c := range analyzeChecks {
		key := c[0]
		n := res.ByCheck[key]
		truncated := slices.Contains(res.TruncatedChecks, key)
		first := len(p.Blocks)
		// The check names and descriptions have Dutch entries; see nl.
		desc := T(ctx, c[2])
		if truncated {
			desc += " " + Tf(ctx, "Showing the first %d issues: this check found more. Fix these and re-run to see the rest.", n)
		}
		p.Blocks = append(p.Blocks, noteBlock("desc:"+key, desc))
		rows := 0
		worst := vocab.ToneWarning
		for i, is := range res.Issues {
			if is.CheckType != key {
				continue
			}
			rows++
			tone, sev := vocab.ToneWarning, T(ctx, "WARNING")
			if is.Severity == "error" {
				tone, sev = vocab.ToneDanger, T(ctx, "ERROR")
				worst = vocab.ToneDanger
			}
			id := "issue:" + strconv.Itoa(i)
			addr := is.EntityID
			if is.Face != "" {
				addr += "@" + is.Face
			}
			label := admOr(is.Title, admOr(addr, is.Message))
			msg := is.Message
			if is.RuleMessage != "" {
				msg += " " + is.RuleMessage
			}
			p.Blocks = append(p.Blocks, admRow(id, label, rec{Key: addr, Tone: tone,
				Text: strings.Join(is.Detail, "\n"), Fields: []baseline.Field{
					admField("entity", admOr(is.Title, addr)), admField("type", is.EntityType),
					admField("message", msg), admField("severity", sev),
				}}))
			if is.EntityID != "" && is.EntityType != "" {
				p.Actions = append(p.Actions, admOpen("open:"+id, Tf(ctx, "Open %s", label), id, admEntityPath(is.EntityType, addr)))
			}
		}
		if rows == 0 && n == 0 {
			p.Blocks = append(p.Blocks, admRow("ok:"+key, T(ctx, "No issues"), rec{Tone: vocab.ToneSuccess,
				Fields: []baseline.Field{admField("message", T(ctx, "No issues"))}}))
		}
		count := strconv.Itoa(n)
		if truncated {
			count += "+"
		}
		tone := vocab.ToneSuccess
		if n > 0 {
			tone = worst
		}
		admGroup(p, first, "g:"+key, vocab.TypeGroupV1, T(ctx, c[1])+" ("+count+")",
			vocab.GroupV1{Count: int64(n)}.Encode(), toneDecor(tone)...)
	}
	leadText(p, "lead:summary", T(ctx, "Summary"), text)
	return Built{Page: p}, nil
}

// admCount is one when n is 1, else many.
func admCount(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
