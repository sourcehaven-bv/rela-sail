package pages

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/client/shell"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// fakeRela serves one ticket and records the last read and patch.
type fakeRela struct {
	entity   *v1.Entity
	readErr  error
	patchErr error
	lastRead source.Read
	patches  []source.Patch
}

func (f *fakeRela) Schema(context.Context) (*v1.Schema, error) {
	return &v1.Schema{
		Entities: map[string]v1.EntityType{"ticket": {Plural: "tickets", Properties: map[string]v1.PropertyDef{
			"title": {Type: "string"}, "points": {Type: "integer"}, "secret": {Type: "string"},
			"state": {Type: "enum"}, "level": {Type: "level"}, "tags": {Type: "string", List: true},
			"done": {Type: "boolean"}, "due": {Type: "date"},
		}}},
		Types: map[string]v1.CustomType{"level": {Values: []string{"low", "high"}}},
	}, nil
}

func (f *fakeRela) Entity(_ context.Context, plural, id string, rd source.Read) (*v1.Entity, error) {
	f.lastRead = rd
	if f.readErr != nil {
		return nil, f.readErr
	}
	if plural != "tickets" || id != f.entity.ID {
		return nil, &source.APIError{Status: http.StatusNotFound}
	}
	return f.entity, nil
}

func (f *fakeRela) PatchEntity(_ context.Context, _, _ string, p source.Patch) (*v1.Entity, error) {
	f.patches = append(f.patches, p)
	if f.patchErr != nil {
		return nil, f.patchErr
	}
	return &v1.Entity{ID: f.entity.ID, Warnings: []v1.Warning{{Code: "w", Path: "/properties/title", Detail: "d"}}}, nil
}

func (f *fakeRela) Do(context.Context, string, string, any, any) error {
	return &source.APIError{Status: http.StatusNotFound}
}

func ticket(update bool) *v1.Entity {
	no := false
	return &v1.Entity{
		ID: "TKT-1", Type: "ticket", Title: "One",
		Properties: map[string]any{"title": "One", "points": 3, "secret": "s", "state": "open", "level": "low",
			"tags": []string{"a"}, "done": true, "due": "2026-01-01", "extra": "x"},
		Actions: map[string]bool{"update": update},
		EditState: v1.EditState{
			FieldAffordances: &map[string]v1.FieldAffordance{"secret": {Writable: &no}},
			Versions:         &v1.FieldVersions{Properties: map[string]string{"title": "v1", "points": "v2"}},
		},
	}
}

func TestParseTarget(t *testing.T) {
	tests := []struct {
		path  string
		segs  []string
		space string
		read  source.Read
	}{
		{path: "/entity/ticket/TKT-1", segs: []string{"entity", "ticket", "TKT-1"}},
		{path: "/entity/ticket/TKT%201?world=w&as_of=t", segs: []string{"entity", "ticket", "TKT 1"},
			read: source.Read{World: "w", AsOf: "t"}},
		{path: "/s/team/list/open/", segs: []string{"list", "open"}, space: "team"},
		{path: "/", segs: []string{}},
	}
	for _, tc := range tests {
		got, err := ParseTarget(tc.path)
		if err != nil || len(got.Segs) != len(tc.segs) || !slices.Equal(got.Segs, tc.segs) && len(tc.segs) > 0 ||
			got.Space != tc.space || got.Read != tc.read {

			t.Errorf("ParseTarget(%q) = %+v %v, want segs %v space %q read %+v", tc.path, got, err, tc.segs, tc.space, tc.read)
		}
	}
	for _, path := range []string{"", "relative", "//host/x", "/a/../b", "/a/./b", "/a//b", "/a/%00", "/a/%2Fb",
		"/a/%zz", "/a#frag", "/" + strings.Repeat("a", maxPathBytes)} {
		if got, err := ParseTarget(path); !errors.Is(err, server.ErrNotFound) {
			t.Errorf("ParseTarget(%q) = %+v %v, want ErrNotFound", path, got, err)
		}
	}
}

func TestMatchPattern(t *testing.T) {
	tests := []struct {
		pattern string
		segs    []string
		args    map[string]string
	}{
		{"entity/{type}/{id}", []string{"entity", "ticket", "TKT-1"}, map[string]string{"type": "ticket", "id": "TKT-1"}},
		{"entity/{type}/{id}", []string{"entity", "ticket"}, nil},
		{"entity/{type}/{id}", []string{"entity", "ticket", "a", "b"}, nil},
		{"p/{id}/...", []string{"p", "x", "a", "b"}, map[string]string{"id": "x", "...": "a/b"}},
		{"p/{id}/...", []string{"p", "x"}, nil},
		{"search", []string{"list"}, nil},
	}
	for _, tc := range tests {
		args, ok := matchPattern(tc.pattern, tc.segs)
		if ok != (tc.args != nil) || (ok && !mapsEqual(args, tc.args)) {
			t.Errorf("matchPattern(%q, %v) = %v %t, want %v", tc.pattern, tc.segs, args, ok, tc.args)
		}
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestReadError(t *testing.T) {
	other := errors.New("transport")
	tests := []struct {
		err  error
		want error
	}{
		{&source.APIError{Status: http.StatusNotFound}, server.ErrNotFound},
		{&source.APIError{Status: http.StatusBadRequest}, server.ErrNotFound},
		{&source.APIError{Status: http.StatusGone}, server.ErrNotFound},
		{&source.APIError{Status: http.StatusForbidden}, server.ErrForbidden},
		{&source.APIError{Status: http.StatusUnauthorized}, nil},
		{other, other},
	}
	for _, tc := range tests {
		got := ReadError(tc.err)
		if tc.want == nil {
			if errors.Is(got, server.ErrNotFound) || errors.Is(got, server.ErrForbidden) {
				t.Errorf("ReadError(%v) = %v, want an internal error", tc.err, got)
			}
			continue
		}
		if !errors.Is(got, tc.want) {
			t.Errorf("ReadError(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestWriteOutcome(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		codes []string
		paths []string
	}{
		{"stale", &source.APIError{Status: http.StatusPreconditionFailed, Conflicts: &v1.FieldConflicts{
			Properties: map[string]v1.Conflict{"b": {}, "a": {}}}},
			[]string{halyard.CodeStale, halyard.CodeStale}, []string{"/fields/a", "/fields/b"}},
		{"stale without fields", &source.APIError{Status: http.StatusPreconditionFailed},
			[]string{halyard.CodeStale}, []string{""}},
		{"forbidden", &source.APIError{Status: http.StatusForbidden, Title: "Needs x"},
			[]string{halyard.CodeForbidden}, []string{""}},
		{"not found", &source.APIError{Status: http.StatusNotFound}, []string{halyard.CodeNotFound}, []string{""}},
		{"conflict", &source.APIError{Status: http.StatusConflict}, []string{halyard.CodeConflict}, []string{""}},
		{"invalid", &source.APIError{Status: http.StatusUnprocessableEntity, Errors: []v1.FieldError{
			{Source: v1.ErrorSource{Pointer: "/properties/points"}, Message: "not a number"},
			{Source: v1.ErrorSource{Pointer: "/content"}, Detail: "too long"}}},
			[]string{halyard.CodeInvalid, halyard.CodeInvalid}, []string{"/fields/points", "/content"}},
		{"invalid without fields", &source.APIError{Status: http.StatusBadRequest},
			[]string{halyard.CodeInvalid}, []string{""}},
		{"edge refused", &source.APIError{Status: http.StatusUnauthorized}, nil, nil},
		{"transport", errors.New("down"), nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := WriteOutcome(LangEN, "entity", tc.err)
			if tc.codes == nil {
				if err == nil {
					t.Fatalf("WriteOutcome = %+v, want an error", out)
				}
				return
			}
			if err != nil || out.Outcome != halyard.Refused || len(out.Refused) != len(tc.codes) {
				t.Fatalf("WriteOutcome = %+v %v", out, err)
			}
			for i, p := range out.Refused {
				if p.Code != tc.codes[i] || p.Path != tc.paths[i] || p.Subject != "entity" || p.Detail == "" {
					t.Errorf("problem %d = %+v, want %s at %q", i, p, tc.codes[i], tc.paths[i])
				}
			}
		})
	}
}

func TestSubmit_PageWithoutHandler(t *testing.T) {
	page := stubPage(LangEN, "x", "list")
	page.Actions = []halyard.Action{{ID: "go", Kind: halyard.KindSubmit}}
	out, err := Submit(context.Background(), Built{Page: page}, &halyard.Submit{Action: "go"})
	if err != nil || out.Refused[0].Code != halyard.CodeUnknownAction {
		t.Fatalf("Submit on a page without Submit = %+v %v", out, err)
	}
	if _, err := NewWith(nil, nil); err == nil {
		t.Error("NewWith(nil) = nil error")
	}
}

func TestShellAndStubs(t *testing.T) {
	if s := Shell(context.Background(), nil); s.Title != "rela" || len(s.Nav) != 0 {
		t.Errorf("Shell(context.Background(), nil) = %+v", s)
	}
	cfg := &v1.Config{App: v1.AppConfig{Name: "Acme"}, Lists: map[string]v1.List{"b": {}, "a": {}}}
	cfg.Lists["b"] = beeList()
	s := Shell(context.Background(), cfg)
	var paths []string
	for _, n := range s.Nav {
		paths = append(paths, n.Label+"="+n.Path)
	}
	if s.Title != "Acme" || !slices.Equal(paths, []string{"Dashboard=/dashboard", "a=/list/a", "Bees=/list/b", "Search=/search", "Analysis=/analyze"}) {
		t.Errorf("Shell = %q %v", s.Title, paths)
	}
	r := &fakeRela{entity: ticket(true)}
	router, _ := New(r)
	// The list page reads the schema; nav_test.go covers it.
	for path, want := range map[string]string{"/search": "Search"} {
		tg, _ := ParseTarget(path)
		b, err := router.Build(context.Background(), cfg, tg)
		if err != nil || b.Page.Title != want {
			t.Errorf("Build(%s) = %+v %v, want title %q", path, b.Page, err, want)
		}
	}
	tg, _ := ParseTarget("/list/b")
	if _, err := router.Build(context.Background(), nil, tg); !errors.Is(err, server.ErrNotFound) {
		t.Errorf("Build without config = %v, want ErrNotFound", err)
	}
}

func TestValueText(t *testing.T) {
	for in, want := range map[any]string{nil: "", "s": "s", 3: "3", true: "true"} {
		if got := valueText(in); got != want {
			t.Errorf("valueText(%v) = %q, want %q", in, got, want)
		}
	}
}

func beeList() v1.List {
	var l v1.List
	l.Title = "Bees"
	return l
}

func TestShellInFirstSpace(t *testing.T) {
	cfg := &v1.Config{Spaces: []uiconf.Space{{ID: "projecten"}, {ID: "other"}}}
	s := Shell(context.Background(), cfg)
	if s.Home != "/s/projecten/dashboard" || s.Nav[0].Path != "/s/projecten/dashboard" {
		t.Errorf("Shell home %q nav %+v, want under /s/projecten/", s.Home, s.Nav)
	}
}

// The shell names the language of the interface (core 10): the project's
// language, else the request's, limited to the offered languages. rela
// has no time zone setting.
func TestShellLang(t *testing.T) {
	cases := []struct {
		cfg    *v1.Config
		accept string
		want   string
	}{
		{nil, "", "en"},
		{&v1.Config{}, "nl-NL,nl;q=0.9", "nl"},
		{&v1.Config{App: v1.AppConfig{Language: "nl"}}, "en", "nl"},
		{&v1.Config{App: v1.AppConfig{Languages: []string{"en"}}}, "nl", "en"},
		{&v1.Config{App: v1.AppConfig{Languages: []string{"nl"}}}, "en-US,en;q=0.9", "nl"},
		{&v1.Config{App: v1.AppConfig{Language: "nl-BE", Languages: []string{"en", "nl"}}}, "en", "nl"},
	}
	for _, c := range cases {
		s := Shell(WithAcceptLanguage(context.Background(), c.accept), c.cfg)
		if s.Lang != c.want || s.TimeZone != "" {
			t.Errorf("Shell(%+v, %q) lang %q zone %q, want %q and none", c.cfg, c.accept, s.Lang, s.TimeZone, c.want)
		}
	}
	// app.time_zone is the shell's time zone (core 10).
	cfg := &v1.Config{App: v1.AppConfig{Language: "nl", TimeZone: "Europe/Amsterdam"}}
	if s := Shell(WithAcceptLanguage(context.Background(), "en"), cfg); s.Lang != "nl" || s.TimeZone != "Europe/Amsterdam" {
		t.Errorf("Shell with a time zone = lang %q zone %q", s.Lang, s.TimeZone)
	}
}

// The shell carries navigation keys (core 10.4): the SPA's g-sequence
// letters on Dashboard, Search, Analysis and Inbox, and 1 to 9 on the
// first space's top-level destinations in sidebar order. Groups, actions
// and the default dashboard get no digit.
func TestShellNavKeys(t *testing.T) {
	cfg := &v1.Config{
		Lists:    map[string]v1.List{"mijn_taken": {}, "other": {}},
		Gantts:   map[string]uiconf.Gantt{"portfolio": {}},
		Channels: map[string]uiconf.ChannelPresentation{"c": {}},
		Spaces: []uiconf.Space{{ID: "projecten", Navigation: []uiconf.NavigationEntry{
			{Label: "Overzicht", Dashboard: uiconf.DefaultDashboard},
			{Label: "Mijn taken", List: "mijn_taken"},
			{Label: "Run", Action: "x"},
			{Label: "Tijdlijn", Gantt: "portfolio"},
			{Label: "Missing", List: "gone"},
		}}},
	}
	s := Shell(context.Background(), cfg)
	keys := map[string]string{}
	for _, n := range s.Nav {
		if n.Key != "" {
			keys[n.Path] = n.Key
		}
	}
	want := map[string]string{
		"/s/projecten/dashboard":       "d",
		"/s/projecten/search":          "s",
		"/s/projecten/analyze":         "a",
		"/s/projecten/inbox":           "i",
		"/s/projecten/list/mijn_taken": "1",
		"/s/projecten/gantt/portfolio": "2",
	}
	if !maps.Equal(keys, want) {
		t.Errorf("nav keys = %v, want %v", keys, want)
	}
	if got := shell.NavKeys(s); len(got) != len(want) {
		t.Errorf("usable keys = %v, want %d unique valid keys", got, len(want))
	}
}

func TestEntityPathKeepsSpace(t *testing.T) {
	cfg := &v1.Config{Pages: map[string]uiconf.Page{"initiatief": {PageHeader: uiconf.PageHeader{EntityType: "initiative"}}}}
	in := Input{Config: cfg, Target: Target{Space: "projecten"}}
	for _, c := range []struct{ typ, want string }{
		{"task", "/s/projecten/entity/task/TASK-1"},
		{"initiative", "/s/projecten/p/initiatief/TASK-1"},
	} {
		if got := EntityPath(in, c.typ, "TASK-1"); got != c.want {
			t.Errorf("EntityPath(%s) = %q, want %q", c.typ, got, c.want)
		}
	}
	if got := JobPath("projecten", "j1"); got != "/s/projecten/job/j1" {
		t.Errorf("JobPath = %q", got)
	}
}
