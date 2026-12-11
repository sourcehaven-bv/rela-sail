package halyardui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWebRoot(t *testing.T) {
	built := fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><div id=app></div>")},
		"assets/app-1.js":   {Data: []byte("console.log(1)")},
		"assets/sub/x.css":  {Data: []byte("a{}")},
		".gitkeep":          {Data: nil},
		"assets/sub/.empty": {Data: nil},
	}
	tests := []struct {
		name  string
		dist  fstest.MapFS
		path  string
		code  int
		body  string
		cache string
	}{
		{"shell", built, "/", http.StatusOK, "<div id=app>", "no-cache"},
		{"asset", built, "/assets/app-1.js", http.StatusOK, "console.log", "immutable"},
		{"nested asset", built, "/assets/sub/x.css", http.StatusOK, "a{}", "immutable"},
		{"asset dir", built, "/assets/sub", http.StatusNotFound, "", ""},
		{"missing asset", built, "/assets/none.js", http.StatusNotFound, "", ""},
		{"index by name", built, "/index.html", http.StatusOK, "<div id=app>", "no-cache"},
		{"outside assets is a route", built, "/.gitkeep", http.StatusOK, "<div id=app>", "no-cache"},
		{"traversal", built, "/assets/../index.html", http.StatusNotFound, "", ""},
		{"route traversal", built, "/kanban/../../x", http.StatusNotFound, "", ""},
		{"client route", built, "/entity/ticket/T-1", http.StatusOK, "<div id=app>", "no-cache"},
		{"space route", built, "/s/delivery/kanban/ticket_board", http.StatusOK, "<div id=app>", "no-cache"},
		{"trailing slash", built, "/s/delivery/", http.StatusOK, "<div id=app>", "no-cache"},
		{"api stays 404", built, "/api/halyard/nope", http.StatusNotFound, "", ""},
		{"api root stays 404", built, "/api", http.StatusNotFound, "", ""},
		{"unbuilt route", fstest.MapFS{".gitkeep": {}}, "/kanban/x", http.StatusNotFound, "", ""},
		{"unbuilt notice", fstest.MapFS{".gitkeep": {}}, "/", http.StatusOK, "no web client", ""},
		{"unbuilt asset", fstest.MapFS{".gitkeep": {}}, "/assets/app-1.js", http.StatusNotFound, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
			req.URL.Path = tc.path
			webRoot(tc.dist, nil).ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("GET %s = %d, want %d", tc.path, rec.Code, tc.code)
			}
			if !strings.Contains(rec.Body.String(), tc.body) {
				t.Errorf("GET %s body = %q, want it to contain %q", tc.path, rec.Body.String(), tc.body)
			}
			if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, tc.cache) {
				t.Errorf("GET %s Cache-Control = %q, want %q", tc.path, got, tc.cache)
			}
		})
	}
}

func TestWebRootOnlyAnswersReads(t *testing.T) {
	built := fstest.MapFS{"index.html": {Data: []byte("<div id=app>")}}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		rec := httptest.NewRecorder()
		webRoot(built, nil).ServeHTTP(rec, httptest.NewRequest(m, "/kanban/x", http.NoBody))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s /kanban/x = %d, want 404", m, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	webRoot(built, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/kanban/x", http.NoBody))
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Errorf("HEAD /kanban/x = %d, %d bytes, %q", rec.Code, rec.Body.Len(), rec.Header().Get("Content-Type"))
	}
}

func TestDistFSIsTheEmbeddedBuild(t *testing.T) {
	if _, err := distFS().Open(".gitkeep"); err != nil {
		t.Fatalf("dist/.gitkeep is not embedded: %v", err)
	}
}

func TestWebRootSetsLang(t *testing.T) {
	built := fstest.MapFS{"index.html": {Data: []byte(`<html lang="en"><body><halyard-app></halyard-app></body></html>`)}}
	for _, tc := range []struct{ lang, want string }{
		{"nl", `<html lang="nl"><body><halyard-app lang="nl"></halyard-app>`},
		{"", `<html lang="en"><body><halyard-app></halyard-app>`},
		{`x"y`, `<halyard-app lang="x&#34;y">`},
	} {
		rec := httptest.NewRecorder()
		webRoot(built, func(*http.Request) string { return tc.lang }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("lang %q: body %q, want %q", tc.lang, rec.Body.String(), tc.want)
		}
	}
}
