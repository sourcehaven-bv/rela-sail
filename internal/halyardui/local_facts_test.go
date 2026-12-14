package halyardui_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	halyard "github.com/vloothuis-lieuwes/halyard/go"

	"github.com/Sourcehaven-BV/rela/pkg/relaserver"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui"
)

// The desktop backend of the other tests applies no ACL, so these tests run
// rela's server with an acl.yaml. relaserver.Main sets process-wide state,
// so it runs in a child process: this test binary with serverProject set.

const serverProject = "RELA_SAIL_TEST_PROJECT"

func TestMain(m *testing.M) {
	if dir := os.Getenv(serverProject); dir != "" {
		os.Exit(relaserver.Main(context.Background(), []string{"rela-sail", "-project", dir,
			"-port", os.Getenv(serverProject + "_PORT"), "-principal-header", "X-Test-User"},
			relaserver.WithUI(halyardui.Builder())))
	}
	os.Exit(m.Run())
}

// aclServer runs rela-sail on files (path to content) and returns its URL
// and its log.
func aclServer(t *testing.T, files map[string]string) (base string, log func() string) {
	t.Helper()
	return aclServerIn(t, t.TempDir(), files)
}

func aclServerIn(t *testing.T, dir string, files map[string]string) (base string, log func() string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	_ = l.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "RELA_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, serverProject+"="+dir, serverProject+"_PORT="+port)
	out, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	log = func() string { b, _ := os.ReadFile(out.Name()); return string(b) }
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-done
		_ = out.Close()
		if t.Failed() {
			t.Logf("server log:\n%s", log())
		}
	})
	base = "http://127.0.0.1:" + port
	for deadline := time.Now().Add(20 * time.Second); ; {
		if c, err := net.Dial("tcp", "127.0.0.1:"+port); err == nil {
			_ = c.Close()
			return base, log
		}
		select {
		case <-done:
			t.Fatal("the server stopped")
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("the server did not start")
		}
	}
}

func as(t *testing.T, user, method, u, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, u, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Test-User", user)
	req.Header.Set("Origin", "http://"+req.URL.Host)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func pageAs(t *testing.T, base, user, path string) (*halyard.Page, string) {
	t.Helper()
	res := as(t, user, http.MethodGet, base+halyardui.Prefix+"/page?"+url.Values{"path": {path}, "caps": {entityCaps}}.Encode(), "")
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%s as %s = %d %s", path, user, res.StatusCode, b)
	}
	var p halyard.Page
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	return &p, string(b)
}

// plain are facts without what decoding keeps, for comparing.
func plain(facts halyard.FactList) []string {
	var out []string
	for _, f := range facts {
		out = append(out, fmt.Sprintf("%s=%s/%s/%s", f.Label, f.Value, f.Raw, f.Tone))
	}
	return out
}

const factsSchema = `version: "1.0"
types:
  task_status:
    values: [open, blocked]
    labels: {blocked: Vastgelopen}
entities:
  task:
    label: Task
    id_prefix: TSK-
    properties:
      title: {type: string, required: true}
      status: {type: task_status}
      due: {type: date}
  project:
    label: Project
    id_prefix: PRJ-
    properties:
      title: {type: string, required: true}
      status: {type: task_status}
relations:
  part_of: {label: part of, from: [task], to: [project]}
`

const factsACL = `roles:
  editor: {read: ["*"], create: ["*"], update: ["*"]}
  viewer:
    read: ["*"]
    visible:
      task: [{field: title}, {field: due}]
      project: [{field: title}]
assignments:
  alice: editor
  bob: viewer
`

const factsEntities = `---
id: %s
type: %s
title: %s
status: blocked
%s---
`

func factsFiles(sail string) map[string]string {
	return map[string]string{
		"schema.yaml": factsSchema, "acl.yaml": factsACL,
		"app.yaml": `app: {name: Test App}
queries:
  tasks: {entity_type: task, facets: [status], anchors: [{relation: part_of}]}
lists:
  projects: {entity_type: project, title: Projects, columns: [{property: title}]}
pages:
  task:
    label: Task
    entity_type: task
    tabs:
      - {id: in, label: Part of, list: projects, scope: {relation: part_of, direction: outgoing}}
` + sail,
		"entities/tasks/TSK-1.md":            fmt.Sprintf(factsEntities, "TSK-1", "task", "One", "due: \"2026-12-03\"\n"),
		"entities/projects/PRJ-1.md":         fmt.Sprintf(factsEntities, "PRJ-1", "project", "Big", ""),
		"relations/TSK-1--part_of--PRJ-1.md": "---\nfrom: TSK-1\nrelation: part_of\nto: PRJ-1\n---\n",
	}
}

const factsSail = `ui:
  sail:
    version: 1
    types:
      task: {facts: [status, due], tones: {status: {blocked: danger}}}
      project: {facts: [title, nope], tones: {status: {blocked: danger}}}
    screens:
      project:
        for: project
        facts: [status]
        badge: status
        tabs:
          - {id: tasks, label: Tasks, show: {query: tasks, via: part_of, as: table}}
`

// Facts and the badge show on every page about the item to a user who may
// read the field. To one who may not, the page has no trace of it.
func TestACL_ItemFacts(t *testing.T) {
	base, log := aclServer(t, factsFiles(factsSail))
	status, due := "Status=Vastgelopen//danger", "Due=Dec 3, 2026/2026-12-03/"
	for _, tc := range []struct {
		path                 string
		alice, bob           []string
		aliceTitle, bobTitle string
	}{
		{"/entity/task/TSK-1", []string{status, due}, []string{due}, "One", "One"},
		{"/p/task/TSK-1", []string{status, due}, []string{due}, "One", "One"},
		{"/entity/project/PRJ-1", []string{"Title=Big//"}, []string{"Title=Big//"}, "Big", "Big"},
		{"/screen/project/PRJ-1", []string{status}, nil, "Big (Vastgelopen)", "Big"},
		{"/screen/project/PRJ-1/tasks", []string{status}, nil, "Big (Vastgelopen)", "Big"},
	} {
		for user, want := range map[string]struct {
			facts []string
			title string
		}{"alice": {tc.alice, tc.aliceTitle}, "bob": {tc.bob, tc.bobTitle}} {
			p, raw := pageAs(t, base, user, tc.path)
			if got := plain(p.Facts); !reflect.DeepEqual(got, want.facts) || p.Title != want.title {
				t.Errorf("%s as %s: title %q, facts %q; want %q, %q", tc.path, user, p.Title, got, want.title, want.facts)
			}
			if user == "bob" && (strings.Contains(raw, "Vastgelopen") || strings.Contains(raw, `"tone":"danger"`)) {
				t.Errorf("%s as bob holds the hidden value or its tone: %s", tc.path, raw)
			}
		}
	}
	if !strings.Contains(log(), `ui.sail.types.project.facts[1]: unknown property`) {
		t.Error("the unknown property is not in the server log")
	}
}

// A write changes the facts and badge of an open page, on a tab that does
// not show the field itself.
func TestACL_ItemFactsFollowChanges(t *testing.T) {
	base, _ := aclServer(t, factsFiles(factsSail))
	c := frames(t, as(t, "alice", http.MethodGet,
		base+halyardui.Prefix+"/stream?path="+url.QueryEscape("/screen/project/PRJ-1/tasks"), ""))
	if f := nextFrame(t, c); f.Page == nil || f.Page.Title != "Big (Vastgelopen)" {
		t.Fatalf("first frame = %+v", f)
	}
	res := as(t, "alice", http.MethodPatch, base+"/api/v1/projects/PRJ-1", `{"properties":{"status":"open"}}`)
	if b, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK {
		t.Fatalf("patch = %d %s", res.StatusCode, b)
	}
	f := nextFrame(t, c)
	if f.Page == nil || f.Page.Title != "Big (Open)" || !reflect.DeepEqual(plain(f.Page.Facts), []string{"Status=Open//"}) {
		t.Fatalf("frame after the write = %+v", f)
	}
}

// Without the settings a page has no facts and its own title.
func TestACL_NoFactsSetting(t *testing.T) {
	sail := strings.NewReplacer("facts: [status, due], ", "", "facts: [title, nope], ", "",
		"        facts: [status]\n        badge: status\n", "").Replace(factsSail)
	base, _ := aclServer(t, factsFiles(sail))
	for path, title := range map[string]string{"/entity/task/TSK-1": "One", "/p/task/TSK-1": "One", "/screen/project/PRJ-1": "Big"} {
		if p, raw := pageAs(t, base, "alice", path); p.Title != title || strings.Contains(raw, `"facts"`) {
			t.Errorf("%s: title %q, page %s", path, p.Title, raw)
		}
	}
}
