package halyardui_test

// These tests run the Halyard UI against a real rela project: a temporary
// project directory opened with rela's public pkg/relaapp and
// pkg/localbackend, served by the handler rela builds around the UI. They
// replace the tests that lived in rela's internal/httpapi while the UI was
// part of rela. The tests that need rela's ACL, audit, origin check or
// store watcher run rela's server instead (local_acl_test.go,
// local_facts_test.go).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"

	"github.com/Sourcehaven-BV/rela/pkg/localbackend"
	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// entityCaps are the caps of a client that draws the entity page.
const entityCaps = "item@1,header@1,text@1,tab@1,row@1,group@1,avatars@1,message@1,download@1"

// ticketSchema is the schema of most tests: tickets that implement
// features.
const ticketSchema = `version: "1.0"
types:
  ticket_status:
    values: [open, done]
entities:
  ticket:
    label: Ticket
    id_prefix: TKT-
    properties:
      title:
        type: string
        required: true
      status:
        type: ticket_status
      screenshot:
        type: file
        accept: [text/plain]
      points:
        type: integer
        min: 1
        max: 5
  feature:
    label: Feature
    id_prefix: FEAT-
    properties:
      title:
        type: string
        required: true
relations:
  implements:
    label: implements
    from: [ticket]
    to: [feature]
`

// project is a rela project on disk, opened for the desktop user, and the
// handler rela serves the Halyard UI with.
type project struct {
	root    string
	handler http.Handler
	host    uihost.Host // the Host rela gave the UI
}

// fixture describes a project: its schema, its app.yaml and the
// entity and relation files to write before it opens.
type fixture struct {
	schema    string
	dataEntry string
	entities  []testEntity
	relations [][3]string // from, relation, to
}

type testEntity struct {
	id, typ string
	props   map[string]any
}

func ent(id, typ string, kv ...any) testEntity {
	props := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		props[kv[i].(string)] = kv[i+1]
	}
	return testEntity{id: id, typ: typ, props: props}
}

// openProject writes f into a temporary directory, opens it as the desktop
// user alice and starts its background work.
func openProject(t *testing.T, f fixture) *project {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if f.schema == "" {
		f.schema = ticketSchema
	}
	if f.dataEntry == "" {
		f.dataEntry = "app:\n  name: Test App\n"
	}
	write("schema.yaml", f.schema)
	write("app.yaml", f.dataEntry)
	for _, e := range f.entities {
		var b strings.Builder
		b.WriteString("---\nid: " + e.id + "\ntype: " + e.typ + "\n")
		for k, v := range e.props {
			j, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			b.WriteString(k + ": " + string(j) + "\n")
		}
		b.WriteString("---\n")
		write(filepath.Join("entities", e.typ+"s", e.id+".md"), b.String())
	}
	for _, r := range f.relations {
		write(filepath.Join("relations", r[0]+"--"+r[1]+"--"+r[2]+".md"),
			"---\nfrom: "+r[0]+"\nrelation: "+r[1]+"\nto: "+r[2]+"\n---\n")
	}

	t.Setenv("RELA_DEV_USER", "alice")
	if err := relaapp.PrepareProcess(); err != nil {
		t.Fatal(err)
	}
	l, err := relaapp.OpenLocal(t.Context(), localbackend.Opener{}, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	if err := l.Start(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); l.Stop() })
	p := &project{root: root}
	h, err := l.Handler(func(host uihost.Host) uihost.UI {
		p.host = host
		return halyardui.Builder()(host)
	})
	if err != nil {
		t.Fatal(err)
	}
	p.handler = h
	return p
}

func serveGet(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))
	return rec
}

func halyardPage(h http.Handler, path, caps string) *httptest.ResponseRecorder {
	q := url.Values{"path": {path}}
	if caps != "" {
		q.Set("caps", caps)
	}
	return serveGet(h, halyardui.Prefix+"/page?"+q.Encode())
}

// postSubmit posts s with caps and returns the raw answer.
func postSubmit(t *testing.T, h http.Handler, s halyard.Submit, caps string) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, halyardui.Prefix+"/submit?caps="+url.QueryEscape(caps), bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// submit posts s with caps and decodes the outcome.
func submit(t *testing.T, h http.Handler, s halyard.Submit, caps string) *halyard.Outcome {
	t.Helper()
	return decodeOutcome(t, postSubmit(t, h, s, caps))
}

func decodePage(t *testing.T, rec *httptest.ResponseRecorder) *halyard.Page {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("page = %d %s, want 200", rec.Code, rec.Body)
	}
	var p halyard.Page
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return &p
}

func decodeOutcome(t *testing.T, rec *httptest.ResponseRecorder) *halyard.Outcome {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("submit = %d %s, want 200", rec.Code, rec.Body)
	}
	var o halyard.Outcome
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil {
		t.Fatal(err)
	}
	return &o
}

// entryTitle returns the title of the entity page: the label of its
// subject block.
func entryTitle(t *testing.T, p *halyard.Page) string {
	t.Helper()
	for _, b := range p.Blocks {
		if b.ID == "entity" {
			return b.Label
		}
	}
	t.Fatalf("no entity block on %+v", p.Blocks)
	return ""
}

// pageTitle is the title on the entity page at path.
func pageTitle(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	return entryTitle(t, decodePage(t, halyardPage(h, path, entityCaps)))
}

// withoutInputs are blocks without the input blocks of the page's forms.
func withoutInputs(blocks []halyard.Block) []halyard.Block {
	var out []halyard.Block
	for _, b := range blocks {
		if b.Type != baseline.TypeInputV1 {
			out = append(out, b)
		}
	}
	return out
}

func blockByID(p *halyard.Page, id string) *halyard.Block {
	for i := range p.Blocks {
		if p.Blocks[i].ID == id {
			return &p.Blocks[i]
		}
	}
	return nil
}

// streamServer serves h over HTTP for the stream tests. rela's local
// handler refuses a request that arrives through a net/http server, so the
// test server hides that from it; nothing else changes.
func streamServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, nil)))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// openStream opens the Halyard stream of path on srv.
func openStream(t *testing.T, srv *httptest.Server, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		srv.URL+halyardui.Prefix+"/stream?path="+url.QueryEscape(path), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	maps.Copy(req.Header, http.Header{"Accept": {"text/event-stream"}})
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

// frames reads the frame events of an open stream.
func frames(t *testing.T, res *http.Response) <-chan *halyard.Frame {
	t.Helper()
	out := make(chan *halyard.Frame, 16)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
		var event, data string
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "event:"):
				event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				data += strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			case line == "":
				if event == "frame" {
					var f halyard.Frame
					if json.Unmarshal([]byte(data), &f) == nil {
						out <- &f
					}
				}
				event, data = "", ""
			}
		}
	}()
	return out
}

func nextFrame(t *testing.T, c <-chan *halyard.Frame) *halyard.Frame {
	t.Helper()
	select {
	case f, ok := <-c:
		if !ok {
			t.Fatal("stream ended")
		}
		return f
	case <-time.After(5 * time.Second):
		t.Fatal("no frame")
	}
	return nil
}
