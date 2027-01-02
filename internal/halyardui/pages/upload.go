package pages

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"

	halyard "github.com/sourcehaven-bv/halyard/go"
	"github.com/sourcehaven-bv/halyard/go/server"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/source"
)

// MaxUpload caps one uploaded file. rela applies its own, usually lower,
// attachment limits when the file is attached.
const MaxUpload = 25 << 20

// staged is an uploaded file waiting for the submit that attaches it.
type staged struct {
	name string
	data []byte
}

// Limits of the staged files, which rela holds in memory until a submit
// attaches them. A full store refuses new uploads; it never evicts a file.
const (
	maxStagedPerOwner      = 10
	maxStagedBytesPerOwner = 32 << 20
)

// maxStagedBytes caps the bytes of all staged files. A variable for tests.
var maxStagedBytes int64 = 256 << 20

// uploads holds staged files, bound to the principal that uploaded them,
// for an hour.
var uploads = &stagedStore{}

// stagedStore is a [tokenStore] of staged files with caps per owner (count
// and bytes) and on the bytes of all owners. The check and the insert run
// under one lock, so concurrent uploads cannot pass the caps together.
type stagedStore struct {
	tokenStore[staged]
}

// roomLocked reports whether owner may stage one more file of size bytes.
// It drops expired files first. The caller holds s.mu.
func (s *stagedStore) roomLocked(owner string, size int64) error {
	if owner == "" {
		return server.ErrForbidden
	}
	now := s.clock()
	var mine int
	var mineBytes, bytes int64
	for id, e := range s.m {
		if !now.Before(e.expires) {
			delete(s.m, id)
			continue
		}
		n := int64(len(e.value.data))
		if e.owner == owner {
			mine++
			mineBytes += n
		}
		bytes += n
	}
	if mine >= maxStagedPerOwner || mineBytes+size > maxStagedBytesPerOwner || bytes+size > maxStagedBytes {
		return server.ErrTooManyUploads
	}
	return nil
}

// room reports whether owner may stage one more file of up to size bytes.
func (s *stagedStore) room(owner string, size int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.roomLocked(owner, size)
}

// stage checks room and stores f for owner in one critical section.
func (s *stagedStore) stage(owner string, f staged) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.roomLocked(owner, int64(len(f.data))); err != nil {
		return "", err
	}
	if s.m == nil {
		s.m = map[string]tokenEntry[staged]{}
	}
	id := server.NewUploadID()
	s.m[id] = tokenEntry[staged]{owner: owner, value: f, expires: s.clock().Add(tokenTTL)}
	return id, nil
}

// AuthorizeUpload runs before rela reads an upload body (core 11.1): the
// caller must be a named principal with room for one more file. The size
// is the declared Content-Length; the binding refuses one over MaxUpload
// before this runs, and Upload checks the real size again.
func AuthorizeUpload(ctx context.Context, size int64) error {
	if isViewer(ctx) {
		return server.ErrForbidden
	}
	if size < 0 || size > MaxUpload {
		size = 0
	}
	return uploads.room(principalOf(ctx), size)
}

// multipartAPI is the part of the backend that sends a file to rela.
type multipartAPI interface {
	DoMultipart(ctx context.Context, method, path, field, filename string, data []byte, out any) error
}

// Upload is the rela side of core uploads (spec 11.1): it keeps the file
// for the principal on ctx and returns its upload id. The file reaches rela
// only when a form submit attaches it, as the user, through rela's
// attachments API, where rela's size and type limits and its scanner apply.
// name and contentType come from the client and are not trusted: rela
// sniffs the type itself.
func Upload(ctx context.Context, name, _ string, body io.Reader, size int64) (string, error) {
	if isViewer(ctx) {
		return "", server.ErrForbidden
	}
	if size > MaxUpload {
		return "", server.ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(body, MaxUpload+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxUpload {
		return "", server.ErrTooLarge
	}
	if name == "" {
		name = "file"
	}
	return uploads.stage(principalOf(ctx), staged{name: name, data: data})
}

// checkUploads refuses a submit whose file inputs name an upload id that is
// unknown, expired or of another principal, all with the same problem.
func checkUploads(ctx context.Context, subject string, files map[string]string) *halyard.Outcome {
	owner := principalOf(ctx)
	for prop, id := range files {
		if _, ok := uploads.get(owner, id); !ok {
			return Refused(halyard.Problem{Code: halyard.CodeInvalid, Path: "/values/" + inFile + prop,
				Subject: subject, Detail: T(ctx, "The upload is not available. Upload the file again.")})
		}
	}
	return nil
}

// attach attaches the staged files of w to entity addr, as the user. A
// failure after the entity was written is a warning on a stored outcome.
func (fc *formCtx) attach(ctx context.Context, s *halyard.Submit, addr string, w formWrite) *halyard.Outcome {
	if len(w.files) == 0 {
		return nil
	}
	owner := principalOf(ctx)
	out := &halyard.Outcome{Outcome: halyard.Stored}
	for prop, id := range w.files {
		err := putAttachment(ctx, fc.in.API, fc.def.Plural, addr, prop, owner, id)
		if err == nil {
			continue
		}
		detail := Tf(fc.in, "The file was not attached: %s.", attachReason(err))
		out.Warnings = append(out.Warnings, halyard.Problem{Code: halyard.CodeInvalid,
			Path: "/values/" + inFile + prop, Subject: s.Subject, Detail: detail})
	}
	if len(out.Warnings) == 0 {
		return nil
	}
	return out
}

// errUploadGone is the error of putAttachment for an upload id that is
// unknown, expired or of another principal.
var errUploadGone = errors.New("the upload expired")

// putAttachment attaches the file owner staged as upload id to property
// prop of entity addr, as the user, and drops it from the store.
func putAttachment(ctx context.Context, api API, plural, addr, prop, owner, id string) error {
	mp, ok := api.(multipartAPI)
	if !ok {
		return errors.New("uploads are not available")
	}
	f, found := uploads.get(owner, id)
	if !found {
		return errUploadGone
	}
	path := entityAPIPath(plural, addr) + "/_attachments/" + url.PathEscape(prop)
	if err := mp.DoMultipart(ctx, http.MethodPut, path, "file", f.name, f.data, nil); err != nil {
		return err
	}
	uploads.drop(owner, id)
	return nil
}

// attachReason is the reason rela gave for refusing an attachment, as the
// SPA words it.
func attachReason(err error) string {
	if a := source.AsAPIError(err); a != nil {
		switch a.Status {
		case http.StatusRequestEntityTooLarge:
			return "too large"
		case http.StatusConflict:
			return "at the maximum number of files"
		case http.StatusForbidden:
			return "not permitted"
		}
		if a.Detail != "" {
			return a.Detail
		}
		if a.Title != "" {
			return a.Title
		}
	}
	return "upload failed"
}
