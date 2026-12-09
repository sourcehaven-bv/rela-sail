package pages

import (
	"context"
	"sync"
	"time"

	"github.com/vloothuis-lieuwes/halyard/go/server"
)

// principalKey is the context key of the principal key the provider puts
// on each operation's context.
type principalKey struct{}

// WithPrincipal returns ctx carrying key, the key of the principal of the
// operation (uihost.Host.StreamKey). Tokens the pages hand out, such as
// upload ids and proposal ids, are bound to it.
func WithPrincipal(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, principalKey{}, key)
}

// principalOf is the principal key on ctx, "" for none.
func principalOf(ctx context.Context) string {
	k, _ := ctx.Value(principalKey{}).(string)
	return k
}

// tokenTTL is how long a stored token lives unused.
const tokenTTL = time.Hour

// maxTokens caps the tokens one store holds; the oldest go first.
const maxTokens = 4096

// tokenStore keeps values under random ids bound to an owner, for an hour
// after their last use. It is safe for concurrent use.
type tokenStore[V any] struct {
	mu  sync.Mutex
	m   map[string]tokenEntry[V]
	now func() time.Time
}

type tokenEntry[V any] struct {
	owner   string
	value   V
	expires time.Time
}

func (t *tokenStore[V]) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}

// put stores v for owner and returns its new id.
func (t *tokenStore[V]) put(owner string, v V) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock()
	if t.m == nil {
		t.m = map[string]tokenEntry[V]{}
	}
	var oldest string
	for id, e := range t.m {
		if !now.Before(e.expires) {
			delete(t.m, id)
			continue
		}
		if oldest == "" || e.expires.Before(t.m[oldest].expires) {
			oldest = id
		}
	}
	if len(t.m) >= maxTokens && oldest != "" {
		delete(t.m, oldest)
	}
	id := server.NewUploadID()
	t.m[id] = tokenEntry[V]{owner: owner, value: v, expires: now.Add(tokenTTL)}
	return id
}

// get returns the value of id when it exists, has not expired and belongs
// to owner, and extends its life.
func (t *tokenStore[V]) get(owner, id string) (V, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var zero V
	e, ok := t.m[id]
	now := t.clock()
	if !ok || e.owner != owner || !now.Before(e.expires) {
		return zero, false
	}
	e.expires = now.Add(tokenTTL)
	t.m[id] = e
	return e.value, true
}

// drop removes id when it belongs to owner.
func (t *tokenStore[V]) drop(owner, id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e, ok := t.m[id]; ok && e.owner == owner {
		delete(t.m, id)
	}
}

// takeValue removes an unexpired entry of owner whose value is v and
// reports whether there was one.
func takeValue(t *tokenStore[string], owner, v string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock()
	for id, e := range t.m {
		if e.owner == owner && e.value == v && now.Before(e.expires) {
			delete(t.m, id)
			return true
		}
	}
	return false
}
