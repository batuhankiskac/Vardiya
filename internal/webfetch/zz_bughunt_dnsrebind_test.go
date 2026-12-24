package webfetch

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// fakeConn is a net.Conn that records the address it was "dialed" with; no
// network is involved anywhere in these tests.
type fakeConn struct{ addr string }

func (c *fakeConn) Read(b []byte) (int, error)       { return 0, errors.New("fake conn") }
func (c *fakeConn) Write(b []byte) (int, error)      { return len(b), nil }
func (c *fakeConn) Close() error                     { return nil }
func (c *fakeConn) LocalAddr() net.Addr              { return nil }
func (c *fakeConn) RemoteAddr() net.Addr             { return nil }
func (c *fakeConn) SetDeadline(time.Time) error      { return nil }
func (c *fakeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *fakeConn) SetWriteDeadline(time.Time) error { return nil }

// newFakeGuard builds a dialGuard whose resolver and dialer are fakes. lookup
// may be nil for tests that must never resolve (IP literals); dialed collects
// every address the guard actually dialed.
func newFakeGuard(lookup func(ctx context.Context, host string) ([]net.IP, error), dialed *[]string) *dialGuard {
	return &dialGuard{
		lookup: lookup,
		dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			*dialed = append(*dialed, addr)
			return &fakeConn{addr: addr}, nil
		},
	}
}

// The guard and the validator must agree on what "public" means: same helper,
// so table-drive the helper itself over every special-purpose range.
func TestBughuntDNSRebindPublicIP(t *testing.T) {
	refused := []string{
		"10.0.0.1", "172.16.5.4", "192.168.1.1", // RFC1918
		"127.0.0.1", "::1", // loopback
		"169.254.169.254", "fe80::1", // link-local (cloud metadata, IPv6)
		"fd00::1", "fc00::1", // RFC4193 ULA
		"100.64.0.1", "100.127.255.255", // CGNAT RFC6598
		"0.0.0.0", "::", // unspecified
	}
	for _, s := range refused {
		if ip := net.ParseIP(s); ip == nil || publicIP(ip) {
			t.Errorf("publicIP(%s) = true, want false (special-purpose range must be refused)", s)
		}
	}
	allowed := []string{
		"8.8.8.8", "1.1.1.1", "93.184.216.34",
		"2606:4700::1111", "2001:4860:4860::8888",
		"100.63.255.255", "100.128.0.0", // just outside CGNAT
		"172.15.0.1", "172.32.0.1", "192.169.0.1", "11.0.0.1", // just outside RFC1918
	}
	for _, s := range allowed {
		if ip := net.ParseIP(s); ip == nil || !publicIP(ip) {
			t.Errorf("publicIP(%s) = false, want true (public address must be allowed)", s)
		}
	}
}

// DialContext must refuse every non-public address it is asked to dial,
// whether it arrives as an IP literal or as a hostname resolution.
func TestBughuntDNSRebindDialRefusals(t *testing.T) {
	ctx := context.Background()
	lookupBoom := func(ctx context.Context, host string) ([]net.IP, error) {
		t.Errorf("lookup called for IP literal %q", host)
		return nil, errors.New("must not resolve literals")
	}
	for _, addr := range []string{
		"127.0.0.1:80", "127.1.2.3:443",
		"10.0.0.5:80", "172.16.0.9:443", "192.168.1.1:8080",
		"169.254.169.254:80",                   // cloud metadata
		"100.64.0.1:80", "100.100.100.200:443", // CGNAT
		"0.0.0.0:80",
		"[::1]:443", "[::]:80", "[fd00::1]:443", "[fe80::1]:443", "[fe80::1%eth0]:443", "[::1%lo]:9000",
	} {
		var dialed []string
		g := newFakeGuard(lookupBoom, &dialed)
		if _, err := g.DialContext(ctx, "tcp", addr); err == nil {
			t.Errorf("DialContext(%q) succeeded, want refusal", addr)
		}
		if len(dialed) != 0 {
			t.Errorf("DialContext(%q) dialed %v despite refusal", addr, dialed)
		}
	}
}

// Public literals must pass through unchanged, and hostnames must be dialed
// by their validated IP literal — never by name, which is what closes the
// rebinding window (no second resolution after the check).
func TestBughuntDNSRebindDialAllowed(t *testing.T) {
	ctx := context.Background()
	t.Run("public IPv4 literal", func(t *testing.T) {
		var dialed []string
		g := newFakeGuard(nil, &dialed)
		if _, err := g.DialContext(ctx, "tcp", "93.184.216.34:443"); err != nil {
			t.Fatalf("public literal refused: %v", err)
		}
		if len(dialed) != 1 || dialed[0] != "93.184.216.34:443" {
			t.Errorf("dialed = %v, want [93.184.216.34:443]", dialed)
		}
	})
	t.Run("public IPv6 literal", func(t *testing.T) {
		var dialed []string
		g := newFakeGuard(nil, &dialed)
		if _, err := g.DialContext(ctx, "tcp", "[2606:4700::1111]:443"); err != nil {
			t.Fatalf("public IPv6 literal refused: %v", err)
		}
		if len(dialed) != 1 || dialed[0] != "[2606:4700::1111]:443" {
			t.Errorf("dialed = %v, want [[2606:4700::1111]:443]", dialed)
		}
	})
	t.Run("hostname resolved at dial time, dialed by IP", func(t *testing.T) {
		var dialed []string
		var lookedUp []string
		g := newFakeGuard(func(ctx context.Context, host string) ([]net.IP, error) {
			lookedUp = append(lookedUp, host)
			return []net.IP{net.ParseIP("93.184.216.34")}, nil
		}, &dialed)
		if _, err := g.DialContext(ctx, "tcp", "jobs.example.com:443"); err != nil {
			t.Fatalf("public hostname refused: %v", err)
		}
		if len(lookedUp) != 1 || lookedUp[0] != "jobs.example.com" {
			t.Errorf("looked up = %v, want [jobs.example.com]", lookedUp)
		}
		if len(dialed) != 1 || dialed[0] != "93.184.216.34:443" {
			t.Errorf("dialed = %v, want the validated IP literal [93.184.216.34:443], not the hostname", dialed)
		}
	})
}

// A hostname that resolves to a non-public address must be refused at dial
// time even though its name passed the URL validator — the residual this fix
// closes. Mixed public/private answers are refused fail-closed.
func TestBughuntDNSRebindHostnameRefusals(t *testing.T) {
	ctx := context.Background()
	cases := map[string][]net.IP{
		"private A record":     {net.ParseIP("10.0.0.9")},
		"loopback A record":    {net.ParseIP("127.0.0.1")},
		"metadata A record":    {net.ParseIP("169.254.169.254")},
		"CGNAT A record":       {net.ParseIP("100.64.0.1")},
		"ULA AAAA record":      {net.ParseIP("fd00::1")},
		"mixed public+private": {net.ParseIP("93.184.216.34"), net.ParseIP("192.168.0.1")},
	}
	for name, ips := range cases {
		t.Run(name, func(t *testing.T) {
			var dialed []string
			g := newFakeGuard(func(ctx context.Context, host string) ([]net.IP, error) {
				return ips, nil
			}, &dialed)
			if _, err := g.DialContext(ctx, "tcp", "evil.example.com:443"); err == nil {
				t.Errorf("DialContext succeeded for %v, want refusal", ips)
			}
			if len(dialed) != 0 {
				t.Errorf("dialed %v despite refusal", dialed)
			}
		})
	}
	t.Run("resolver error propagates", func(t *testing.T) {
		var dialed []string
		g := newFakeGuard(func(ctx context.Context, host string) ([]net.IP, error) {
			return nil, errors.New("nxdomain")
		}, &dialed)
		if _, err := g.DialContext(ctx, "tcp", "gone.example.com:443"); err == nil || !strings.Contains(err.Error(), "nxdomain") {
			t.Errorf("err = %v, want the resolver error", err)
		}
	})
	t.Run("empty answer refused", func(t *testing.T) {
		var dialed []string
		g := newFakeGuard(func(ctx context.Context, host string) ([]net.IP, error) {
			return nil, nil
		}, &dialed)
		if _, err := g.DialContext(ctx, "tcp", "empty.example.com:443"); err == nil {
			t.Error("empty resolution accepted")
		}
	})
}

// The rebinding attack itself: the same hostname answers public at first and
// private on the next resolution. Validation-time checking cannot see this;
// the dial-time guard re-resolves and re-validates on every single dial, so
// the second connection is refused.
func TestBughuntDNSRebindAttackSequence(t *testing.T) {
	ctx := context.Background()
	answers := [][]net.IP{
		{net.ParseIP("93.184.216.34")}, // first resolution: public (passes any validator)
		{net.ParseIP("127.0.0.1")},     // second resolution: rebinding to loopback
	}
	calls := 0
	var dialed []string
	g := newFakeGuard(func(ctx context.Context, host string) ([]net.IP, error) {
		ips := answers[calls]
		calls++
		return ips, nil
	}, &dialed)
	if _, err := g.DialContext(ctx, "tcp", "rebind.example.com:443"); err != nil {
		t.Fatalf("first (public) dial refused: %v", err)
	}
	if _, err := g.DialContext(ctx, "tcp", "rebind.example.com:443"); err == nil {
		t.Fatal("rebinding dial to 127.0.0.1 succeeded; the guard must re-validate every dial")
	}
	if len(dialed) != 1 || dialed[0] != "93.184.216.34:443" {
		t.Errorf("dialed = %v, want only the first, public IP", dialed)
	}
}

// The exported production transport must carry the guard: refusals happen
// before any network I/O, so these run with no network. Public addresses are
// NOT dialed here (that would be a real network test).
func TestBughuntDNSRebindPublicTransport(t *testing.T) {
	tr := PublicTransport()
	if tr.DialContext == nil {
		t.Fatal("PublicTransport has no DialContext")
	}
	if tr.Proxy == nil {
		t.Error("PublicTransport lost the default proxy setting")
	}
	ctx := context.Background()
	for _, addr := range []string{"127.0.0.1:9", "192.168.0.1:80", "10.1.2.3:443", "169.254.169.254:80", "100.64.0.1:80", "[::1]:80", "[fd00::1]:443"} {
		if _, err := tr.DialContext(ctx, "tcp", addr); err == nil {
			t.Errorf("PublicTransport dialed %q, want refusal", addr)
		}
	}
	// End to end through an http.Client, still no network: the guard refuses
	// before the dial.
	client := &http.Client{Transport: tr}
	for _, u := range []string{"http://127.0.0.1:1/x", "http://[::1]:1/x", "http://169.254.169.254:1/latest"} {
		if _, err := client.Get(u); err == nil || !strings.Contains(err.Error(), "not a public address") {
			t.Errorf("GET %s err = %v, want a not-a-public-address refusal", u, err)
		}
	}
}
