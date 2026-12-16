package source

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
)

// DoMultipart sends one file to rela's API as the user, as the part named
// field of a multipart/form-data body, and decodes a 2xx answer into out.
// path follows the rules of [Source.Do]. A non-2xx answer is an
// [*APIError].
func (s *Source) DoMultipart(ctx context.Context, method, path, field, filename string, data []byte, out any) error {
	return s.DoForm(ctx, method, path, nil, []MultipartFile{{Field: field, Name: filename, Data: data}}, out)
}

// MultipartFile is one named file part in a rela API request.
type MultipartFile struct {
	Field, Name string
	Data        []byte
}

// DoForm sends text fields and staged files together as one multipart request.
func (s *Source) DoForm(ctx context.Context, method, path string, fields map[string]string, files []MultipartFile, out any) error {
	if !strings.HasPrefix(path, apiBase) || strings.Contains(path, "/../") || strings.Contains(path, "/./") ||
		strings.HasSuffix(path, "/..") || strings.ContainsAny(path, "\x00\r\n#") {

		return fmt.Errorf("source: refused path %q", path)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := mw.WriteField(key, value); err != nil {
			return err
		}
	}
	for _, f := range files {
		part, err := mw.CreateFormFile(f.Field, f.Name)
		if err != nil {
			return err
		}
		if _, err = part.Write(f.Data); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return fmt.Errorf("source: multipart %s %s: %w", method, path, err)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://rela"+path, &buf)
	if err != nil {
		return fmt.Errorf("source: %s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return s.send(req, method, path, out)
}

// Open sends a GET to rela's API as the user and returns the answer
// unread, for a download the caller streams. path follows the rules of
// [Source.Do]. A non-2xx answer is an [*APIError] and the body is closed.
func (s *Source) Open(ctx context.Context, path string) (*http.Response, error) {
	if !strings.HasPrefix(path, apiBase) || strings.Contains(path, "/../") || strings.Contains(path, "/./") ||
		strings.HasSuffix(path, "/..") || strings.ContainsAny(path, "\x00\r\n#") {

		return nil, fmt.Errorf("source: refused path %q", path)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://rela"+path, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("source: GET %s: %w", path, err)
	}
	res, err := s.rt.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("source: GET %s: %w", path, err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		defer res.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		return nil, problemOf(res.StatusCode, raw)
	}
	return res, nil
}
