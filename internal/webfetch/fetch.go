// Package webfetch fetches single web pages politely (robots.txt, a Doer
// that rate limits and sets the User-Agent) and extracts what Vardiya needs:
// schema.org JSON-LD and readable text.
package webfetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// Doer is the HTTP client abstraction (same shape as sources.Doer).
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// ErrDisallowed means robots.txt forbids fetching the URL.
var ErrDisallowed = errors.New("robots.txt bu adresi taramaya izin vermiyor")

// ErrGone means the page no longer exists (404/410).
var ErrGone = errors.New("page gone")

// maxPage caps a downloaded page.
const maxPage = 4 << 20

// Fetcher downloads pages. Safe for concurrent use.
type Fetcher struct {
	Client Doer
	// Agent is the lowercase product token matched against robots.txt groups.
	Agent string

	mu     sync.Mutex
	robots map[string]*robotsRules // host -> rules
}

// New returns a Fetcher over client.
func New(client Doer) *Fetcher {
	return &Fetcher{Client: client, Agent: "vardiya", robots: map[string]*robotsRules{}}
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
		body, status, err := f.get(ctx, u.Scheme+"://"+u.Host+"/robots.txt")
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.5")
	req.Header.Set("Accept-Language", "tr,en;q=0.8")
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	return b, resp.StatusCode, err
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
	b, status, err := f.get(ctx, rawURL)
	if err != nil {
		return Page{}, err
	}
	pg := Page{URL: rawURL, Status: status, HTML: string(b)}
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

// ValidHTTPURL reports whether s is an absolute http(s) URL, returning it cleaned.
func ValidHTTPURL(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	u.Fragment = ""
	return u.String(), true
}
