package halyardui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeAPI struct {
	status  int
	headers http.Header
	body    string
	seen    string
}

func (f *fakeAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	f.seen = r.URL.RequestURI()
	return &http.Response{StatusCode: f.status, Header: f.headers, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

func TestDownload(t *testing.T) {
	api := &fakeAPI{status: http.StatusOK, body: "%PDF", headers: http.Header{
		"Content-Type":        {"application/pdf"},
		"Content-Disposition": {`inline; filename="report.pdf"`},
	}}
	h := withDownloads(http.NotFoundHandler(), api)
	get := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, http.NoBody))
		return rec
	}
	rec := get(http.MethodGet, "/download/document/rep%20ort/T-1?transform=pdf")
	if rec.Code != http.StatusOK || rec.Body.String() != "%PDF" ||
		api.seen != "/api/v1/_documents/rep%20ort/T-1/_export?transform=pdf" {

		t.Fatalf("download = %d %q, upstream %s", rec.Code, rec.Body, api.seen)
	}
	for k, want := range map[string]string{
		"Content-Disposition":     `attachment; filename=report.pdf`,
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "sandbox",
		"Content-Type":            "application/pdf",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	for path, want := range map[string]int{
		"/download/nope":                         http.StatusNotFound,
		"/download/document/x":                   http.StatusNotFound,
		"/download/document/x?transform=a%2Fb":   http.StatusNotFound,
		"/download/document/a/b/c?transform=pdf": http.StatusNotFound,
	} {
		if rec := get(http.MethodGet, path); rec.Code != want {
			t.Errorf("%s = %d, want %d", path, rec.Code, want)
		}
	}
	if rec := get(http.MethodPost, "/download/document/x?transform=pdf"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}
	for status, want := range map[int]int{http.StatusForbidden: 403, http.StatusNotFound: 404, http.StatusBadRequest: 404,
		http.StatusGone: 404, http.StatusInternalServerError: 502} {
		api.status = status
		if rec := get(http.MethodGet, "/download/document/x?transform=pdf"); rec.Code != want ||
			rec.Header().Get("Content-Disposition") != "" {

			t.Errorf("upstream %d = %d, want %d", status, rec.Code, want)
		}
	}
	if rec := get(http.MethodGet, "/page"); rec.Code != http.StatusNotFound {
		t.Errorf("non-download path not passed on: %d", rec.Code)
	}
	if attachment(`attachment; filename="a\"b/c.txt"`) == "" || attachment("") != "attachment" {
		t.Error("attachment names")
	}
}
