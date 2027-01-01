package halyardui

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"sync"
	"time"

	halyard "github.com/sourcehaven-bv/halyard/go"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

// guard wraps the Halyard binding and strips [Prefix] for it. It routes with
// the binding's own method and path patterns, so it guards exactly the
// requests the binding serves as a submit or a stream. A submit must be
// application/json, so a cross-site form cannot send one without a
// preflight. A stream counts against limits under the key streamKey gives
// for its principal, gets a live slot on its context and a write deadline
// of deadline on every write, so a client that stops reading frees its
// goroutine.
func guard(next http.Handler, limits *streamLimits, streamKey func(context.Context) (string, error),
	deadline time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /submit", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isJSON(r.Header.Get("Content-Type")) {
			writeProblem(w, http.StatusUnsupportedMediaType, "A submit must be application/json.")
			return
		}
		next.ServeHTTP(w, r)
	}))
	mux.Handle("GET /stream", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, err := streamKey(r.Context())
		if err != nil {
			writeProblem(w, http.StatusUnauthorized, "A stream needs a signed-in request.")
			return
		}
		release, status := limits.acquire(key)
		if status != http.StatusOK {
			writeProblem(w, status, limitDetail(status))
			return
		}
		defer release()
		r = r.WithContext(withSlot(r.Context(), newSlot()))
		if _, ok := w.(http.Flusher); ok {
			w = &deadlineWriter{ResponseWriter: w, rc: http.NewResponseController(w), d: deadline}
		}
		next.ServeHTTP(w, r)
	}))
	mux.Handle("/", next)
	return http.StripPrefix(Prefix, withAcceptLanguage(mux))
}

func limitDetail(status int) string {
	if status == http.StatusTooManyRequests {
		return "You have too many open streams. Close a page you do not use and try again."
	}
	return "Too many open streams."
}

func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && mt == "application/json"
}

func writeProblem(w http.ResponseWriter, status int, detail string) {
	code := halyard.CodeInvalid
	switch status {
	case http.StatusServiceUnavailable, http.StatusTooManyRequests:
		code = halyard.CodeUnavailable
	case http.StatusUnauthorized:
		code = halyard.CodeForbidden
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(halyard.Problem{Code: code, Detail: detail})
}

// streamLimits counts open streams against a cap per key and a cap for all
// keys together.
type streamLimits struct {
	perKey, total int

	mu    sync.Mutex
	open  int
	byKey map[string]int
}

func newStreamLimits(perKey, total int) *streamLimits {
	return &streamLimits{perKey: perKey, total: total, byKey: map[string]int{}}
}

// acquire takes a slot for key. It returns 200 and the func that frees the
// slot, 429 when key holds perKey streams, or 503 when all keys together
// hold total.
func (l *streamLimits) acquire(key string) (release func(), status int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.byKey[key] >= l.perKey:
		return nil, http.StatusTooManyRequests
	case l.open >= l.total:
		return nil, http.StatusServiceUnavailable
	}
	l.open++
	l.byKey[key]++
	var once sync.Once
	return func() { once.Do(func() { l.release(key) }) }, http.StatusOK
}

func (l *streamLimits) release(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open--
	l.byKey[key]--
	if l.byKey[key] <= 0 {
		delete(l.byKey, key)
	}
}

func (l *streamLimits) counts(key string) (open, forKey int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.open, l.byKey[key]
}

// deadlineWriter sets a write deadline before every write.
type deadlineWriter struct {
	http.ResponseWriter
	rc *http.ResponseController
	d  time.Duration
}

func (w *deadlineWriter) Write(b []byte) (int, error) {
	if err := w.rc.SetWriteDeadline(time.Now().Add(w.d)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	return w.ResponseWriter.Write(b)
}

func (w *deadlineWriter) Flush() { _ = w.rc.Flush() }

func (w *deadlineWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// withAcceptLanguage passes the request's Accept-Language to the page
// builders, which pick the interface language from it and the config.
func withAcceptLanguage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := pages.WithAcceptLanguage(r.Context(), r.Header.Get("Accept-Language"))
		if r.Header.Get("Sail-Calendar") == "week" {
			ctx = pages.WithCompactCalendar(ctx)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
