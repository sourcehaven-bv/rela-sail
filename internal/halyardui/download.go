package halyardui

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

// Downloads serve the paths of download@1 actions: GET
// {Prefix}/download/<path>. A registered route maps the path to one GET
// under /api/v1, which runs through Host.API as the user, so rela's ACL
// decides as for any read. The answer is served as an attachment that a
// browser never runs as a page of this origin (core 15).

// downloadPrefix is the path under [Prefix] that serves downloads. The
// guard strips [Prefix] before withDownloads sees the request.
const downloadPrefix = "/download/"

// maxDownload caps the bytes of one download.
const maxDownload = 64 << 20

// downloadRoute maps a download path to a rela GET. Resolve gets the
// path's segments after /download/ and its query, and returns a path under
// /api/v1/ built with url.PathEscape from those parts, or false for a path
// it does not serve.
type downloadRoute struct {
	name    string
	resolve func(segs []string, q url.Values) (apiPath string, ok bool)
}

// downloadRoutes is the registry. A slice file adds its own routes with
// registerDownload from an init function.
var downloadRoutes []downloadRoute

func registerDownload(name string, resolve func(segs []string, q url.Values) (string, bool)) {
	downloadRoutes = append(downloadRoutes, downloadRoute{name: name, resolve: resolve})
}

// transformName is the shape of an export transform name.
var transformName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func init() {
	registerDownload("channel", func(segs []string, _ url.Values) (string, bool) {
		n := len(segs)
		if (n != 6 && n != 7) || segs[0] != "channel" {
			return "", false
		}
		parts := make([]string, n)
		for i, s := range segs {
			parts[i] = url.PathEscape(s)
		}
		return "/api/v1/" + strings.Join(parts[1:3], "/") + "/_channels/" + strings.Join(parts[3:n-2], "/") + "/messages/" + parts[n-2] + "/files/" + parts[n-1], true
	})
	// document/<name>[/<entity>]?transform=<t>: a document export.
	registerDownload("document", func(segs []string, q url.Values) (string, bool) {
		t := q.Get("transform")
		if len(segs) < 2 || len(segs) > 3 || segs[0] != "document" || !transformName.MatchString(t) {
			return "", false
		}
		var b strings.Builder
		b.WriteString("/api/v1/_documents")
		for _, s := range segs[1:] {
			b.WriteString("/" + url.PathEscape(s))
		}
		return b.String() + "/_export?" + url.Values{"transform": {t}}.Encode(), true
	})
	// export/<plural>/<addr> and file/<plural>/<addr>/<prop>/<file>: entity
	// exports and attached files, mapped by the entity pages.
	registerDownload("entity", func(segs []string, q url.Values) (string, bool) {
		if len(segs) == 0 || (segs[0] != "export" && segs[0] != "file") {
			return "", false
		}
		esc := make([]string, len(segs))
		for i, s := range segs {
			esc[i] = url.PathEscape(s)
		}
		return pages.DownloadTarget(pages.DownloadPrefix+strings.Join(esc, "/"), q)
	})
}

// withDownloads serves downloads under [downloadPrefix] and passes every
// other request to next. api is Host.API.
func withDownloads(next http.Handler, api http.RoundTripper) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, downloadPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		serveDownload(w, r, api)
	})
}

func serveDownload(w http.ResponseWriter, r *http.Request, api http.RoundTripper) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		downloadProblem(w, http.StatusMethodNotAllowed, halyard.CodeInvalid, "Only GET.")
		return
	}
	rest := strings.TrimPrefix(r.URL.EscapedPath(), downloadPrefix)
	if r.URL.RawQuery != "" {
		rest += "?" + r.URL.RawQuery
	}
	t, err := pages.ParseTarget("/" + rest)
	if err != nil {
		downloadProblem(w, http.StatusNotFound, halyard.CodeNotFound, "No such file.")
		return
	}
	var path string
	for _, route := range downloadRoutes {
		if p, ok := route.resolve(t.Segs, t.Query); ok {
			path = p
			break
		}
	}
	if path == "" || !strings.HasPrefix(path, "/api/v1/") {
		downloadProblem(w, http.StatusNotFound, halyard.CodeNotFound, "No such file.")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://rela"+path, http.NoBody)
	if err != nil {
		downloadProblem(w, http.StatusNotFound, halyard.CodeNotFound, "No such file.")
		return
	}
	res, err := api.RoundTrip(req)
	if err != nil {
		downloadProblem(w, http.StatusBadGateway, halyard.CodeUnavailable, "The file could not be read.")
		return
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusForbidden:
		downloadProblem(w, http.StatusForbidden, halyard.CodeForbidden, "You may not read this file.")
		return
	case res.StatusCode == http.StatusUnauthorized:
		downloadProblem(w, http.StatusUnauthorized, halyard.CodeForbidden, "Sign in to read this file.")
		return
	case res.StatusCode >= 400 && res.StatusCode < 500:
		// 400, 404 and 410 alike, so a hidden file reads as a missing one.
		downloadProblem(w, http.StatusNotFound, halyard.CodeNotFound, "No such file.")
		return
	case res.StatusCode < 200 || res.StatusCode > 299:
		downloadProblem(w, http.StatusBadGateway, halyard.CodeUnavailable, "The file could not be read.")
		return
	}
	h := w.Header()
	ctype := res.Header.Get("Content-Type")
	if _, _, err := mime.ParseMediaType(ctype); err != nil || ctype == "" {
		ctype = "application/octet-stream"
	}
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", attachment(res.Header.Get("Content-Disposition")))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, io.LimitReader(res.Body, maxDownload))
}

// attachment is a Content-Disposition of type attachment with the file
// name of upstream's header, when it has one.
func attachment(upstream string) string {
	_, params, err := mime.ParseMediaType(upstream)
	name := ""
	if err == nil {
		name = params["filename"]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' || r == '"' {
			return -1
		}
		return r
	}, name)
	if name == "" {
		return "attachment"
	}
	return mime.FormatMediaType("attachment", map[string]string{"filename": name})
}

func downloadProblem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(halyard.Problem{Code: code, Detail: detail})
}
