package halyardui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

// A live rebuild runs on the watch's round context, not the stream's. It
// still builds in the language of the request that opened the stream.
func TestLiveRebuild_KeepsLanguage(t *testing.T) {
	const path = "/entity/ticket/TKT-1"
	rela := &fakeRela{title: "one"}
	rounds := make(chan struct{})
	watch := func(ctx context.Context, _ []uihost.LiveSub, round func(context.Context, []string)) error {
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-rounds:
				rctx, cancel := context.WithCancel(context.Background())
				round(rctx, []string{"entity"})
				cancel()
			}
		}
	}
	p := newTestProvider(t, rela, &fakeWatch{})
	p.live.watch = watch
	ctx, cancel := context.WithCancel(pages.WithAcceptLanguage(withSlot(context.Background(), newSlot()), "nl"))
	defer cancel()
	first, err := p.Page(ctx, path, manifest.Caps{})
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan error, 1)
	go func() { _, err := p.Topics(ctx, path); started <- err }()
	rounds <- struct{}{}
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	rela.set("two", nil)
	rounds <- struct{}{}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		page, err := p.Page(ctx, path, manifest.Caps{})
		if err != nil {
			t.Fatal(err)
		}
		if page.Position != first.Position {
			b, _ := json.Marshal(page)
			if !strings.Contains(string(b), "Toevoegen aan stapel") {
				t.Fatalf("rebuilt page is not Dutch: %s", b)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the stream saw no change")
}
