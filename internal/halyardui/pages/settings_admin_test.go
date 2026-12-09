package pages

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/domain/page"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"
	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// admCall is one request the fake answered.
type admCall struct {
	method, path string
	body         string
}

// admFake is rela's API as canned answers by "METHOD path" (path with its
// query). A missing answer is 404; an answer of type error is returned.
type admFake struct {
	fakeRela
	answers map[string]any
	calls   []admCall
}

func newAdmFake(answers map[string]any) *admFake {
	return &admFake{fakeRela: fakeRela{entity: ticket(true)}, answers: answers}
}

func (f *admFake) Do(_ context.Context, method, path string, in, out any) error {
	b, _ := json.Marshal(in)
	f.calls = append(f.calls, admCall{method: method, path: path, body: string(b)})
	a, ok := f.answers[method+" "+path]
	if !ok {
		return &source.APIError{Status: http.StatusNotFound}
	}
	if err, isErr := a.(error); isErr {
		return err
	}
	if out == nil {
		return nil
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (f *admFake) posts() []admCall {
	var out []admCall
	for _, c := range f.calls {
		if c.method != http.MethodGet {
			out = append(out, c)
		}
	}
	return out
}

// admBuild builds path through the full route table and checks the page
// is valid and has its lens's shape. It saves the page as a sample when
// HALYARD_SAMPLES names a directory.
func admBuild(t *testing.T, be Backend, path, sample string) Built {
	t.Helper()
	r, err := New(be)
	if err != nil {
		t.Fatal(err)
	}
	tg, err := ParseTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	built, err := r.Build(context.Background(), &v1.Config{}, tg)
	if err != nil {
		t.Fatalf("build %s: %v", path, err)
	}
	p := built.Page
	p.Halyard, p.Path, p.Position = halyard.Version, path, "p1"
	if err := page.Validate(p); err != nil {
		t.Fatalf("%s: invalid page: %v", path, err)
	}
	if ok, code := vocab.CheckLens(p); !ok {
		t.Fatalf("%s: lens shape %s", path, code)
	}
	if dir := os.Getenv("HALYARD_SAMPLES"); dir != "" && sample != "" {
		b, _ := json.MarshalIndent(p, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, sample+".json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return built
}

func admSubmit(t *testing.T, b Built, s *halyard.Submit) *halyard.Outcome {
	t.Helper()
	s.Path, s.Position = b.Page.Path, b.Page.Position
	o, err := submitBuilt(context.Background(), b, s)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func admHasAction(p *halyard.Page, id string) bool {
	for _, a := range p.Actions {
		if a.ID == id {
			return true
		}
	}
	return false
}

func admBlock(p *halyard.Page, id string) *halyard.Block {
	for i := range p.Blocks {
		if p.Blocks[i].ID == id {
			return &p.Blocks[i]
		}
	}
	return nil
}

func TestSettingsNeedsLook(t *testing.T) {
	r, _ := New(newAdmFake(nil))
	tg, _ := ParseTarget("/settings")
	if _, err := r.Build(context.Background(), &v1.Config{}, tg); err == nil {
		t.Fatal("settings without a Look built, want not found")
	}
}

// fakeLook records the saves and answers PermitsEdit with edit.
type fakeLook struct {
	edit     bool
	ud       *uiconf.UserDefaults
	palette  *uiconf.PaletteConfig
	logo     bool
	saved    *uiconf.UserDefaults
	savedPal *uiconf.PaletteConfig
	deleted  bool
}

func (l *fakeLook) look() (uihost.AppearanceReads, uihost.AppearanceWrites) {
	forbid := func() error {
		if !l.edit {
			return uihost.ErrSettingsEditForbidden
		}
		return nil
	}
	return uihost.AppearanceReads{
			UserDefaults: func() *uiconf.UserDefaults { return l.ud },
			UserPalette:  func() *uiconf.PaletteConfig { return l.palette },
			LogoURL: func() *string {
				if !l.logo {
					return nil
				}
				s := "/logo.png"
				return &s
			},
		}, uihost.AppearanceWrites{
			PermitsEdit: func(context.Context) bool { return l.edit },
			SaveDefaults: func(_ context.Context, ud *uiconf.UserDefaults) error {
				if err := forbid(); err != nil {
					return err
				}
				l.saved = ud
				return nil
			},
			SavePalette: func(_ context.Context, p *uiconf.PaletteConfig) error {
				if err := forbid(); err != nil {
					return err
				}
				l.savedPal = p
				return nil
			},
			DeleteLogo: func(context.Context) error {
				if err := forbid(); err != nil {
					return err
				}
				l.deleted = true
				return nil
			},
		}
}

func TestSettingsEdit(t *testing.T) {
	l := &fakeLook{edit: true, logo: true, ud: &uiconf.UserDefaults{Defaults: map[string]string{"state": "open"}}}
	reads, writes := l.look()
	be := WithLook(newAdmFake(nil), reads, writes)
	b := admBuild(t, be, "/settings", "settings")
	for _, id := range []string{"set:prop", "set:rel", "add:over", "palette", "palette:reset", "logo:remove", "remove:prop:state"} {
		if !admHasAction(b.Page, id) {
			t.Errorf("no action %s", id)
		}
	}
	for _, in := range inputsOf(b.Page, viewAction(b.Page, "palette")) {
		if in.Name != "split" && in.Type != vocab.InputColor {
			t.Errorf("palette input %s type = %q, want %q", in.Name, in.Type, vocab.InputColor)
		}
	}
	o := admSubmit(t, b, &halyard.Submit{Action: "set:prop", Subject: "p:props",
		Values: map[string]any{"property": "title", "value": "x"}})
	if o.Outcome != halyard.Stored || l.saved.Defaults["title"] != "x" || l.saved.Defaults["state"] != "open" {
		t.Fatalf("set:prop = %+v, saved %+v", o, l.saved)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "remove:prop:state", Subject: "prop:state"})
	if o.Outcome != halyard.Stored || len(l.saved.Defaults) != 0 {
		t.Fatalf("remove = %+v, saved %+v", o, l.saved)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "palette", Subject: "p:palette",
		Values: map[string]any{"split": true, "light:accent": "#123456", "dark:accent": "#654321"}})
	if o.Outcome != halyard.Stored || l.savedPal.Accent != "#123456" || l.savedPal.Dark.Explicit == nil ||
		l.savedPal.Dark.Explicit.Accent != "#654321" {

		t.Fatalf("palette = %+v, saved %+v", o, l.savedPal)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "palette", Subject: "p:palette",
		Values: map[string]any{"split": false, "light:accent": "#123456"}})
	if o.Outcome != halyard.Stored || !l.savedPal.Dark.Disabled {
		t.Fatalf("palette single = %+v, saved %+v", o, l.savedPal.Dark)
	}
	o = admSubmit(t, b, &halyard.Submit{Action: "logo:remove", Subject: "p:logo"})
	if o.Outcome != halyard.Stored || !l.deleted {
		t.Fatalf("logo:remove = %+v", o)
	}
	// The permission is withdrawn after the page was built: the save refuses.
	l.edit = false
	o = admSubmit(t, b, &halyard.Submit{Action: "set:prop", Subject: "p:props",
		Values: map[string]any{"property": "title", "value": "y"}})
	if o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeForbidden {
		t.Fatalf("forbidden save = %+v", o)
	}
}

func TestSettingsWithoutEdit(t *testing.T) {
	l := &fakeLook{ud: &uiconf.UserDefaults{Defaults: map[string]string{"state": "open"}}}
	reads, writes := l.look()
	b := admBuild(t, WithLook(newAdmFake(nil), reads, writes), "/settings", "settings-readonly")
	if len(b.Page.Actions) != 0 || admBlock(b.Page, "prop:state") != nil {
		t.Fatalf("read-only settings show %+v", b.Page)
	}
	o := admSubmit(t, b, &halyard.Submit{Action: "set:prop", Subject: "p:props",
		Values: map[string]any{"property": "title"}})
	if o.Outcome != halyard.Refused || o.Refused[0].Code != halyard.CodeUnknownAction {
		t.Fatalf("submit without the action = %+v", o)
	}
}

func TestAdmPaging(t *testing.T) {
	p := &halyard.Page{}
	admPaging(LangEN, p, "/flows/runs", url.Values{"flow": {"a b"}}, 2, 60)
	if len(p.Actions) != 2 || p.Actions[0].To != "/flows/runs?flow=a+b" ||
		p.Actions[1].To != "/flows/runs?flow=a+b&page=3" {

		t.Fatalf("paging = %+v", p.Actions)
	}
}

func TestAdmInstant(t *testing.T) {
	if got := admInstant("2026-12-03T10:05:00+01:00"); got != "2026-12-03 09:05 UTC" {
		t.Fatal(got)
	}
	if got := admInstant("soon"); !strings.Contains(got, "soon") {
		t.Fatal(got)
	}
}

func TestAdmInstantField(t *testing.T) {
	f := admInstantField("at", "2026-12-03T10:05:00+01:00", "Never")
	if f.Value != "2026-12-03 09:05 UTC" || f.Kind != baseline.FieldKindInstant || f.Raw != "2026-12-03T09:05:00Z" {
		t.Errorf("instant = %+v", f)
	}
	if f := admInstantField("at", "", "Never"); f.Value != "Never" || f.Kind != "" || f.Raw != "" {
		t.Errorf("empty = %+v", f)
	}
	if f := admInstantField("at", "soon", ""); f.Value != "soon" || f.Kind != "" {
		t.Errorf("text = %+v", f)
	}
}
