package halyardui

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

// The code fallbacks write their labels in the request's language: a
// client without the components gets Dutch labels on a Dutch request.
func TestFallbackLabels_FollowRequestLanguage(t *testing.T) {
	p := newTestProvider(t, &fakeRela{title: "one"}, &fakeWatch{})
	page := func() *halyard.Page {
		card := vocab.RecordV1{Key: "T-1", Fields: []baseline.Field{}}
		return &halyard.Page{Blocks: []halyard.Block{
			{ID: "c", Type: vocab.TypeRecordV1, Label: "C", Props: card.Encode()},
			{ID: "m", Type: vocab.TypeMetricV1, Label: "M", Props: vocab.MetricV1{Value: "3"}.Encode()},
			{ID: "l", Type: vocab.TypeLogV1, Label: "L", Props: vocab.LogV1{Dropped: 2, Lines: []string{"x"}}.Encode()},
		}}
	}
	h, err := server.Handler(staticProvider{page}, serverOptions(nil, time.Minute, slog.Default(), p.fallbackLabels))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		accept                      string
		key, value, status, running string
		text                        string
	}{
		{"nl-NL,nl;q=0.9", "Sleutel", "Waarde", "Status", "bezig", "(2 eerdere regels)\nx"},
		{"", "Key", "Value", "Status", "running", "(2 earlier lines)\nx"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/page?path=/x&caps=", http.NoBody)
		r = r.WithContext(pages.WithAcceptLanguage(r.Context(), tc.accept))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("page = %d %s", rec.Code, rec.Body)
		}
		var got halyard.Page
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		entry := func(i int) baseline.EntryV1 {
			e, _, ok := baseline.DecodeEntryV1(roundTrip(t, got.Blocks[i].Props))
			if !ok {
				t.Fatalf("%q: block %d is not an entry: %+v", tc.accept, i, got.Blocks[i])
			}
			return e
		}
		if c := entry(0); len(c.Fields) == 0 || c.Fields[0].Label != tc.key {
			t.Errorf("%q: card fields = %+v, want %s first", tc.accept, c.Fields, tc.key)
		}
		if m := entry(1); len(m.Fields) != 1 || m.Fields[0].Label != tc.value {
			t.Errorf("%q: metric fields = %+v, want %s", tc.accept, m.Fields, tc.value)
		}
		l := entry(2)
		if l.Text != tc.text || len(l.Fields) != 1 || l.Fields[0].Label != tc.status || l.Fields[0].Value != tc.running {
			t.Errorf("%q: log = %+v", tc.accept, l)
		}
	}
}

// The web client's HTML page starts in the request's language, as the shell
// does.
func TestHostLang_FollowsRequestLanguage(t *testing.T) {
	p := newTestProvider(t, &fakeRela{title: "one"}, &fakeWatch{})
	for accept, want := range map[string]string{"nl-NL,nl;q=0.9": "nl", "en-GB": "en", "": "en"} {
		r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		r.Header.Set("Accept-Language", accept)
		if got := p.hostLang(r); got != want {
			t.Errorf("hostLang(%q) = %q, want %q", accept, got, want)
		}
	}
}

// With app.language the boot HTML, the shell and the pages agree on it
// over the browser's language, and the shell carries app.time_zone.
func TestHostLang_ConfigLanguageWins(t *testing.T) {
	p := newTestProvider(t, &fakeRela{title: "one"}, &fakeWatch{})
	p.state = func() uihost.Snapshot {
		return uihost.Snapshot{APIConfig: func(*http.Request) v1.Config {
			return v1.Config{App: v1.AppConfig{Language: "nl", TimeZone: "Europe/Amsterdam"}}
		}}
	}
	r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	r.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if got := p.hostLang(r); got != "nl" {
		t.Errorf("hostLang = %q, want nl", got)
	}
	s, err := p.Shell(pages.WithAcceptLanguage(r.Context(), "en-US,en;q=0.9"))
	if err != nil || s.Lang != "nl" || s.TimeZone != "Europe/Amsterdam" {
		t.Errorf("shell = %+v, %v", s, err)
	}
}
