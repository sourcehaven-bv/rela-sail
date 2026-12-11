package halyardui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

// Rounds that come faster than the gap rebuild at most once per gap.
func TestLiveBridge_CoalescesRounds(t *testing.T) {
	const gap = 80 * time.Millisecond
	watch := func(ctx context.Context, _ []uihost.LiveSub, round func(context.Context, []string)) error {
		for range 3 {
			round(ctx, []string{"k"})
		}
		<-ctx.Done()
		return nil
	}
	var mu sync.Mutex
	var builds []time.Time
	build := func(context.Context) (pages.Built, error) {
		mu.Lock()
		defer mu.Unlock()
		builds = append(builds, time.Now())
		return pages.Built{}, nil
	}
	b := liveBridge{watch: watch, hub: &server.Hub{}, gap: gap}
	ctx := t.Context()
	started := make(chan error, 1)
	go b.run(ctx, newSlot(), nil, build, started)
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		n := len(builds)
		mu.Unlock()
		if n == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("builds = %d, want 3", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	for i := 1; i < len(builds); i++ {
		if d := builds[i].Sub(builds[i-1]); d < gap-5*time.Millisecond {
			t.Fatalf("rebuild %d came %v after the one before, want at least %v", i, d, gap)
		}
	}
}

// After a configuration change the reload waits for the jitter.
func TestLiveBridge_ReloadJitter(t *testing.T) {
	const jitter = 60 * time.Millisecond
	watch := func(ctx context.Context, _ []uihost.LiveSub, round func(context.Context, []string)) error {
		round(ctx, []string{"k"})
		return uihost.ErrWatchConfigChanged
	}
	b := liveBridge{watch: watch, hub: &server.Hub{}, jitter: func() time.Duration { return jitter }}
	s := newSlot()
	s.start(manifest.Caps{}, nil, nil)
	started := make(chan error, 1)
	begin := time.Now()
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.run(context.Background(), s, nil, func(context.Context) (pages.Built, error) { return pages.Built{}, nil },
			started)
	}()
	<-started
	<-done
	if _, _, err := s.next(); err == nil || time.Since(begin) < jitter {
		t.Fatalf("reload error %v after %v, want one after at least %v", err, time.Since(begin), jitter)
	}
}
