package source

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// recorder answers every request with status and body and keeps the last
// request and its body.
type recorder struct {
	status int
	body   string
	err    error
	req    *http.Request
	sent   string
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.req = req
	b, _ := io.ReadAll(req.Body)
	r.sent = string(b)
	if r.err != nil {
		return nil, r.err
	}
	return &http.Response{StatusCode: r.status, Body: io.NopCloser(strings.NewReader(r.body))}, nil
}

func TestNew_RejectsNil(t *testing.T) {
	if _, err := New(nil); err == nil {
		t.Fatal("New(nil) = nil error")
	}
}

func TestEntity_ForwardsWorldAndAsOf(t *testing.T) {
	tests := []struct {
		name string
		rd   Read
		want string
	}{
		{"default", Read{}, "/api/v1/tickets/TKT%2F1"},
		{"world", Read{World: "draft"}, "/api/v1/tickets/TKT%2F1?world=draft"},
		{"both", Read{World: "w", AsOf: "2026-01-01T00:00:00Z"}, "/api/v1/tickets/TKT%2F1?as_of=2026-01-01T00%3A00%3A00Z&world=w"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rt := &recorder{status: http.StatusOK, body: `{"id":"TKT/1","type":"ticket"}`}
			s, _ := New(rt)
			e, err := s.Entity(context.Background(), "tickets", "TKT/1", tc.rd)
			if err != nil || e.ID != "TKT/1" {
				t.Fatalf("Entity = %+v %v", e, err)
			}
			if got := rt.req.URL.RequestURI(); got != tc.want {
				t.Errorf("request = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestPatchEntity_Body(t *testing.T) {
	rt := &recorder{status: http.StatusOK, body: `{"id":"TKT-1","warnings":[{"code":"c","path":"/properties/title"}]}`}
	s, _ := New(rt)
	e, err := s.PatchEntity(context.Background(), "tickets", "TKT-1", Patch{
		Properties: map[string]string{"title": "x"}, Preconditions: map[string]string{"title": "v1"},
		Read: Read{World: "w"},
	})
	if err != nil || len(e.Warnings) != 1 {
		t.Fatalf("PatchEntity = %+v %v", e, err)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(rt.sent), &sent); err != nil {
		t.Fatal(err)
	}
	if rt.req.Method != http.MethodPatch || rt.req.URL.RequestURI() != "/api/v1/tickets/TKT-1?world=w" ||
		rt.req.Header.Get("Content-Type") != "application/json" {

		t.Errorf("request = %s %s", rt.req.Method, rt.req.URL)
	}
	if rt.sent != `{"properties":{"title":"x"},"preconditions":{"properties":{"title":"v1"}}}` {
		t.Errorf("body = %s", rt.sent)
	}
}

func TestDo_Errors(t *testing.T) {
	tests := []struct {
		name     string
		rt       *recorder
		status   int
		code     string
		conflict bool
	}{
		{"problem", &recorder{status: http.StatusPreconditionFailed,
			body: `{"type":"https://rela.dev/errors/precondition_failed","title":"Stale","conflicts":{"properties":{"title":{}}}}`},
			http.StatusPreconditionFailed, "precondition_failed", true},
		{"not json", &recorder{status: http.StatusBadGateway, body: "oops"}, http.StatusBadGateway, "", false},
		{"transport", &recorder{err: errors.New("down")}, 0, "", false},
		{"bad answer", &recorder{status: http.StatusOK, body: "{"}, 0, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := New(tc.rt)
			_, err := s.Schema(context.Background())
			if err == nil {
				t.Fatal("Schema = nil error")
			}
			p := AsAPIError(err)
			if tc.status == 0 {
				if p != nil {
					t.Fatalf("error %v is a problem", err)
				}
				return
			}
			if p == nil || p.Status != tc.status || p.Code != tc.code || (p.Conflicts != nil) != tc.conflict {
				t.Fatalf("problem = %+v, want %d %q", p, tc.status, tc.code)
			}
			if !strings.Contains(p.Error(), "rela answered") {
				t.Errorf("Error() = %q", p.Error())
			}
		})
	}
}

func TestDo_AnswerCap(t *testing.T) {
	rt := &recorder{status: http.StatusOK, body: strings.Repeat(" ", maxAnswer+1)}
	s, _ := New(rt)
	if _, err := s.Schema(context.Background()); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized answer = %v, want the cap error", err)
	}
}

func TestDoFormRepeatedFileParts(t *testing.T) {
	r := &recorder{status: 201}
	s, err := New(r)
	if err != nil {
		t.Fatal(err)
	}
	files := []MultipartFile{{Field: "file:proof", Name: "one.txt", Data: []byte("one")}, {Field: "file:proof", Name: "two.txt", Data: []byte("two")}}
	if err := s.DoForm(t.Context(), "POST", "/api/v1/tickets/T-1/_channels/chat/messages", map[string]string{"message": "{}"}, files, nil); err != nil {
		t.Fatal(err)
	}
	r.req.Body = io.NopCloser(strings.NewReader(r.sent))
	if err := r.req.ParseMultipartForm(1024); err != nil {
		t.Fatal(err)
	}
	defer r.req.MultipartForm.RemoveAll()
	parts := r.req.MultipartForm.File["file:proof"]
	if r.req.FormValue("message") != "{}" || len(parts) != 2 || parts[0].Filename != "one.txt" || parts[1].Filename != "two.txt" {
		t.Fatal(r.sent)
	}
}
