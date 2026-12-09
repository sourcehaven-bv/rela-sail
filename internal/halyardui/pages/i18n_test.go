package pages

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

func TestResolveLang(t *testing.T) {
	cfg := func(lang string, langs ...string) *v1.Config {
		c := &v1.Config{}
		c.App.Language, c.App.Languages = lang, langs
		return c
	}
	for _, tc := range []struct {
		name   string
		cfg    *v1.Config
		accept string
		want   Lang
	}{
		{"no config, no header", nil, "", LangEN},
		{"browser Dutch", nil, "nl-NL,nl;q=0.9,en;q=0.8", LangNL},
		{"project wins over browser", cfg("nl-BE"), "en-US", LangNL},
		{"browser outside the offered list", cfg("", "en"), "nl", LangEN},
		{"first offered as fallback", cfg("", "nl", "en"), "fr", LangNL},
		{"unsupported browser language", nil, "fr", LangEN},
	} {
		if got := ResolveLang(tc.cfg, tc.accept); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

// TestMessagesHaveDutch checks that every literal passed to T or Tf has a
// Dutch entry, so no English text slips into a Dutch page.
func TestMessagesHaveDutch(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`\bTf?\([\w.]+, ("(?:[^"\\]|\\.)*")`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			s, err := strconv.Unquote(m[1])
			if err != nil {
				t.Fatalf("%s: %s: %v", f, m[1], err)
			}
			if _, ok := nl[s]; !ok {
				t.Errorf("%s: no Dutch text for %q", f, s)
			}
		}
	}
}

// TestListInDutch builds a list for a Dutch project: the mapper's own text
// is Dutch, the operator's labels are kept.
func TestListInDutch(t *testing.T) {
	old := viewNow
	viewNow = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }
	defer func() { viewNow = old }()
	cfg := groupedCfg(map[string]any{"property": "due", "buckets": "relative", "labels": map[string]string{"today": "Op de dag"}})
	cfg.App.Language = "nl"
	row := func(id, due string) v1.Entity {
		e := ticketRow(id, "open", false)
		if due != "" {
			e.Properties["due"] = due
		}
		return e
	}
	rest := "/api/v1/tickets?include=%2A&list_id=t&per_page=100&sort=due%2Ctitle"
	api := &fakeAPI{schema: groupSchema(), gets: map[string]any{rest: v1.ListResponse{Data: []v1.Entity{
		row("A", "2026-12-01"), row("B", "2026-12-05"), row("N", ""),
	}}}}
	p := build(t, api, cfg, "/list/t").Page
	var got []string
	for _, m := range contentMarkup(p) {
		got = append(got, m.Label)
	}
	if want := "Te laat Op de dag Geen datum"; strings.Join(got, " ") != want {
		t.Errorf("groups = %v, want %s", got, want)
	}
	if a := act(p, "open"); a == nil || a.Label != "Openen" {
		t.Errorf("open action = %+v", a)
	}
	if a := act(p, "filter"); a == nil || a.Label != "Filteren" || !strings.HasPrefix(inputsOf(p, a)[0].Label, "Zoeken in ") {
		t.Errorf("filter action = %+v", a)
	}
	for _, a := range p.Actions {
		if strings.HasPrefix(a.ID, "new:") && a.Label != "Toevoegen" {
			t.Errorf("group add = %q", a.Label)
		}
	}

	empty := &fakeAPI{schema: groupSchema(), gets: map[string]any{rest: v1.ListResponse{}}}
	ep := build(t, empty, cfg, "/list/t").Page
	b, _ := json.Marshal(ep)
	if txt := string(b); !strings.Contains(txt, "Geen ") || !strings.Contains(txt, " gevonden.") || strings.Contains(txt, " match.") {
		t.Errorf("empty list = %s", txt)
	}
}
