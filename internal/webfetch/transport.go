package webfetch

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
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
}

// DialContext is the http.Transport DialContext hook: it validates every
// address about to be dialed and refuses non-public ones (loopback, RFC1918,
// ULA, link-local, CGNAT, unspecified), for IPv4 and IPv6 alike.
func (g *dialGuard) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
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
	return g.dial(ctx, network, net.JoinHostPort(ips[0].String(), port))
}

// PublicTransport returns an *http.Transport equivalent to
// http.DefaultTransport except that every connection goes through the
// dial-time public-address guard (dialGuard), closing the DNS-rebinding
// window that hostname-only validation leaves open. It is exported so the
// composition root can install it on the production HTTP clients webfetch
// fetches with: those clients are built in internal/collect, which cannot
// import webfetch (webfetch's in-package tests import collect, so the import
// would be a test cycle), hence wiring happens where both are visible.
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
	return t
}
