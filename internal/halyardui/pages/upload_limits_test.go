package pages

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/vloothuis-lieuwes/halyard/go/server"
)

// Staged files are bounded per owner and in bytes, refused rather than
// evicted, and never stored for an empty owner.
func TestUploadStagingLimits(t *testing.T) {
	old := uploads
	t.Cleanup(func() { uploads = old })
	uploads = &stagedStore{}
	ann := WithPrincipal(context.Background(), "user:ann")
	bob := WithPrincipal(context.Background(), "user:bob")
	for i := range maxStagedPerOwner {
		if _, err := Upload(ann, "a.txt", "", strings.NewReader("x"), 1); err != nil {
			t.Fatalf("upload %d: %v", i, err)
		}
	}
	if _, err := Upload(ann, "a.txt", "", strings.NewReader("x"), 1); !errors.Is(err, server.ErrTooManyUploads) {
		t.Fatalf("upload over the owner cap = %v", err)
	}
	if err := AuthorizeUpload(ann, 1); !errors.Is(err, server.ErrTooManyUploads) {
		t.Fatalf("authorize over the owner cap = %v", err)
	}
	if err := AuthorizeUpload(bob, 1); err != nil {
		t.Fatalf("another owner keeps room: %v", err)
	}
	oldBudget := maxStagedBytes
	t.Cleanup(func() { maxStagedBytes = oldBudget })
	maxStagedBytes = 100
	if err := AuthorizeUpload(bob, 95); !errors.Is(err, server.ErrTooManyUploads) {
		t.Fatalf("authorize over the byte budget = %v", err)
	}
	carl := WithPrincipal(context.Background(), "user:carl")
	_ = carl
	if err := uploads.room("user:carl", maxStagedBytesPerOwner+1); !errors.Is(err, server.ErrTooManyUploads) {
		t.Fatalf("authorize over the owner byte cap = %v", err)
	}
	if err := AuthorizeUpload(context.Background(), 1); !errors.Is(err, server.ErrForbidden) {
		t.Fatalf("authorize without a principal = %v", err)
	}
}

// Concurrent uploads of one owner never pass the owner's count cap.
func TestUploadStagingConcurrent(t *testing.T) {
	old := uploads
	t.Cleanup(func() { uploads = old })
	uploads = &stagedStore{}
	dan := WithPrincipal(context.Background(), "user:dan")
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			_, _ = Upload(dan, "d.txt", "", strings.NewReader("x"), 1)
		})
	}
	wg.Wait()
	uploads.mu.Lock()
	n := len(uploads.m)
	uploads.mu.Unlock()
	if n != maxStagedPerOwner {
		t.Fatalf("staged %d files, want %d", n, maxStagedPerOwner)
	}
}
