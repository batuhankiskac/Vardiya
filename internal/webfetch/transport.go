package webfetch

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/idna"
)

// dialGuard is the dial-time half of the SSRF defense. The URL validator
// (ValidHTTPURL/publicHost) checks hostnames without resolving them, so a
// hostile hostname can resolve to a public IP at validation time and to a
// private one when the connection is opened (DNS rebinding). dialGuard
// resolves the host itself, at dial time, refuses the dial unless every
// resolved address is public (publicIP, the same check the validator uses),
// and then dials the validated IP literal directly: the resolver is not
// consulted a second time, so the address that was checked is the address
// that gets connected to and there is no window left for rebinding.
type dialGuard struct {
	// lookup resolves a hostname to its addresses; injectable for tests.
	// Production uses the default resolver (see PublicTransport).
	lookup func(ctx context.Context, host string) ([]net.IP, error)
	// dial opens the connection; injectable for tests.
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// proxies holds the dial addresses of the proxies the user configured
	// (see proxyFunc). They may be local: only they are dialed unchecked.
	proxies sync.Map
	// unresolved holds target hosts only the proxy can resolve, so that a
	// network without its own DNS waits for the timeout once per host.
	unresolved sync.Map
}

// proxyLookupTimeout bounds the local lookup of a target reached by proxy.
const proxyLookupTimeout = 2 * time.Second

// proxyFunc wraps an http.Transport Proxy hook. With a proxy the transport
// dials the proxy and never the target, so the guard has to tell them apart:
// the proxy's address is allowed, and the target is checked here instead. A
// target this machine cannot resolve is left to the proxy, which is the only
// one that can (usual in company networks).
func (g *dialGuard) proxyFunc(proxy func(*http.Request) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		p, err := proxy(req)
		if err != nil {
			return nil, err
		}
		if p == nil {
			// The proxy's own address is no target.
			if _, ok := g.proxies.Load(dialAddr(req.URL)); ok {
				return nil, fmt.Errorf("webfetch: refusing to fetch from the proxy address %q", req.URL.Host)
			}
			return nil, nil
		}
		if err := g.checkTarget(req.Context(), req.URL.Hostname()); err != nil {
			return nil, err
		}
		g.proxies.Store(dialAddr(p), true)
		return p, nil
	}
}

// checkTarget refuses a host that is, or resolves to, a non-public address.
func (g *dialGuard) checkTarget(ctx context.Context, host string) error {
	if !publicHost(host) {
		return fmt.Errorf("webfetch: refusing to fetch from %q: not a public address", host)
	}
	if net.ParseIP(host) != nil {
		return nil
	}
	if _, ok := g.unresolved.Load(host); ok {
		return nil
	}
	lctx, cancel := context.WithTimeout(ctx, proxyLookupTimeout)
	defer cancel()
	ips, err := g.lookup(lctx, host)
	if err != nil || len(ips) == 0 {
		// A name server that is busy says nothing about the host: ask again next time.
		var de *net.DNSError
		if ctx.Err() == nil && !(errors.As(err, &de) && de.IsTemporary && !de.IsTimeout) {
			g.unresolved.Store(host, true)
		}
		return ctx.Err()
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return fmt.Errorf("webfetch: refusing to fetch from %q: %s is not a public address", host, ip)
		}
	}
	return nil
}

// dialAddr is the host:port net/http dials for u.
func dialAddr(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443", "socks5": "1080", "socks5h": "1080"}[u.Scheme]
	}
	host := u.Hostname()
	if a, err := idna.Lookup.ToASCII(host); err == nil { // as net/http does before it dials
		host = a
	}
	return net.JoinHostPort(host, port)
}

// DialContext is the http.Transport DialContext hook: it validates every
// address about to be dialed and refuses non-public ones (loopback, RFC1918,
// ULA, link-local, CGNAT, unspecified), for IPv4 and IPv6 alike.
func (g *dialGuard) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if _, ok := g.proxies.Load(addr); ok {
		return g.dial(ctx, network, addr)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("webfetch: bad dial address %q: %w", addr, err)
	}
	if i := strings.IndexByte(host, '%'); i >= 0 { // IPv6 zone: net.ParseIP rejects it
		host = host[:i]
	}
	ips := []net.IP{net.ParseIP(host)}
	if ips[0] == nil {
		// Not an IP literal: resolve here, at dial time, not earlier.
		if ips, err = g.lookup(ctx, host); err != nil {
			return nil, fmt.Errorf("webfetch: resolving %q: %w", host, err)
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("webfetch: %q resolved to no address", host)
		}
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, fmt.Errorf("webfetch: refusing dial to %q: %s is not a public address", host, ip)
		}
	}
	// Dial the validated IP literal, not the hostname: no second resolution
	// can swap the address after the check (that swap is the rebinding attack).
	return g.dialAny(ctx, network, port, ips)
}

// nextAddress is how long an address may stay silent before the next one is
// tried beside it, as net.Dialer does for host names.
const nextAddress = 300 * time.Millisecond

// dialAny connects to the first of ips that answers: networks that announce IPv6
// without a route are common.
func (g *dialGuard) dialAny(ctx context.Context, network, port string, ips []net.IP) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		conn net.Conn
		err  error
	}
	results := make(chan result, len(ips))
	started, pending := 0, 0
	start := func() {
		addr := net.JoinHostPort(ips[started].String(), port)
		started, pending = started+1, pending+1
		go func() {
			c, err := g.dial(ctx, network, addr)
			results <- result{c, err}
		}()
	}
	start()
	wait := time.NewTicker(nextAddress)
	defer wait.Stop()
	var errs []error
	for pending > 0 {
		select {
		case r := <-results:
			pending--
			if r.err == nil {
				go func(n int) { // the late ones
					for range n {
						if l := <-results; l.err == nil {
							l.conn.Close()
						}
					}
				}(pending)
				return r.conn, nil
			}
			errs = append(errs, r.err)
			if started < len(ips) {
				start()
			}
		case <-wait.C:
			if started < len(ips) {
				start()
			}
		}
	}
	return nil, errors.Join(errs...)
}

// PublicTransport returns an *http.Transport equivalent to
// http.DefaultTransport except that every connection goes through the
// dial-time public-address guard (dialGuard), closing the DNS-rebinding
// window that hostname-only validation leaves open. collect installs it on
// every client it builds (newPoliteClient), so the collector's own client,
// the page client and the cmd dev tools all carry the guard. A proxy from the
// environment (HTTPS_PROXY) is used as usual and may have a local address.
func PublicTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	g := &dialGuard{
		lookup: func(ctx context.Context, host string) ([]net.IP, error) {
			return net.DefaultResolver.LookupIP(ctx, "ip", host)
		},
		dial: d.DialContext,
	}
	t.DialContext = g.DialContext
	t.Proxy = g.proxyFunc(t.Proxy)
	return t
}
