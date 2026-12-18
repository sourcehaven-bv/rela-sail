package halyardui

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/action"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/domain/frame"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// staticProvider serves one page through finish, as the provider does.
type staticProvider struct{ page func() *halyard.Page }

func (staticProvider) Shell(context.Context) (*halyard.Shell, error) {
	return &halyard.Shell{Halyard: halyard.Version, Title: "t", Home: "/x"}, nil
}

func (s staticProvider) Page(_ context.Context, path string, caps manifest.Caps) (*halyard.Page, error) {
	p := s.page()
	return p, finish(p, path, caps)
}

func (staticProvider) Submit(context.Context, *halyard.Submit, manifest.Caps) (*halyard.Outcome, error) {
	return nil, server.ErrNotFound
}

// served returns page as the binding sends it to a client with caps: the
// provider's restrict, then core's type fallback with the components
// manifest, then core's caps fallback.
func served(t *testing.T, page func() *halyard.Page, caps string) *halyard.Page {
	t.Helper()
	h, err := server.Handler(staticProvider{page}, serverOptions(nil, time.Minute, slog.Default(), nil))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page?path=/x&caps="+url.QueryEscape(caps), http.NoBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("page = %d %s", rec.Code, rec.Body)
	}
	var p halyard.Page
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

// The composed fallback: a client with only the baseline gets entry@1,
// section@1 and related@1 with the same ids, classes and tokens, no lens
// and no decorations outside its caps; selectors name the fallback type.
// A client with every type gets the page as built.
func TestFallback_Composed(t *testing.T) {
	page := func() *halyard.Page {
		p := &halyard.Page{
			Lens: vocab.TypeBoardV1, Props: halyard.Props{"layout": "columns"},
			Blocks: []halyard.Block{
				{ID: "a", Type: vocab.TypeRecordV1, Label: "A", Props: vocab.RecordV1{Key: "T-1"}.Encode(), Class: "c", V: map[string]string{"x": "1"},
					Decor: []halyard.Decoration{{Name: vocab.TypeShadeV1}}},
				{ID: "b", Type: vocab.TypeRecordV1, Label: "B", Props: vocab.RecordV1{}.Encode()},
			},
			Markup: []halyard.Markup{{ID: "m", Kind: vocab.TypeGroupV1, Label: "Open", Start: "a", End: "b"},
				{ID: "f:note", Kind: baseline.TypeFormV1, Label: "Note", Start: "note:text", End: "note:file"},
				{ID: "f:attach", Kind: baseline.TypeFormV1, Label: "Attach", Start: "attach:file", End: "attach:file"}},
			Links: []halyard.Link{{ID: "l", Kind: vocab.TypeDependsV1, From: "a", To: "b"}},
			Actions: []halyard.Action{
				{Kind: halyard.KindOpen, ID: "go", Label: "Go", To: "/x/{id}", Scope: halyard.Scope{Level: halyard.LevelBlock,
					Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}}},
				{Kind: halyard.KindSubmit, ID: "note", Label: "Note", Form: "f:note", Scope: halyard.Scope{Level: halyard.LevelMarkup,
					Target: &halyard.Target{ID: "f:note"}}},
				{Kind: halyard.KindSubmit, ID: "attach", Label: "Attach", Form: "f:attach", Scope: halyard.Scope{Level: halyard.LevelMarkup,
					Target: &halyard.Target{ID: "f:attach"}}},
			},
		}
		input := func(id string, in baseline.InputV1) halyard.Block {
			return halyard.Block{ID: id, Type: baseline.TypeInputV1, Label: in.Name, Props: in.Encode()}
		}
		p.Blocks = append(p.Blocks,
			input("note:text", baseline.InputV1{Name: "text", Input: "text"}),
			input("note:file", baseline.InputV1{Name: "file", Input: action.InputFile}),
			input("attach:file", baseline.InputV1{Name: "file", Input: action.InputFile, Required: true}))
		return p
	}
	p := served(t, page, "")
	if sel := p.Actions[0].Scope.Target.Selector; sel["type"] != baseline.TypeEntryV1 || sel["unmatched"] != "" {
		t.Errorf("selector = %v, want entry@1", sel)
	}
	if len(p.Actions) != 2 || p.Actions[1].ID != "note" {
		t.Errorf("actions = %+v, want note, and no attach", p.Actions)
	}
	if slices.ContainsFunc(p.Blocks, func(b halyard.Block) bool { return b.ID == "note:file" }) ||
		p.Markup[1].Start != "note:text" || p.Markup[1].End != "note:text" {

		t.Errorf("note form = %+v, want it without its optional file input", p.Markup[1])
	}
	a := p.Blocks[0]
	if p.Lens != "" || p.Props != nil || a.Type != baseline.TypeEntryV1 || a.Label != "A" || a.Class != "c" || a.V["x"] != "1" ||
		len(a.Decor) != 0 || p.Markup[0].Kind != baseline.TypeSectionV1 || p.Markup[0].Label != "Open" ||
		p.Links[0].Kind != baseline.TypeRelatedV1 || p.Links[0].Label != "depends" {

		t.Fatalf("served to the baseline = %+v", p)
	}
	all := strings.Join([]string{vocab.TypeBoardV1, vocab.TypeRecordV1, vocab.TypeGroupV1, vocab.TypeDependsV1,
		vocab.TypeShadeV1, halyard.UploadCap}, ",")
	p = served(t, page, all)
	if p.Lens != vocab.TypeBoardV1 || p.Blocks[0].Type != vocab.TypeRecordV1 || len(p.Blocks[0].Decor) != 1 ||
		p.Markup[0].Kind != vocab.TypeGroupV1 || p.Links[0].Kind != vocab.TypeDependsV1 || len(p.Actions) != 3 ||
		p.Actions[0].Scope.Target.Selector["type"] != vocab.TypeRecordV1 {

		t.Errorf("served with every type = %+v", p)
	}
}

func TestFinish_PositionFollowsContent(t *testing.T) {
	build := func(title string) *halyard.Page {
		p := &halyard.Page{Title: title, Blocks: []halyard.Block{}}
		if err := finish(p, "/x", manifest.Caps{}); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b, c := build("one"), build("one"), build("two")
	if a.Position == "" || a.Position != b.Position || a.Position == c.Position {
		t.Fatalf("positions = %q %q %q, want equal for equal pages only", a.Position, b.Position, c.Position)
	}
	if a.Halyard != halyard.Version || a.Path != "/x" {
		t.Errorf("page = %+v", a)
	}
}

// The choice colors of an input reach only a client whose caps include
// looks@1 (core 20.2).
func TestFinish_ChoiceColorsFollowCaps(t *testing.T) {
	build := func(caps ...string) *halyard.Page {
		d, _ := vocab.Looks([]vocab.Look{vocab.ColorLook("open", vocab.Swatch{Slot: 1, Of: 2})})
		in := baseline.InputV1{Name: "status", Input: "choice", Choices: []baseline.Choice{{Value: "open", Label: "Open"}}}
		p := &halyard.Page{Title: "t", Blocks: []halyard.Block{{ID: "in", Type: baseline.TypeInputV1, Label: "Status",
			Props: in.Encode(), Decor: []halyard.Decoration{d}}}}
		c, err := manifest.NewCaps(caps...)
		if err != nil {
			t.Fatal(err)
		}
		if err := finish(p, "/x", c); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if got := build().Blocks[0].Decor; len(got) != 0 {
		t.Errorf("decor without the cap = %+v", got)
	}
	if got := build(vocab.TypeLooksV1).Blocks[0].Decor; len(got) != 1 || got[0].Name != vocab.TypeLooksV1 {
		t.Errorf("decor with the cap = %+v", got)
	}
}

func TestGuard(t *testing.T) {
	limits := newStreamLimits(1, 2)
	var sawSlot bool
	var sawWriter http.ResponseWriter
	block := make(chan struct{})
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stream" {
			if r.URL.Query().Get("hold") != "" {
				<-block
				return
			}
			sawSlot, sawWriter = slotFrom(r.Context()) != nil, w
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}), limits, ctxKey, time.Second)

	serve := func(method, path, ctype, user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		if user != "" {
			req = req.WithContext(context.WithValue(req.Context(), userKey{}, user))
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	tests := []struct {
		name, method, path, ctype string
		want                      int
	}{
		{"json submit", http.MethodPost, Prefix + "/submit", "application/json; charset=utf-8", http.StatusNoContent},
		{"form submit", http.MethodPost, Prefix + "/submit", "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{"no type", http.MethodPost, Prefix + "/submit", "", http.StatusUnsupportedMediaType},
		{"submit by GET", http.MethodGet, Prefix + "/submit", "", http.StatusNoContent},
		{"page", http.MethodGet, Prefix + "/page", "", http.StatusNoContent},
		{"stream with a trailing slash", http.MethodGet, Prefix + "/stream/", "", http.StatusNoContent},
		{"stream without a key", http.MethodGet, Prefix + "/stream", "", http.StatusUnauthorized},
	}
	for _, tc := range tests {
		if rec := serve(tc.method, tc.path, tc.ctype, ""); rec.Code != tc.want {
			t.Errorf("%s = %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
	}

	if rec := serve(http.MethodGet, Prefix+"/stream", "", "alice"); rec.Code != http.StatusOK || !sawSlot {
		t.Fatalf("stream = %d, slot %t", rec.Code, sawSlot)
	}
	dw, ok := sawWriter.(*deadlineWriter)
	if !ok {
		t.Fatalf("stream writer = %T, want the deadline writer", sawWriter)
	}
	if _, err := dw.Write([]byte("x")); err != nil {
		t.Errorf("Write = %v", err)
	}
	dw.Flush()
	if dw.Unwrap() == nil {
		t.Error("Unwrap = nil")
	}

	var held sync.WaitGroup
	for _, user := range []string{"alice", "bob"} {
		held.Go(func() { serve(http.MethodGet, Prefix+"/stream?hold=1", "", user) })
	}
	deadline := time.Now().Add(2 * time.Second)
	for open, _ := limits.counts(""); open != 2 && time.Now().Before(deadline); open, _ = limits.counts("") {
		time.Sleep(time.Millisecond)
	}
	rec := serve(http.MethodGet, Prefix+"/stream", "", "alice")
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), halyard.CodeUnavailable) {
		t.Errorf("alice over her cap = %d %s, want 429 with a problem", rec.Code, rec.Body)
	}
	if rec := serve(http.MethodGet, Prefix+"/stream", "", "carol"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("carol over the global cap = %d %s, want 503", rec.Code, rec.Body)
	}
	close(block)
	held.Wait()
	if open, alice := limits.counts("user:alice"); open != 0 || alice != 0 {
		t.Errorf("open streams = %d, alice's = %d after all ended, want 0", open, alice)
	}
}

type userKey struct{}

// ctxKey is a Host.StreamKey over the user a test puts on the context.
func ctxKey(ctx context.Context) (string, error) {
	user, _ := ctx.Value(userKey{}).(string)
	if user == "" {
		return "", errors.New("no user")
	}
	return "user:" + user, nil
}

// fakeRela serves an entity whose title the test changes.
type fakeRela struct {
	mu    sync.Mutex
	title string
	err   error
}

func (f *fakeRela) set(title string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.title, f.err = title, err
}

func (f *fakeRela) Schema(context.Context) (*v1.Schema, error) {
	return &v1.Schema{Entities: map[string]v1.EntityType{"ticket": {Plural: "tickets",
		Properties: map[string]v1.PropertyDef{"title": {Type: "string"}}}}}, nil
}

func (f *fakeRela) Entity(_ context.Context, _, id string, _ source.Read) (*v1.Entity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return &v1.Entity{ID: id, Type: "ticket", Properties: map[string]any{"title": f.title}}, nil
}

func (f *fakeRela) PatchEntity(context.Context, string, string, source.Patch) (*v1.Entity, error) {
	return nil, errors.New("not used")
}

// Do serves the entity view of any ticket, titled as Entity does.
func (f *fakeRela) Do(_ context.Context, method, path string, _, out any) error {
	rest, ok := strings.CutPrefix(path, "/api/v1/_views/ticket/")
	if !ok || method != http.MethodGet {
		return &source.APIError{Status: http.StatusNotFound}
	}
	id, _, _ := strings.Cut(rest, "?")
	e, err := f.Entity(context.Background(), "tickets", id, source.Read{})
	if err != nil {
		return err
	}
	e.Title = f.title
	*out.(*v1.ViewResponse) = v1.ViewResponse{Entry: *e}
	return nil
}

// fakeWatch runs rounds the test sends and returns the error the test
// sends.
type fakeWatch struct {
	rounds chan struct{}
	end    chan error
	subs   []uihost.LiveSub
}

func (w *fakeWatch) watch(ctx context.Context, subs []uihost.LiveSub, round func(context.Context, []string)) error {
	w.subs = subs
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-w.end:
			return err
		case <-w.rounds:
			round(ctx, []string{"entity"})
		}
	}
}

func newTestProvider(t *testing.T, rela *fakeRela, w *fakeWatch) *provider {
	t.Helper()
	return newTestProviderWith(t, rela, w.watch, &server.Hub{})
}

func newTestProviderWith(t *testing.T, rela *fakeRela,
	watch func(context.Context, []uihost.LiveSub, func(context.Context, []string)) error, hub *server.Hub) *provider {
	t.Helper()
	router, err := pages.New(rela)
	if err != nil {
		t.Fatal(err)
	}
	state := func() uihost.Snapshot {
		return uihost.Snapshot{APIConfig: func(*http.Request) v1.Config { return v1.Config{} }}
	}
	p, err := newProvider(state, router, liveBridge{watch: watch, hub: hub})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLiveBridge(t *testing.T) {
	const path = "/entity/ticket/TKT-1"
	tests := []struct {
		name  string
		after func(rela *fakeRela, w *fakeWatch)
		check func(t *testing.T, page *halyard.Page, err error)
	}{
		{"change", func(rela *fakeRela, w *fakeWatch) { rela.set("two", nil); w.rounds <- struct{}{} },
			func(t *testing.T, page *halyard.Page, err error) {
				t.Helper()
				if err != nil || title(t, page) != "two" {
					t.Errorf("page after a change = %+v %v", page, err)
				}
			}},
		{"gone", func(rela *fakeRela, w *fakeWatch) {
			rela.set("", &source.APIError{Status: http.StatusNotFound})
			w.rounds <- struct{}{}
		}, func(t *testing.T, _ *halyard.Page, err error) {
			t.Helper()
			if !errors.Is(err, server.ErrNotFound) {
				t.Errorf("error after the entity went = %v, want ErrNotFound", err)
			}
		}},
		{"config changed", func(_ *fakeRela, w *fakeWatch) { w.end <- uihost.ErrWatchConfigChanged },
			func(t *testing.T, _ *halyard.Page, err error) {
				t.Helper()
				if !errors.Is(err, uihost.ErrWatchConfigChanged) || !errors.Is(err, server.ErrReload) {
					t.Errorf("error after the configuration changed = %v, want a reload", err)
				}
			}},
		{"broken", func(_ *fakeRela, w *fakeWatch) { w.end <- errors.New("broken") },
			func(t *testing.T, _ *halyard.Page, err error) {
				t.Helper()
				if err == nil || errors.Is(err, server.ErrReload) {
					t.Errorf("error after the watch broke = %v, want a failure, not a reload", err)
				}
			}},
		{"expired", func(_ *fakeRela, w *fakeWatch) { w.end <- uihost.ErrWatchExpired },
			func(t *testing.T, _ *halyard.Page, err error) {
				t.Helper()
				if !errors.Is(err, uihost.ErrWatchExpired) || !errors.Is(err, server.ErrReload) ||
					errors.Is(err, server.ErrNotFound) {

					t.Errorf("error after the watch expired = %v", err)
				}
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rela := &fakeRela{title: "one"}
			w := &fakeWatch{rounds: make(chan struct{}), end: make(chan error, 1)}
			p := newTestProvider(t, rela, w)
			ctx, cancel := context.WithCancel(withSlot(context.Background(), newSlot()))
			defer cancel()
			first, err := p.Page(ctx, path, manifest.Caps{})
			if err != nil || title(t, first) != "one" {
				t.Fatalf("first page = %+v %v", first, err)
			}
			started := make(chan []string, 1)
			go func() {
				topics, err := p.Topics(ctx, path)
				if err != nil {
					t.Errorf("Topics = %v", err)
				}
				started <- topics
			}()
			w.rounds <- struct{}{}
			topics := <-started
			if len(topics) != 1 || len(w.subs) != 2 || w.subs[0].Path != "/api/v1/_views/ticket/TKT-1" {
				t.Fatalf("topics %v, subs %+v", topics, w.subs)
			}
			if again, err := p.Page(ctx, path, manifest.Caps{}); err != nil || again.Position != first.Position {
				t.Fatalf("page after an unchanged round = %+v %v, want the first", again, err)
			}
			tc.after(rela, w)
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				page, err := p.Page(ctx, path, manifest.Caps{})
				if err != nil || page.Position != first.Position {
					tc.check(t, page, err)
					return
				}
				time.Sleep(time.Millisecond)
			}
			t.Fatal("the stream saw no change")
		})
	}
}

// Topics ends a stream with nothing to watch with ErrStatic: a page
// without live data, an as_of page, and a page whose watch rela refused,
// which then has no live updates. A failed watch fails the stream; an anonymous caller is not refused (Host.Watch accepts it).
func TestTopics_WatchStart(t *testing.T) {
	tests := []struct {
		name, path string
		end        error
		static     bool
	}{
		{"stub", "/search", nil, true},
		{"as_of", "/entity/ticket/TKT-1?as_of=2026-01-01", nil, true},
		{"refused", "/entity/ticket/TKT-1", fmt.Errorf("%w: too many", uihost.ErrWatchRefused), true},
		{"broken", "/entity/ticket/TKT-1", errors.New("broken"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := &fakeWatch{rounds: make(chan struct{}), end: make(chan error, 1)}
			w.end <- tc.end
			p := newTestProvider(t, &fakeRela{title: "one"}, w)
			ctx := withSlot(context.Background(), newSlot())
			if _, err := p.Page(ctx, tc.path, manifest.Caps{}); err != nil {
				t.Fatal(err)
			}
			topics, err := p.Topics(ctx, tc.path)
			if got := errors.Is(err, server.ErrStatic); got != tc.static || err == nil || topics != nil {
				t.Fatalf("Topics = %v %v, want static %t", topics, err, tc.static)
			}
		})
	}
	p := newTestProvider(t, &fakeRela{title: "one"}, &fakeWatch{})
	for name, ctx := range map[string]context.Context{
		"outside a stream":      context.Background(),
		"before the first page": withSlot(context.Background(), newSlot()),
	} {
		if topics, err := p.Topics(ctx, "/x"); topics != nil || err == nil || errors.Is(err, server.ErrStatic) {
			t.Errorf("Topics %s = %v %v, want an error", name, topics, err)
		}
	}
}

// A write that lands between the first page and the stream's subscription
// reaches the client: the watch's first round rebuilds the page after its
// baseline, and the binding checks the slot again once it subscribed.
func TestStream_WriteBeforeSubscribe(t *testing.T) {
	rela := &fakeRela{title: "one"}
	w := &firstRoundWatch{before: func() { rela.set("two", nil) }}
	hub := &server.Hub{}
	p := newTestProviderWith(t, rela, w.watch, hub)
	binding, err := server.Handler(p, server.Options{Hub: hub, Heartbeat: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		guard(binding, newStreamLimits(1, 1), ctxKey, time.Second).
			ServeHTTP(rw, r.WithContext(context.WithValue(r.Context(), userKey{}, "alice")))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		srv.URL+Prefix+"/stream?path="+url.QueryEscape("/entity/ticket/TKT-1"), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	frames := sseFrames(t, res.Body, 2)
	page, err := frame.ApplyFrame(frames[0].Page, frames[1])
	if err != nil || title(t, frames[0].Page) != "one" || title(t, page) != "two" {
		t.Fatalf("frames %+v %+v (%v), want the page with one, then a frame to two", frames[0], frames[1], err)
	}
}

// firstRoundWatch calls before once the baseline is taken, then runs the
// first round, as Host.Watch does, and holds until ctx ends.
type firstRoundWatch struct{ before func() }

func (w *firstRoundWatch) watch(ctx context.Context, _ []uihost.LiveSub,
	round func(context.Context, []string)) error {
	w.before()
	round(ctx, []string{"entity"})
	<-ctx.Done()
	return nil
}

func sseFrames(t *testing.T, body io.Reader, n int) []*halyard.Frame {
	t.Helper()
	var out []*halyard.Frame
	sc := bufio.NewScanner(body)
	for len(out) < n && sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var f halyard.Frame
		if err := json.Unmarshal([]byte(data), &f); err != nil {
			t.Fatal(err)
		}
		out = append(out, &f)
	}
	if len(out) < n {
		t.Fatalf("stream sent %d frames, want %d: %v", len(out), n, sc.Err())
	}
	return out
}

// title is the label of the entity page's subject block: the entity title.
func title(t *testing.T, p *halyard.Page) string {
	t.Helper()
	if len(p.Blocks) == 0 || p.Blocks[0].ID != "entity" {
		t.Fatalf("page %+v has no entity block first", p)
	}
	return p.Blocks[0].Label
}

func TestProvider_SubmitOnGonePage(t *testing.T) {
	rela := &fakeRela{title: "one", err: &source.APIError{Status: http.StatusNotFound}}
	p := newTestProvider(t, rela, &fakeWatch{})
	for _, path := range []string{"/entity/ticket/TKT-1", "bad path"} {
		out, err := p.Submit(context.Background(), &halyard.Submit{Path: path, Action: "set:title", Subject: "entity"},
			manifest.Caps{})
		if err != nil || out.Outcome != halyard.Refused || out.Refused[0].Code != halyard.CodeNotFound ||
			out.Frame == nil || out.Frame.Gone == nil {

			t.Errorf("submit on %q = %+v %v, want refused not_found with a gone frame", path, out, err)
		}
	}
	rela.set("", &source.APIError{Status: http.StatusForbidden})
	out, err := p.Submit(context.Background(), &halyard.Submit{Path: "/entity/ticket/TKT-1", Action: "x"}, manifest.Caps{})
	if err != nil || out.Refused[0].Code != halyard.CodeForbidden {
		t.Errorf("submit on a forbidden page = %+v %v", out, err)
	}
	if s, err := p.Shell(context.Background()); err != nil || s.Title != "rela" || s.Menu != "/_side" {
		t.Errorf("Shell = %+v %v", s, err)
	}
}

func TestNew(t *testing.T) {
	if _, err := New(uihost.Host{}); err == nil {
		t.Fatal("New(empty Host) = nil error")
	}
	if _, err := newProvider(nil, nil, liveBridge{}); err == nil {
		t.Fatal("newProvider(nil) = nil error")
	}
	host := uihost.Host{
		API:       http.DefaultTransport,
		State:     func() uihost.Snapshot { return uihost.Snapshot{} },
		Watch:     func(context.Context, []uihost.LiveSub, func(context.Context, []string)) error { return nil },
		StreamKey: ctxKey,
	}
	noKey := host
	noKey.StreamKey = nil
	if _, err := New(noKey); err == nil {
		t.Fatal("New(Host without StreamKey) = nil error")
	}
	ui, err := New(host)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	ui.Mount(mux)
	ui.MountAPI(mux)
	if js, css := ui.EditorBundle(); js != nil || css != nil {
		t.Error("EditorBundle is not empty")
	}
	for path, want := range map[string]int{"/": http.StatusOK, "/api/x": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		ui.Root().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))
		if rec.Code != want {
			t.Errorf("Root %s = %d, want %d", path, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Prefix+"/catalog", http.NoBody))
	if rec.Code != http.StatusOK {
		t.Errorf("catalog = %d", rec.Code)
	}
	if Builder()(host) == nil {
		t.Error("Builder built nil")
	}
}

// A block that falls back keeps its key, fields and text (vocabulary
// section 7), and a selector that would also match an entry the page had
// already matches nothing.
func TestFallback_EntryKeepsContent(t *testing.T) {
	card := vocab.RecordV1{Key: "T-1", Text: "body",
		Fields: []baseline.Field{{Field: "status", Label: "Status", Value: "Open"}}}
	item := vocab.RecordV1{Fields: []baseline.Field{{Field: "count", Label: "Count", Value: "3"}}}
	page := func() *halyard.Page {
		return &halyard.Page{
			Blocks: []halyard.Block{
				{ID: "a", Type: vocab.TypeRecordV1, Label: "A", Props: card.Encode()},
				{ID: "m", Type: vocab.TypeRecordV1, Label: "M", Props: item.Encode()},
				{ID: "e", Type: baseline.TypeEntryV1, Props: baseline.EntryV1{}.Encode()},
			},
			Actions: []halyard.Action{{Kind: halyard.KindOpen, ID: "go", Label: "Go", To: "/x/{id}", Scope: halyard.Scope{Level: halyard.LevelBlock,
				Target: &halyard.Target{Selector: map[string]string{"type": vocab.TypeRecordV1}}}}},
		}
	}
	p := served(t, page, "")
	e, _, ok := baseline.DecodeEntryV1(roundTrip(t, p.Blocks[0].Props))
	if !ok || e.Text != "body" || len(e.Fields) != 2 || e.Fields[0].Value != "T-1" || e.Fields[1].Value != "Open" {
		t.Errorf("card fallback = %+v", e)
	}
	m, _, _ := baseline.DecodeEntryV1(roundTrip(t, p.Blocks[1].Props))
	if len(m.Fields) != 1 || m.Fields[0].Label != "Count" || m.Fields[0].Value != "3" {
		t.Errorf("nav entry fallback = %+v", m)
	}
	if sel := p.Actions[0].Scope.Target.Selector; sel["unmatched"] == "" {
		t.Errorf("selector = %v, want unmatched: the page had an entry already", sel)
	}
}

func roundTrip(t *testing.T, props halyard.Props) map[string]any {
	t.Helper()
	b, err := json.Marshal(props)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRelationGroupManifest(t *testing.T) {
	for _, widget := range []string{"inline", "list"} {
		page := func() *halyard.Page {
			props := vocab.GroupV1{Count: -1}.Encode()
			props["relationList"] = widget
			return &halyard.Page{Title: "Item",
				Blocks:  []halyard.Block{{ID: "r", Type: vocab.TypeRecordV1, Label: "Related", Props: vocab.RecordV1{Key: "one"}.Encode()}},
				Markup:  []halyard.Markup{{ID: "links", Kind: vocab.TypeGroupV1, Label: "Links", Start: "r", End: "r", Props: props}},
				Actions: []halyard.Action{{ID: "open", Label: "Open", Kind: halyard.KindOpen, To: "/related", Scope: halyard.Scope{Level: halyard.LevelBlock, Target: &halyard.Target{ID: "r"}}}},
			}
		}
		for _, types := range [][]string{nil, {vocab.TypeGroupV1, vocab.TypeRecordV1}} {
			caps, err := manifest.NewCaps(types...)
			if err != nil {
				t.Fatal(err)
			}
			p := served(t, page, strings.Join(types, ","))
			if issues := server.CheckPage(componentCatalog, caps, p); len(issues) > 0 {
				t.Fatal(issues)
			}
			if len(p.Blocks) != 1 || p.Blocks[0].Label != "Related" || len(p.Actions) != 1 || p.Actions[0].To != "/related" {
				t.Fatalf("lost relation or action: %+v", p)
			}
			if len(types) > 0 && p.Markup[0].Props["relationList"] != widget {
				t.Fatalf("lost %s hint", widget)
			}
		}
	}
}
