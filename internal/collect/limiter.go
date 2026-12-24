package collect

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxRetryAfter caps how long one request waits for a 429 Retry-After. A
// longer hint is returned to the caller as the 429 it is: the fetch fails and
// the next scheduled run tries again instead of blocking a worker for minutes.
const maxRetryAfter = 30 * time.Second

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

// Do sends r after the host slot. A 429 on a body-less request is retried once
// after the server's Retry-After (default 5 s, capped at maxRetryAfter); the
// host's limiter slot is pushed back by the same amount so other workers also
// back off. Second 429s are returned unchanged for the adapter to report.
func (c *politeClient) Do(r *http.Request) (*http.Response, error) {
	if err := c.limiter.Wait(r.Context(), r.URL.Host); err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(r)
	if err != nil || resp.StatusCode != http.StatusTooManyRequests || r.Body != nil {
		return resp, err
	}
	wait, ok := parseRetryAfter(resp.Header.Get("Retry-After"), c.limiter.nowFunc())
	if !ok {
		wait = 5 * time.Second
	}
	if wait > maxRetryAfter {
		return resp, nil
	}
	resp.Body.Close()
	c.limiter.Defer(r.URL.Host, wait)
	if err := c.limiter.Wait(r.Context(), r.URL.Host); err != nil {
		return nil, err
	}
	return c.http.Do(r)
}

// Defer pushes the next free slot of host at least d into the future.
func (l *HostLimiter) Defer(host string, d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if at := l.nowFunc().Add(d); at.After(l.next[host]) {
		l.next[host] = at
	}
}

// parseRetryAfter reads delta-seconds or an HTTP date.
func parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return time.Duration(n) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := t.Sub(now); d > 0 {
			return d, true
		}
		return 0, true
	}
	return 0, false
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

// SetRedirectPolicy installs p as the underlying http.Client's CheckRedirect
// hook, so a consumer (webfetch.Fetcher) can re-validate every redirect hop
// (target URL safety + robots.txt) instead of blindly following redirects.
// It must be called before the client serves requests.
func (c *politeClient) SetRedirectPolicy(p func(req *http.Request, via []*http.Request) error) {
	c.http.CheckRedirect = p
}

// SetTransport installs rt as the underlying http.Client's Transport, so the
// composition root can put cross-cutting dial-time behavior on the production
// client (main.go installs webfetch.PublicTransport(), whose DialContext
// refuses non-public addresses, closing the DNS-rebinding window). collect
// cannot import webfetch itself (webfetch's in-package tests import collect,
// so the import would be a test cycle), hence the setter. It must be called
// before the client serves requests.
func (c *politeClient) SetTransport(rt http.RoundTripper) {
	c.http.Transport = rt
}

// PoliteClient is the exported name of the rate-limited client.
type PoliteClient = politeClient
