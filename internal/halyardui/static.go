package halyardui

import (
	"bytes"
	"embed"
	"html"
	"io/fs"
	"net/http"
	"strings"
)

// webDist embeds the built web client (`just build-web`). Git tracks
// only dist/.gitkeep, so a build without the client still compiles and
// serves [notice] at `/`.
//
//go:embed all:web/dist
var webDist embed.FS

const (
	shellFile    = "index.html"
	assetsPrefix = "assets/"
)

// notice answers `/` in a build without the web client.
const notice = "rela-sail: the Halyard API is at " + Prefix + "/. This build has no web client; " +
	"run `just build-web` and rebuild.\n"

// webRoot serves the client in dist: the hashed files under /assets/ and
// the shell for every other clean GET or HEAD path, because the client
// keeps its page path in the URL path (`/kanban/ticket_board`) and routes
// it itself. Paths under /api/ and missing assets stay 404, so a typo in an
// API or asset URL never answers with HTML. Without a shell in dist it
// serves [notice] at `/`. lang, when not nil, gives the interface language
// of the request; the shell then starts in it before the Halyard shell
// arrives (core 10).
func webRoot(dist fs.FS, lang func(*http.Request) string) http.Handler {
	if _, err := fs.Stat(dist, shellFile); err != nil {
		return http.HandlerFunc(serveNotice)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		switch {
		case strings.HasPrefix(name, assetsPrefix):
			if !isFile(dist, name) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			http.ServeFileFS(w, r, dist, name)
		case !clientRoute(r.Method, name):
			http.NotFound(w, r)
		default:
			w.Header().Set("Cache-Control", "no-cache")
			serveShell(w, r, dist, lang)
		}
	})
}

// clientRoute reports whether the shell answers name, a path without its
// leading slash: a GET or HEAD of the root or of a clean path outside api/.
func clientRoute(method, name string) bool {
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}
	if name == "" {
		return true
	}
	if name == "api" || strings.HasPrefix(name, "api/") {
		return false
	}
	return fs.ValidPath(strings.TrimSuffix(name, "/"))
}

// serveShell writes the shell. It does not use [http.ServeFileFS], which
// redirects a request for index.html to the directory.
func serveShell(w http.ResponseWriter, r *http.Request, dist fs.FS, lang func(*http.Request) string) {
	b, err := fs.ReadFile(dist, shellFile)
	// coverage-ignore-start: webRoot checked that the shell exists
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// coverage-ignore-end
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	if lang != nil {
		b = withLang(b, lang(r))
	}
	_, _ = w.Write(b)
}

// withLang sets the language of the page and of the <halyard-app> element,
// which the client uses for its own text until the Halyard shell arrives.
func withLang(page []byte, lang string) []byte {
	if lang == "" {
		return page
	}
	attr := []byte(`lang="` + html.EscapeString(lang) + `"`)
	page = bytes.Replace(page, []byte(`<html lang="en">`), append([]byte("<html "), append(attr, '>')...), 1)
	return bytes.Replace(page, []byte("<halyard-app>"), append([]byte("<halyard-app "), append(attr, '>')...), 1)
}

func serveNotice(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(notice))
}

func isFile(fsys fs.FS, name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	st, err := fs.Stat(fsys, name)
	return err == nil && st.Mode().IsRegular()
}

func distFS() fs.FS {
	sub, err := fs.Sub(webDist, "web/dist")
	// coverage-ignore-start: defensive: fs.Sub on the compile-time embed.FS with a literal path cannot fail
	if err != nil {
		return webDist
	}
	// coverage-ignore-end
	return sub
}

// HasWebClient lets a packaged desktop build fail early if the SPA is missing.
func HasWebClient() bool { return isFile(distFS(), shellFile) }
