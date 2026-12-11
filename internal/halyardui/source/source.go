// Package source reads and writes rela through its REST API. It sends every
// request through an [http.RoundTripper], which in the Halyard UI is
// uihost.Host.API: the in-process loopback that serves /api/v1 for the
// identity the request's context carries. So every read and write is gated
// by rela's ACL, as if the user had called the API.
package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	v1 "github.com/Sourcehaven-BV/rela/pkg/apiwire/v1"
)

// maxAnswer caps an answer body the Source decodes.
const maxAnswer = 32 << 20

// apiBase is the prefix of every path the Source requests.
const apiBase = "/api/v1/"

// Source is a typed client of rela's REST API.
type Source struct {
	rt http.RoundTripper
}

// New returns a Source over rt. Nil: rejected, because every call would
// fail.
func New(rt http.RoundTripper) (*Source, error) {
	if rt == nil {
		return nil, errors.New("source.New: nil RoundTripper")
	}
	return &Source{rt: rt}, nil
}

// Read selects the world and the read instant of a call. The zero value
// reads the default world now.
type Read struct {
	World string
	AsOf  string
}

func (r Read) query() url.Values {
	q := url.Values{}
	if r.World != "" {
		q.Set("world", r.World)
	}
	if r.AsOf != "" {
		q.Set("as_of", r.AsOf)
	}
	return q
}

// Patch is a partial update of one entity's properties. Properties holds
// text values only: a page offers edits only for string, enum and custom
// type properties, whose stored value is the text itself.
type Patch struct {
	Properties map[string]string
	// Preconditions maps a property name to the version token the user saw.
	Preconditions map[string]string
	Read          Read
}

// APIError is a refusal from rela: the status and the problem+json body.
type APIError struct {
	Status    int
	Code      string
	Title     string
	Detail    string
	Conflicts *v1.FieldConflicts
	Errors    []v1.FieldError
}

func (p *APIError) Error() string {
	return fmt.Sprintf("rela answered %d %s", p.Status, p.Code)
}

// AsAPIError returns the [APIError] in err's chain, or nil.
func AsAPIError(err error) *APIError {
	var p *APIError
	if errors.As(err, &p) {
		return p
	}
	return nil
}

// EntityPath is the GET path of entity id of the type whose plural is
// plural, as the live subscriptions of uihost.Host.Watch take it.
func EntityPath(plural, id string, rd Read) string {
	return pathWith(apiBase+url.PathEscape(plural)+"/"+url.PathEscape(id), rd.query())
}

// Schema reads the metamodel.
func (s *Source) Schema(ctx context.Context) (*v1.Schema, error) {
	var out v1.Schema
	if err := s.do(ctx, http.MethodGet, apiBase+"_schema", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Entity reads one entity by the plural of its type and its address.
func (s *Source) Entity(ctx context.Context, plural, id string, rd Read) (*v1.Entity, error) {
	var out v1.Entity
	if err := s.do(ctx, http.MethodGet, EntityPath(plural, id, rd), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PatchEntity updates the properties p names and returns the entity as
// stored, with rela's warnings.
func (s *Source) PatchEntity(ctx context.Context, plural, id string, p Patch) (*v1.Entity, error) {
	body := struct {
		Properties    map[string]string `json:"properties,omitempty"`
		Preconditions *v1.Preconditions `json:"preconditions,omitempty"`
	}{Properties: p.Properties}
	if len(p.Preconditions) > 0 {
		body.Preconditions = &v1.Preconditions{Properties: p.Preconditions}
	}
	var out v1.Entity
	if err := s.do(ctx, http.MethodPatch, EntityPath(plural, id, p.Read), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Do sends one request to rela's API as the user and decodes a 2xx answer
// into out (nil: the body is discarded). path must start with /api/v1/ and
// be built from parsed parts with [url.PathEscape]; Do refuses any other
// path, so the loopback never serves a path a client chose. A non-2xx
// answer is an [*APIError].
func (s *Source) Do(ctx context.Context, method, path string, in, out any) error {
	if !strings.HasPrefix(path, apiBase) || strings.Contains(path, "/../") || strings.Contains(path, "/./") ||
		strings.HasSuffix(path, "/..") || strings.ContainsAny(path, "\x00\r\n#") {

		return fmt.Errorf("source: refused path %q", path)
	}
	return s.do(ctx, method, path, in, out)
}

// PathWith joins p and the encoded q.
func PathWith(p string, q url.Values) string { return pathWith(p, q) }

func pathWith(p string, q url.Values) string {
	if len(q) == 0 {
		return p
	}
	return p + "?" + q.Encode()
}

func (s *Source) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader = http.NoBody
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("source: encode %s %s: %w", method, path, err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://rela"+path, body)
	if err != nil {
		return fmt.Errorf("source: %s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return s.send(req, method, path, out)
}

// send sends req and decodes a 2xx answer into out.
func (s *Source) send(req *http.Request, method, path string, out any) error {
	res, err := s.rt.RoundTrip(req)
	if err != nil {
		return fmt.Errorf("source: %s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return fmt.Errorf("source: read %s %s: %w", method, path, err)
	}
	if len(raw) > maxAnswer {
		return fmt.Errorf("source: %s %s: answer exceeds %d bytes", method, path, maxAnswer)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return problemOf(res.StatusCode, raw)
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("source: decode %s %s: %w", method, path, err)
	}
	return nil
}

func problemOf(status int, raw []byte) *APIError {
	var e v1.Error
	_ = json.Unmarshal(raw, &e)
	code := e.Type[strings.LastIndex(e.Type, "/")+1:]
	return &APIError{
		Status: status, Code: code, Title: e.Title, Detail: e.Detail,
		Conflicts: e.Conflicts, Errors: e.Errors,
	}
}
