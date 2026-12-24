// Package webfetch fetches single web pages politely (robots.txt, a Doer
// that rate limits and sets the User-Agent) and extracts what Vardiya needs:
// schema.org JSON-LD and readable text.
package webfetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/sources"

	"golang.org/x/net/html/charset"
	"golang.org/x/net/idna"
	"golang.org/x/text/encoding/charmap"
)

// ErrDisallowed means robots.txt forbids fetching the URL. It is an i18n
// sentinel: the text resolves in the current UI language when Error() is
// called, and errors.Is identity keeps working because NewError returns a
// pointer (compared by webfetch_test and callers via errors.Is).
var ErrDisallowed = i18n.NewError("webfetch.robotsDisallowed")

// ErrGone means the page no longer exists (404/410).
var ErrGone = errors.New("page gone")

// maxPage caps a downloaded page.
const maxPage = 4 << 20

// Fetcher downloads pages. Safe for concurrent use.
type Fetcher struct {
	Client sources.Doer
	// Agent is the lowercase product token matched against robots.txt groups.
	Agent string

	mu     sync.Mutex
	robots map[string]*robotsRules // host -> rules
}

// New returns a Fetcher over client. If client lets a consumer install a
// redirect policy (collect.PoliteClient does), the Fetcher installs one that
// re-validates every redirect hop; clients without the hook (plain
// *http.Client) keep their own redirect behavior.
func New(client sources.Doer) *Fetcher {
	f := &Fetcher{Client: client, Agent: "vardiya", robots: map[string]*robotsRules{}}
	if s, ok := client.(redirectPolicySetter); ok {
		s.SetRedirectPolicy(f.checkRedirect)
	}
	return f
}

// redirectPolicySetter is implemented by HTTP clients that let the Fetcher
// install a per-hop redirect policy (collect.PoliteClient does).
type redirectPolicySetter interface {
	SetRedirectPolicy(func(req *http.Request, via []*http.Request) error)
}

// robotsFetchKey marks the context of a robots.txt download. Its redirect hops
// are checked for a public target only: robots.txt is always fetchable (RFC
// 9309), and asking robots.txt about robots.txt would recurse.
type robotsFetchKey struct{}

// checkRedirect re-validates every redirect hop: the target must be a public
// http(s) URL (no loopback/private/link-local host — SSRF) and the target
// host's robots.txt must allow the fetch. Without this, a page whose robots.txt
// allows fetching could 302 the client to an internal host and its content
// would end up in the DB and the LLM.
func (f *Fetcher) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("webfetch: stopped after 10 redirects")
	}
	target := req.URL.String()
	if _, ok := ValidHTTPURL(target); !ok {
		return fmt.Errorf("webfetch: redirect to %q refused: not a public http(s) URL", target)
	}
	if req.Context().Value(robotsFetchKey{}) != nil {
		return nil
	}
	ok, err := f.Allowed(req.Context(), target)
	if err != nil {
		return fmt.Errorf("webfetch: redirect to %q: %w", target, err)
	}
	if !ok {
		return ErrDisallowed
	}
	return nil
}

// Page is a downloaded HTML page.
type Page struct {
	URL    string
	Status int
	HTML   string
}

// Allowed reports whether robots.txt lets us fetch rawURL. A robots.txt that
// is missing (4xx) allows everything; an unreachable one (network/5xx) is an
// error, so an outage never turns into an unrestricted crawl.
func (f *Fetcher) Allowed(ctx context.Context, rawURL string) (bool, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return false, i18n.NewError("webfetch.invalidAddress", rawURL)
	}
	f.mu.Lock()
	rules, ok := f.robots[u.Scheme+"://"+u.Host]
	f.mu.Unlock()
	if !ok {
		body, status, err := f.get(context.WithValue(ctx, robotsFetchKey{}, true), u.Scheme+"://"+u.Host+"/robots.txt")
		if err != nil {
			return false, fmt.Errorf(i18n.L("webfetch.couldNotReadRobotsTxt"), err)
		}
		r := robotsRules{}
		switch {
		case status >= 200 && status < 300:
			r = parseRobots(string(body), f.Agent)
		case status >= 400 && status < 500:
			// no robots.txt: allowed
		default:
			return false, i18n.NewError("webfetch.couldNotReadRobotsTxt2", status)
		}
		rules = &r
		f.mu.Lock()
		f.robots[u.Scheme+"://"+u.Host] = rules
		f.mu.Unlock()
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return rules.allowed(p), nil
}

func (f *Fetcher) get(ctx context.Context, rawURL string) ([]byte, int, error) {
	b, status, _, err := f.getTyped(ctx, rawURL)
	return b, status, err
}

func (f *Fetcher) getTyped(ctx context.Context, rawURL string) (body []byte, status int, contentType string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, "", err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.5")
	req.Header.Set("Accept-Language", "tr,en;q=0.8")
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, 0, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	return b, resp.StatusCode, resp.Header.Get("Content-Type"), err
}

// toUTF8 decodes a page by its declared charset. An undeclared one that is not
// UTF-8 is taken as windows-1254, the usual one of older Turkish sites.
func toUTF8(b []byte, contentType string) string {
	if utf8.Valid(b) {
		return string(b)
	}
	enc, name, certain := charset.DetermineEncoding(b, contentType)
	if name == "utf-8" {
		return strings.ToValidUTF8(string(b), "\ufffd")
	}
	if !certain && mostlyUTF8(b) {
		return strings.ToValidUTF8(string(b), "\ufffd")
	}
	if !certain {
		enc = charmap.Windows1254
	}
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return strings.ToValidUTF8(string(b), "\ufffd")
	}
	return string(out)
}

// mostlyUTF8: more letters are encoded as UTF-8 than bytes are broken.
func mostlyUTF8(b []byte) bool {
	good, bad := 0, 0
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		switch {
		case r == utf8.RuneError && n == 1:
			bad++
		case n > 1:
			good++
		}
		b = b[n:]
	}
	return good > bad
}

// FetchPage downloads an HTML page after the robots.txt check. 404/410
// return ErrGone; other non-2xx statuses are errors.
func (f *Fetcher) FetchPage(ctx context.Context, rawURL string) (Page, error) {
	if ok, err := f.Allowed(ctx, rawURL); err != nil {
		return Page{}, err
	} else if !ok {
		return Page{}, ErrDisallowed
	}
	return f.fetchNoRobots(ctx, rawURL)
}

func (f *Fetcher) fetchNoRobots(ctx context.Context, rawURL string) (Page, error) {
	b, status, ctype, err := f.getTyped(ctx, rawURL)
	if err != nil {
		return Page{}, err
	}
	pg := Page{URL: rawURL, Status: status, HTML: toUTF8(b, ctype)}
	switch {
	case status == http.StatusNotFound || status == http.StatusGone:
		return pg, ErrGone
	case status < 200 || status > 299:
		return pg, fmt.Errorf("HTTP %d: %s", status, rawURL)
	}
	return pg, nil
}

// FetchSitemap downloads an XML sitemap (robots-checked like pages).
func (f *Fetcher) FetchSitemap(ctx context.Context, rawURL string) ([]byte, error) {
	if ok, err := f.Allowed(ctx, rawURL); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrDisallowed
	}
	b, status, err := f.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, fmt.Errorf("HTTP %d: %s", status, rawURL)
	}
	return b, nil
}

// ValidHTTPURL reports whether s is an absolute http(s) URL on a public host,
// returning it cleaned. Loopback, private (RFC1918/RFC4193), link-local and
// unspecified addresses and localhost-style hostnames are refused: fetching
// them would be SSRF into the user's machine or cloud metadata endpoints.
func ValidHTTPURL(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	if !publicHost(u.Hostname()) {
		return "", false
	}
	u.Fragment = ""
	return u.String(), true
}

// publicHost reports whether host is a publicly routable target. Literal IPs
// are checked with net.ParseIP via publicIP; well-known local hostnames
// (localhost and its subdomains, with or without a trailing dot) are refused
// by name. Hostnames are NOT resolved here: dial-time resolution and the
// per-IP check live in transport.go (dialGuard), which closes the DNS
// rebinding window this layer cannot see.
func publicHost(host string) bool {
	if host == "" {
		return false
	}
	// net/http maps the host like this before it dials ("１２７。0.0.1" is 127.0.0.1).
	if a, err := idna.Lookup.ToASCII(host); err == nil {
		host = a
	}
	if i := strings.IndexByte(host, '%'); i >= 0 { // IPv6 zone: net.ParseIP rejects it
		host = host[:i]
	}
	if ip := net.ParseIP(host); ip != nil {
		return publicIP(ip)
	}
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return false
	}
	// Numeric hosts that are not valid dotted-quads (the decimal form 2130706433
	// or the hex form 0x7f000001 of 127.0.0.1, shorthand 127.1) must not slip
	// past as "hostnames"; some resolvers still interpret them as addresses.
	return !reNumericHost.MatchString(h)
}

// publicIP reports whether ip is a publicly routable address: not loopback,
// not private (RFC1918 / RFC4193 ULA), not link-local (169.254/16, fe80::/10),
// not unspecified and not shared/CGNAT space (RFC 6598, 100.64/10). It is the
// single IP check shared by the URL validator (publicHost) and the dial-time
// guard (dialGuard in transport.go), so the two layers never disagree about
// what "public" means.
func publicIP(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64 {
		return false // shared address space (RFC 6598, 100.64.0.0/10)
	}
	return !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !ip.IsUnspecified()
}

// reNumericHost: no top-level domain is a number, so the last part tells.
var reNumericHost = regexp.MustCompile(`(^|\.)([0-9]+|0x[0-9a-f]*)$`)
