//go:build sailapple && sqlite

package main

import "C"
import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
	"github.com/Sourcehaven-BV/rela-sail/internal/localproject"
	"github.com/Sourcehaven-BV/rela-sail/internal/sailversion"
	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
)

// Managed documents share the same runtime for browsing and sync.
// Handles are random per open window. No HTTP request can open a file.
type documentCommand struct {
	Grant              localbackend.SharedOpener
	Capabilities       string
	TemporaryDirectory string
	AppName            string
	Destination        string
	Op                 string
	Path               string
	Template           string
	Example, Joining   bool
	Session            string
	Request            string
	Method             string
	Route              string
	Headers            map[string]string
	Body               []byte
}
type documentReply struct {
	Error   string            `json:"error,omitempty"`
	Status  int               `json:"status,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Data    []byte            `json:"data,omitempty"`
	Done    bool              `json:"done,omitempty"`
}

// Starter apps are complete rela projects. Keep their configuration readable
// and validate them through the same loader as imported documents.
//
//go:embed templates/*/*.yaml
var templates embed.FS

func createDocument(path, key string) error {
	if key == "" || strings.ContainsAny(key, "/\\.") {
		return errors.New("unknown template")
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), "template-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for _, name := range []string{"schema.yaml", "app.yaml"} {
		data, err := templates.ReadFile("templates/" + key + "/" + name)
		if err != nil {
			return errors.New("unknown template")
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return err
		}
	}
	return localbackend.NewDocument(context.Background(), dir, path)
}

type documentSession struct {
	path    string
	project *localproject.Project
	active  *sync.WaitGroup
	grant   localbackend.SharedOpener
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
		case "Content-Type", "Accept", "Accept-Language", "Halyard-Upload", "Sail-Calendar":
			req.Header.Set(k, v)
		}
	}
	ctx, cancel := context.WithCancel(req.Context())
	w := &documentResponse{session: c.Session, ctx: ctx, cancel: cancel, parts: make(chan documentReply, 4), header: make(http.Header)}
	documents.requests[c.Request] = w
	session.active.Go(func() {
		defer close(w.parts)
		session.project.ServeHTTP(w, req.WithContext(pages.WithAppLibrary(ctx)))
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
	if c.Op == "templates" {
		return catalog()
	}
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
	if strings.HasPrefix(c.Op, "designer-") {
		return editorCommand(c)
	}
	switch c.Op {
	case "definition":
		session := documents.open[c.Session]
		if session.project == nil {
			return empty, errors.New("document closed")
		}
		def, err := session.project.Replica().ReplicaDefinition(context.Background())
		if err != nil {
			return empty, err
		}
		empty.Data, err = json.Marshal(def)
		return empty, err
	case "install-shared":
		return empty, installShared(c)
	case "sync":
		session := documents.open[c.Session]
		if session.project == nil {
			return empty, errors.New("document closed")
		}
		var req syncRequest
		if err := json.Unmarshal(c.Body, &req); err != nil {
			return empty, err
		}
		if session.grant == localbackend.SharedViewer && req.Op != "status" && req.Op != "receive" {
			return empty, errors.New("this app is read-only")
		}
		result, err := syncGraph(session, req)
		if err != nil {
			return empty, err
		}
		empty.Data, err = json.Marshal(result)
		return empty, err
	case "design":
		return designDocument(c)
	case "copy":
		return empty, copyDocument(c.Path, c.Destination)
	case "create":
		return empty, createStarter(c)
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
				if c.Grant != other.grant {
					return empty, errors.New("permissions changed, reopen this app")
				}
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
		var p *localproject.Project
		if c.Grant != "" {
			p, err = localproject.OpenShared(context.Background(), c.Path, info, c.Grant)
		} else {
			p, err = localproject.OpenConfirmed(context.Background(), c.Path, info)
		}
		if err != nil {
			return empty, err
		}
		documents.open[c.Session] = documentSession{c.Path, p, new(sync.WaitGroup), c.Grant}
	case "invalidate-share":
		// Revoke every window before any of them can reopen with a new grant.
		for key, session := range documents.open {
			if session.path == c.Path && session.grant != "" {
				if err := closeDocument(key); err != nil {
					return empty, err
				}
			}
		}
	case "close":
		return empty, closeDocument(c.Session)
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

// Install an empty replica from a fixed pair of files. Never unpack arbitrary
// files, bring across credentials, or run the owner's setup migrations.
func installShared(c documentCommand) error {
	var def relaapp.ReplicaDefinition
	if len(c.Body) > 900000 || json.Unmarshal(c.Body, &def) != nil || len(def.Schema) == 0 || len(def.App) == 0 {
		return errors.New("invalid app definition")
	}
	dir, err := os.MkdirTemp(filepath.Dir(c.Path), "definition-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for name, data := range map[string][]byte{"schema.yaml": def.Schema, "app.yaml": def.App} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return err
		}
	}
	return localbackend.NewDocument(context.Background(), dir, c.Path)
}

// Caller holds documents.Mutex.
func closeDocument(key string) error {
	session := documents.open[key]
	delete(documents.open, key)
	for id, r := range documents.requests {
		if r.session == key {
			r.cancel()
			delete(documents.requests, id)
		}
	}
	if session.project == nil {
		return nil
	}
	for _, other := range documents.open {
		if other.project == session.project {
			return nil
		}
	}
	// A canceled request can still be unwinding a database operation.
	session.active.Wait()
	return session.project.Close()
}
