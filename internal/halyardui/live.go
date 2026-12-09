package halyardui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"slices"
	"sync"
	"time"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
	"github.com/vloothuis-lieuwes/halyard/go/domain/manifest"
	"github.com/vloothuis-lieuwes/halyard/go/server"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"

	"github.com/Sourcehaven-BV/rela-sail/internal/halyardui/pages"
)

// Live pacing (design section 7).
const (
	// roundGap is the least time between two rebuilds of one stream. A
	// burst of writes then wakes each page once per gap.
	roundGap = 250 * time.Millisecond
	// reloadJitter is the most a stream waits before it sends the reload
	// frame after a configuration change, so every client does not
	// reconnect at the same moment.
	reloadJitter = 2 * time.Second
)

// liveBridge turns Host.Watch rounds into wake-ups of one Halyard stream.
type liveBridge struct {
	watch func(ctx context.Context, subs []uihost.LiveSub, round func(ctx context.Context, keys []string)) error
	hub   *server.Hub
	// gap is the least time between two rebuilds; zero rebuilds at once.
	gap time.Duration
	// jitter returns the wait before the reload frame after a
	// configuration change; nil waits not at all.
	jitter func() time.Duration
}

// newLiveBridge is the bridge with the pacing of design section 7.
func newLiveBridge(watch func(context.Context, []uihost.LiveSub, func(context.Context, []string)) error,
	hub *server.Hub) liveBridge {
	return liveBridge{watch: watch, hub: hub, gap: roundGap, jitter: func() time.Duration {
		return time.Duration(mrand.Int64N(int64(reloadJitter))) //nolint:gosec // spreads reconnects; not a secret
	}}
}

// wait sleeps for d or until ctx ends, and reports whether ctx is still
// live.
func wait(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

var errSubsChanged = fmt.Errorf("%w: the page's live subscriptions changed", server.ErrReload)

// run watches subs until ctx ends. Each round rebuilds the page with the
// round's context, parks it in s and wakes the stream, which then diffs it
// against the page it sent. started gets nil after the first round, or the
// error of a watch that ends before it. A watch that ends with an error
// parks it, so the stream sends a reload frame; see watchEnded.
func (b liveBridge) run(ctx context.Context, s *slot, subs []uihost.LiveSub,
	build func(context.Context) (pages.Built, error), started chan<- error) {
	first := true
	var last time.Time
	err := b.watch(ctx, subs, func(rctx context.Context, _ []string) {
		// Coalesce: a round that comes within gap of the last rebuild
		// waits out the rest of it. Rounds that arrive meanwhile wait in
		// the watch and are taken as one when this one returns.
		if !first && !wait(rctx, time.Until(last.Add(b.gap))) {
			return
		}
		last = time.Now()
		built, err := build(rctx)
		if err == nil && !slices.Equal(built.Live, subs) {
			err = errSubsChanged
		}
		s.park(built.Page, err)
		b.hub.Notify(s.topic)
		if first {
			first = false
			started <- nil
		}
	})
	if first {
		if err == nil {
			err = ctx.Err()
		}
		started <- fmt.Errorf("halyardui: live watch: %w", err)
		return
	}
	if err != nil {
		if errors.Is(err, uihost.ErrWatchConfigChanged) && b.jitter != nil && !wait(ctx, b.jitter()) {
			return
		}
		s.park(nil, watchEnded(err))
		b.hub.Notify(s.topic)
	}
}

// watchEnded is the error a stream ends on after its watch ended with err.
// An expired credential or a changed configuration is a normal end, so it
// is [server.ErrReload], which the binding answers with a quiet reload.
func watchEnded(err error) error {
	if errors.Is(err, uihost.ErrWatchExpired) || errors.Is(err, uihost.ErrWatchConfigChanged) {
		return fmt.Errorf("%w: %w", server.ErrReload, err)
	}
	return fmt.Errorf("halyardui: live watch ended: %w", err)
}

// slot is the live state of one stream. The stream's goroutine reads it
// through provider.Page; the watch goroutine parks rebuilt pages in it.
type slot struct {
	topic string

	mu      sync.Mutex
	started bool
	caps    manifest.Caps
	subs    []uihost.LiveSub
	last    *halyard.Page
	parked  *halyard.Page
	err     error
}

func newSlot() *slot { return &slot{topic: "s:" + rand.Text()} }

type slotKey struct{}

func withSlot(ctx context.Context, s *slot) context.Context {
	return context.WithValue(ctx, slotKey{}, s)
}

func slotFrom(ctx context.Context) *slot {
	s, _ := ctx.Value(slotKey{}).(*slot)
	return s
}

func (s *slot) start(caps manifest.Caps, subs []uihost.LiveSub, page *halyard.Page) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started, s.caps, s.subs, s.last = true, caps, subs, page
}

// watchArgs returns what the first build left for the watch; ok is false
// before it.
func (s *slot) watchArgs() (subs []uihost.LiveSub, caps manifest.Caps, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subs, s.caps, s.started
}

// next returns the parked page or error, else the last page sent. ok is
// false before the first build. An error stays parked: the stream ends on
// it.
func (s *slot) next() (*halyard.Page, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case !s.started:
		return nil, false, nil
	case s.err != nil:
		return nil, true, s.err
	case s.parked != nil:
		s.last, s.parked = s.parked, nil
	}
	return s.last, true, nil
}

func (s *slot) park(page *halyard.Page, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return
	}
	s.parked, s.err = page, err
}
