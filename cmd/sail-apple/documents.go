//go:build sailapple && sqlite

package main

import "C"
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"
	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
)

// Managed documents use a separate runtime from the synchronized notes store.
// Handles are random per open window. No HTTP request can open a file.
type documentCommand struct {
	Destination string
	Op          string
	Path        string
	Template    string
	Session     string
	Request     string
	Method      string
	Route       string
	Headers     map[string]string
	Body        []byte
}
type documentReply struct {
	Error   string            `json:"error,omitempty"`
	Status  int               `json:"status,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Data    []byte            `json:"data,omitempty"`
	Done    bool              `json:"done,omitempty"`
}

var templates = map[string]struct{ title, kind, additional string }{
	"notes":     {"Notes", "note", "text"},
	"tasks":     {"Tasks", "task", "status,deadline"},
	"recipes":   {"Recipes", "recipe", "ingredients,instructions"},
	"contacts":  {"Contacts", "contact", "email,phone"},
	"inventory": {"Inventory", "item", "location,description"},
}

func createDocument(path, key string) error {
	t, ok := templates[key]
	if !ok {
		return errors.New("unknown template")
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), "template-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	schema := fmt.Sprintf(`version: "1.0"
entities:
  %s:
    label: %s
    id_type: short
    id_prefix: %s-
    properties:
      title: {type: string, required: true}
`, t.kind, strings.TrimSuffix(t.title, "s"), strings.ToUpper(t.kind[:3]))
	config := fmt.Sprintf(`app: {name: %s}
lists:
  %s:
    title: %s
    entity_type: %s
    create_form: entry
    columns: [{property: title}]
forms:
  entry:
    title: %s
    entity_type: %s
    fields:
      - property: title
`, t.title, key, t.title, t.kind, strings.TrimSuffix(t.title, "s"), t.kind)
	for _, field := range strings.Split(t.additional, ",") {
		schema += "      " + field + ": {type: string}\n"
		config += "      - property: " + field + "\n"
	}
	config += fmt.Sprintf(`spaces:
  - id: main
    label: %s
    home: {list: %s}
    navigation:
      - {label: %s, list: %s}
      - {label: New %s, form: entry}
`, t.title, key, t.title, key, t.kind)
	for name, data := range map[string]string{"app.yaml": config, "schema.yaml": schema} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			return err
		}
	}
	return localbackend.NewDocument(context.Background(), dir, path)
}

type documentSession struct {
	path    string
	project *localproject.Project
	active  *sync.WaitGroup
}

var documents = struct {
	sync.Mutex
	open     map[string]documentSession
	requests map[string]*documentResponse
}{open: make(map[string]documentSession), requests: make(map[string]*documentResponse)}

// The response channel carries both finite replies and live SSE frames.
// Backpressure ends immediately when URLSession cancels a page.
type documentResponse struct {
	session string
	ctx     context.Context
	cancel  context.CancelFunc
	parts   chan documentReply
	header  http.Header
	started bool
}

func (r *documentResponse) Header() http.Header { return r.header }
func (r *documentResponse) send(part documentReply) error {
	select {
	case r.parts <- part:
		return nil
	case <-r.ctx.Done():
		return r.ctx.Err()
	}
}
func (r *documentResponse) WriteHeader(status int) {
	if r.started {
		return
	}
	r.started = true
	h := make(map[string]string)
	for k := range r.header {
		h[k] = r.header.Get(k)
	}
	_ = r.send(documentReply{Status: status, Headers: h})
}
func (r *documentResponse) Flush() { r.WriteHeader(200) }
func (r *documentResponse) Write(b []byte) (int, error) {
	r.Flush()
	if err := r.send(documentReply{Data: bytes.Clone(b)}); err != nil {
		return 0, err
	}
	return len(b), nil
}

func startDocumentRequest(session documentSession, c documentCommand) error {
	u, err := url.ParseRequestURI(c.Route)
	if err != nil || u.IsAbs() || !strings.HasPrefix(u.Path, halyardui.Prefix+"/") || (strings.Contains(u.Path, "..") || strings.Contains(u.Path, "\\")) || (c.Method != "GET" && c.Method != "POST") {
		return errors.New("invalid local route")
	}
	if c.Request == "" || documents.requests[c.Request] != nil {
		return errors.New("invalid request id")
	}
	req, err := http.NewRequest(c.Method, "https://localhost"+c.Route, bytes.NewReader(c.Body))
	if err != nil {
		return err
	}
	req.RemoteAddr = "127.0.0.1:0"
	req.Header.Set("Origin", "https://localhost")
	for k, v := range c.Headers {
		switch http.CanonicalHeaderKey(k) {
		case "Content-Type", "Accept", "Accept-Language", "Halyard-Upload":
			req.Header.Set(k, v)
		}
	}
	ctx, cancel := context.WithCancel(req.Context())
	w := &documentResponse{session: c.Session, ctx: ctx, cancel: cancel, parts: make(chan documentReply, 4), header: make(http.Header)}
	documents.requests[c.Request] = w
	session.active.Go(func() {
		defer close(w.parts)
		session.project.ServeHTTP(w, req.WithContext(ctx))
		w.Flush()
	})
	return nil
}

// Copy only closed, standalone documents. Never share a live SQLite file
// or install just the main file of a database with uncheckpointed writes.
func copyDocument(src, dst string) error {
	for _, session := range documents.open {
		if session.path == src {
			return errors.New("close this app in all windows before copying it")
		}
	}
	for _, ext := range []string{"-wal", "-journal"} {
		if info, err := os.Stat(src + ext); err == nil && info.Size() > 0 {
			return errors.New("close the source document before installing it")
		}
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return errors.Join(err, out.Close())
}

func handleDocument(c documentCommand) (documentReply, error) {
	var empty documentReply
	if c.Op == "next" {
		documents.Lock()
		r := documents.requests[c.Request]
		documents.Unlock()
		if r == nil || r.session != c.Session {
			return documentReply{Done: true}, nil
		}
		part, ok := <-r.parts
		if !ok {
			return documentReply{Done: true}, nil
		}
		return part, nil
	}
	documents.Lock()
	defer documents.Unlock()
	switch c.Op {
	case "copy":
		return empty, copyDocument(c.Path, c.Destination)
	case "create":
		return empty, createDocument(c.Path, c.Template)
	case "inspect":
		info, err := sailversion.Inspect(context.Background(), c.Path)
		if err != nil {
			return empty, err
		}
		if info.Preview != nil || len(info.App) == 0 {
			return empty, errors.New("choose a regular .rela document with an app configuration")
		}
	case "open":
		if c.Session == "" || documents.open[c.Session].project != nil {
			return empty, errors.New("invalid session")
		}
		for _, other := range documents.open {
			if other.path == c.Path {
				documents.open[c.Session] = other
				return empty, nil
			}
		}
		info, err := sailversion.Inspect(context.Background(), c.Path)
		if err != nil {
			return empty, err
		}
		if info.Preview != nil {
			return empty, errors.New("preview documents cannot be installed")
		}
		p, err := localproject.OpenConfirmed(context.Background(), c.Path, info)
		if err != nil {
			return empty, err
		}
		documents.open[c.Session] = documentSession{c.Path, p, new(sync.WaitGroup)}
	case "close":
		session := documents.open[c.Session]
		delete(documents.open, c.Session)
		for id, r := range documents.requests {
			if r.session == c.Session {
				r.cancel()
				delete(documents.requests, id)
			}
		}
		if session.project == nil {
			return empty, nil
		}
		for _, other := range documents.open {
			if other.project == session.project {
				return empty, nil
			}
		}
		// A canceled request can still be unwinding a database operation.
		session.active.Wait()
		return empty, session.project.Close()
	case "start":
		session := documents.open[c.Session]
		if session.project == nil {
			return empty, errors.New("app closed")
		}
		return empty, startDocumentRequest(session, c)
	case "cancel":
		if r := documents.requests[c.Request]; r != nil && r.session == c.Session {
			r.cancel()
			delete(documents.requests, c.Request)
		}
	default:
		return empty, errors.New("unknown document operation")
	}
	return empty, nil
}

//export SailDocument
func SailDocument(input *C.char) *C.char {
	var cmd documentCommand
	var reply documentReply
	err := json.Unmarshal([]byte(C.GoString(input)), &cmd)
	if err == nil {
		reply, err = handleDocument(cmd)
	}
	if err != nil {
		reply.Error = err.Error()
	}
	data, _ := json.Marshal(reply)
	return C.CString(string(data))
}
