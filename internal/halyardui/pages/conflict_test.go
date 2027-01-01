package pages

import (
	"net/http"
	"strings"
	"testing"

	halyard "github.com/sourcehaven-bv/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

func TestConflicts(t *testing.T) {
	f := newAdmFake(map[string]any{
		"GET /api/v1/_conflicts": map[string]any{"count": 1, "conflicts": []map[string]any{
			{"path": "tickets/TKT-1.md", "entity_type": "ticket", "entity_id": "TKT-1", "marker_count": 2}}},
		"GET /api/v1/_conflicts/tickets%2FTKT-1.md": map[string]any{"path": "tickets/TKT-1.md", "entity_type": "ticket",
			"property_diffs": []map[string]any{
				{"property": "title", "ours_value": "A", "theirs_value": "B"},
				{"property": "state", "ours_value": "open", "theirs_value": "open", "is_same": true}},
			"content_same": false, "content_ours": "x", "content_theirs": "y"},
		"POST /api/v1/_conflicts/resolve": map[string]any{"success": true},
	})
	b := admBuild(t, f, "/conflicts", "conflicts")
	var to string
	for _, a := range b.Page.Actions {
		if a.ID == "open:file:0" {
			to = a.To
		}
	}
	if to != "/conflicts/tickets/TKT-1.md" {
		t.Fatalf("open = %q", to)
	}
	b = admBuild(t, f, to, "conflict")
	o := admSubmit(t, b, &halyard.Submit{Action: "resolve", Subject: "conflict",
		Values: map[string]any{"prop:title": "theirs", "content": "manual", "manual": "z"}})
	if o.Outcome != halyard.Stored || o.Until != "/conflicts" {
		t.Fatalf("resolve = %+v", o)
	}
	body := f.posts()[0].body
	if !strings.Contains(body, `"title":"theirs"`) || !strings.Contains(body, `"content_choice":"manual"`) ||
		!strings.Contains(body, `"manual_content":"z"`) || strings.Contains(body, `"state"`) {

		t.Fatalf("resolve body %s", body)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "resolve", Subject: "conflict",
		Values: map[string]any{"prop:title": "mine", "content": "ours"}})
	if o.Outcome != halyard.Refused {
		t.Fatalf("bad choice = %+v", o)
	}
}

func TestConflictsEmpty(t *testing.T) {
	f := newAdmFake(map[string]any{"GET /api/v1/_conflicts": map[string]any{"count": 0, "conflicts": []any{}}})
	if b := admBuild(t, f, "/conflicts", ""); admBlock(b.Page, "empty") == nil {
		t.Fatal("no empty notice")
	}
}

func TestAnalyze(t *testing.T) {
	f := newAdmFake(map[string]any{"GET /api/v1/_analyze": map[string]any{
		"errors": 1, "warnings": 1, "byCheck": map[string]int{"Properties": 1, "Orphans": 1},
		"truncatedChecks": []string{"Orphans"},
		"issues": []map[string]any{
			{"entityId": "TKT-1", "entityType": "ticket", "message": "title is required", "severity": "error", "checkType": "Properties"},
			{"entityId": "TKT-2", "entityType": "ticket", "message": "orphan", "severity": "warning", "checkType": "Orphans"},
		}}})
	b := admBuild(t, f, "/analyze", "analyze")
	if !admHasAction(b.Page, "open:issue:0") || !admHasAction(b.Page, "refresh") || admBlock(b.Page, "ok:Cardinality") == nil {
		t.Fatalf("page %+v", b.Page)
	}
	if got := leadMarkdown(b.Page, "lead:summary"); got != "Validation checks across all entities and relations. 1 error, 1 warning." {
		t.Errorf("summary = %q", got)
	}
	if r, _, _ := decodeRec(admBlock(b.Page, "issue:0")); len(r.Fields) == 0 || r.Fields[0].Field != "entity" {
		t.Errorf("issue fields have no field keys: %+v", r.Fields)
	}
	for _, m := range b.Page.Markup {
		if m.ID == "g:Orphans" && m.Label != "Orphans (1+)" {
			t.Errorf("orphans label %q", m.Label)
		}
	}
}

func TestAudit(t *testing.T) {
	f := newAdmFake(map[string]any{
		"GET /api/v1/_audit": map[string]any{"next_before": 7, "records": []map[string]any{
			{"seq": 8, "record": map[string]any{"time": "2026-12-01T10:00:00Z", "op": "update",
				"subject":   map[string]any{"kind": "entity", "type": "ticket", "id": "TKT-1"},
				"principal": map[string]any{"user": "ann"}, "summary": "changed title"}},
			{"seq": 7, "record": map[string]any{"op": "link",
				"subject":   map[string]any{"relation_type": "blocks", "from_id": "TKT-1", "to_id": "TKT-2"},
				"principal": map[string]any{"tool": "mcp"}}},
		}},
		"GET /api/v1/_audit?before=7": map[string]any{"records": []any{}},
	})
	b := admBuild(t, f, "/audit", "audit")
	if !admHasAction(b.Page, "page:next") || !admHasAction(b.Page, "open:rec:8") || admHasAction(b.Page, "open:rec:7") {
		t.Fatalf("actions %+v", b.Page.Actions)
	}
	b = admBuild(t, f, "/audit?before=7", "")
	if admHasAction(b.Page, "page:next") || !admHasAction(b.Page, "page:newest") {
		t.Fatalf("last page actions %+v", b.Page.Actions)
	}
	f.answers["GET /api/v1/_audit"] = &source.APIError{Status: http.StatusForbidden}
	if b = admBuild(t, f, "/audit", "audit-forbidden"); admBlock(b.Page, "notice") == nil {
		t.Fatal("no notice without audit:read")
	}
}

func TestRemotes(t *testing.T) {
	f := newAdmFake(map[string]any{
		"GET /api/v1/_remotes": map[string]any{"data": []map[string]any{{"name": "crm", "url": "https://crm.example",
			"push": true, "conflict": "newest", "failures": 2, "linked": 4,
			"conflicts": map[string]any{"total": 3, "by_reason": map[string]int{"refused": 1, "both_changed": 2}}}}},
		"GET /api/v1/_remotes/crm/conflicts?page=1&per_page=25": map[string]any{"total": 2, "data": []map[string]any{
			{"local": "TKT-1", "type": "ticket", "field": "title", "reason": "both_changed", "remote_value": "B",
				"_actions": map[string]bool{"resolve_local": true, "resolve_remote": true}},
			{"local": "TKT-2", "type": "ticket", "reason": "uncertain",
				"_actions": map[string]bool{"resolve_local": true, "link": true}},
		}},
		"POST /api/v1/_remotes/crm/conflicts/_resolve": map[string]any{"changed": 1},
		"POST /api/v1/_remotes/crm/conflicts/_link":    &source.APIError{Status: http.StatusConflict, Code: "remote_busy"},
	})
	admBuild(t, f, "/remotes", "remotes")
	b := admBuild(t, f, "/remotes/crm", "remote-conflicts")
	if admHasAction(b.Page, "dismiss:entry:0") || !admHasAction(b.Page, "remote:entry:0") {
		t.Fatalf("actions %+v", b.Page.Actions)
	}
	o := admSubmit(t, b, &halyard.Submit{Action: "remote:entry:0", Subject: "entry:0"})
	if o.Outcome != halyard.Stored || !strings.Contains(f.posts()[0].body, `"take":"remote"`) {
		t.Fatalf("take remote = %+v %+v", o, f.posts())
	}
	// Keep local on an uncertain create sends the row again: confirm first.
	if a := actionByID(b.Page, "local:entry:1"); a == nil || a.Confirm == "" || len(inputsOf(b.Page, a)) != 0 {
		t.Fatalf("send again = %+v, want a confirm question", a)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "link:entry:1", Subject: "entry:1", Values: map[string]any{"address": "lead/9"}})
	if o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeConflict {
		t.Fatalf("busy link = %+v", o)
	}
	// An action of another row is unknown on this one.
	o = admSubmit(t, b, &halyard.Submit{Action: "link:entry:1", Subject: "entry:0", Values: map[string]any{"address": "x/1"}})
	if o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeUnknownAction {
		t.Fatalf("cross-row link = %+v", o)
	}
	f.answers["GET /api/v1/_remotes"] = &source.APIError{Status: http.StatusForbidden}
	if b = admBuild(t, f, "/remotes", ""); admBlock(b.Page, "notice") == nil {
		t.Fatal("no notice without remote:sync")
	}
}

func TestRemotesEmpty(t *testing.T) {
	f := newAdmFake(map[string]any{"GET /api/v1/_remotes": map[string]any{"data": []any{}}})
	b := admBuild(t, f, "/remotes", "")
	if admBlock(b.Page, "notice") == nil || admBlock(b.Page, "empty") != nil {
		t.Fatalf("expected a notice instead of a placeholder row: %+v", b.Page)
	}
}
