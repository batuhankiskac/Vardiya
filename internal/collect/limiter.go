package collect

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// HostLimiter enforces a minimum interval between requests to the same host.
// Reservations are handed out in order: each caller reserves the next free
// slot for its host and sleeps until it, so concurrent workers hitting one
// host are spaced out instead of bursting.
type HostLimiter struct {
	mu       sync.Mutex
	next     map[string]time.Time
	Default  time.Duration
	PerHost  map[string]time.Duration
	nowFunc  func() time.Time
	sleepCtx func(ctx context.Context, d time.Duration) error
}

// NewHostLimiter returns a limiter with the given default interval.
func NewHostLimiter(def time.Duration, perHost map[string]time.Duration) *HostLimiter {
	if perHost == nil {
		perHost = map[string]time.Duration{}
	}
	return &HostLimiter{next: map[string]time.Time{}, Default: def, PerHost: perHost, nowFunc: time.Now, sleepCtx: sleepCtx}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (l *HostLimiter) interval(host string) time.Duration {
	if d, ok := l.PerHost[host]; ok {
		return d
	}
	return l.Default
}

// Reserve returns how long the caller must wait before hitting host, and
// books that slot.
func (l *HostLimiter) Reserve(host string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.nowFunc()
	slot := l.next[host]
	if slot.Before(now) {
		slot = now
	}
	l.next[host] = slot.Add(l.interval(host))
	return slot.Sub(now)
}

// Wait blocks until the caller may send a request to host.
func (l *HostLimiter) Wait(ctx context.Context, host string) error {
	return l.sleepCtx(ctx, l.Reserve(host))
}

// politeClient is the sources.Doer used in production: it waits on the
// limiter and sets the User-Agent required by the spec on every request.
type politeClient struct {
	http      *http.Client
	limiter   *HostLimiter
	userAgent string
}

func (c *politeClient) Do(r *http.Request) (*http.Response, error) {
	if err := c.limiter.Wait(r.Context(), r.URL.Host); err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", c.userAgent)
	return c.http.Do(r)
}

// NewPoliteClient returns the production HTTP client: per-host rate limit
// (perHost overrides minInterval) and the Vardiya User-Agent on every request.
func NewPoliteClient(minInterval time.Duration, perHost map[string]time.Duration, timeout time.Duration) *PoliteClient {
	return &PoliteClient{
		http:      &http.Client{Timeout: timeout},
		limiter:   NewHostLimiter(minInterval, perHost),
		userAgent: UserAgent,
	}
}

// PoliteClient is the exported name of the rate-limited client.
type PoliteClient = politeClient
