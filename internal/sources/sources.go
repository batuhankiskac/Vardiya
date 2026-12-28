// Package sources contains one adapter per job board (ATS). An adapter turns a
// company's public board into []RawJob and does nothing else: no
// normalization, no sanitization, no storage. Those live in internal/collect.
//
// Contract for adapters:
//   - Fetch returns the complete current listing of the board, or an error.
//     Never return a partial listing without an error: the collector closes
//     every stored job missing from a successful listing.
//   - All HTTP goes through the Doer passed in, which the collector wraps with
//     the per-host rate limiter and User-Agent. Adapters must not create
//     their own http.Client.
//   - Base URLs are fields so tests can point adapters at httptest servers.
package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"html"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Doer is the minimal HTTP client used by adapters.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Request is the input of one fetch.
type Request struct {
	Company model.Company
	// Validators from the previous successful fetch. Adapters that fetch with
	// a single GET send them as If-None-Match / If-Modified-Since.
	ETag         string
	LastModified string
	// Known holds the source ids already stored for this source, so adapters
	// that need one extra request per posting (Kariyer.net detail) can skip
	// postings they have seen. May be nil.
	Known map[string]bool
	// Thin holds the known ids stored without a real description, because
	// their detail request failed. They are asked again after the new
	// postings, within the same per-run cap. May be nil.
	Thin map[string]bool
}

// withRetries fills the detail slots that new postings leave free with
// postings whose earlier detail request failed.
func withRetries(fresh, retry []int, limit int) []int {
	if n := limit - len(fresh); n > 0 {
		fresh = append(fresh, retry[:min(n, len(retry))]...)
	}
	return fresh
}

// Result is the output of one fetch.
type Result struct {
	Jobs         []RawJob
	NotModified  bool // server answered 304; Jobs is empty and nothing changed
	ETag         string
	LastModified string
}

// RawJob is a posting as the board describes it. Hint fields carry whatever
// structured data the board offers; collect.Normalize decides final values.
type RawJob struct {
	SourceID       string
	URL            string
	ApplyURL       string
	Title          string
	Department     string
	LocationText   string
	CityHint       string
	CountryHint    string // ISO-2 code or country name, as the board gives it
	RemoteHint     model.Remote
	EmploymentHint model.EmploymentType
	// Company is the real employer for aggregator feeds (the Request company
	// is then the feed itself). Empty for single-company ATS boards.
	Company string
	// FilterText is extra text (tags, first words of a comment) that keyword
	// filters see in addition to Title and Department; it is never stored.
	FilterText      string
	DescriptionHTML string // raw board HTML, NOT sanitized
	PostedAt        string // model.TimeFormat or ""
	DeadlineAt      string
	SalaryText      string
	// Structured lists the fields (posted_at, employment_type, city, country,
	// deadline, remote) whose values came from schema.org JSON-LD rather than
	// from board heuristics; Normalize records them with source "jsonld".
	Structured []string
}

// Source is one ATS adapter.
type Source interface {
	ATS() model.ATS
	Fetch(ctx context.Context, c Doer, req Request) (Result, error)
}

// ErrBoardNotFound means the board slug does not exist (HTTP 404).
var ErrBoardNotFound = i18n.NewError("sources.boardNotFound")

// maxBody caps a board response; the largest seen boards are a few MB.
const maxBody = 32 << 20

// HTTPError is a non-success HTTP status.
type HTTPError struct {
	Status int
	URL    string
}

func (e *HTTPError) Error() string { return i18n.L("sources.httpStatus", e.Status, e.URL) }

// errNoList: a 200 answer without the list of postings (an error object, a new
// format). Taken for an empty board, it would close every job.
var errNoList = i18n.NewError("sources.noList")

// getJSON performs a GET (or POST when body != nil) and decodes JSON into out.
// It honours validators in req when conditional is true. A 304 returns
// notModified=true and leaves out untouched.
func getJSON(ctx context.Context, c Doer, method, url string, body io.Reader, req *Request, out any) (notModified bool, etag, lastMod string, err error) {
	hr, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return false, "", "", err
	}
	hr.Header.Set("Accept", "application/json")
	if body != nil {
		hr.Header.Set("Content-Type", "application/json")
	}
	if req != nil {
		if req.ETag != "" {
			hr.Header.Set("If-None-Match", req.ETag)
		}
		if req.LastModified != "" {
			hr.Header.Set("If-Modified-Since", req.LastModified)
		}
	}
	resp, err := c.Do(hr)
	if err != nil {
		return false, "", "", err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified && req != nil:
		return true, resp.Header.Get("ETag"), resp.Header.Get("Last-Modified"), nil
	case resp.StatusCode == http.StatusNotFound:
		return false, "", "", fmt.Errorf("%w: %s", ErrBoardNotFound, url)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return false, "", "", &HTTPError{Status: resp.StatusCode, URL: url}
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxBody))
	if err := dec.Decode(out); err != nil {
		return false, "", "", fmt.Errorf("decode %s: %w", url, err)
	}
	return false, resp.Header.Get("ETag"), resp.Header.Get("Last-Modified"), nil
}

// timeFrom parses common board timestamp formats into model.TimeFormat.
func timeFrom(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z0700", "2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 -0700", "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return model.FormatTime(t)
		}
	}
	return ""
}

// timeFromMillis converts a Unix epoch in milliseconds.
func timeFromMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return model.FormatTime(time.UnixMilli(ms))
}

// joinNonEmpty joins the non-empty, trimmed parts with sep.
func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || seen[strings.ToLower(p)] {
			continue
		}
		seen[strings.ToLower(p)] = true
		out = append(out, p)
	}
	return strings.Join(out, sep)
}

// Registry maps an ATS to its adapter.
type Registry map[model.ATS]Source

// DefaultRegistry returns adapters pointed at the real public endpoints.
func DefaultRegistry() Registry {
	r := Registry{}
	for _, s := range []Source{
		&Greenhouse{BaseURL: "https://boards-api.greenhouse.io"},
		&Lever{BaseURL: "https://api.lever.co", EUBaseURL: "https://api.eu.lever.co"},
		&Ashby{BaseURL: "https://api.ashbyhq.com"},
		&Workable{BaseURL: "https://apply.workable.com"},
		&SmartRecruiters{BaseURL: "https://api.smartrecruiters.com"},
		&Recruitee{BaseURLPattern: "https://%s.recruitee.com"},
		&Remotive{BaseURL: "https://remotive.com"},
		&RemoteOK{BaseURL: "https://remoteok.com"},
		&Arbeitnow{BaseURL: "https://www.arbeitnow.com", MaxPages: 2},
		&Himalayas{BaseURL: "https://himalayas.app", MaxPages: 2},
		&WeWorkRemotely{BaseURL: "https://weworkremotely.com"},
		&HackerNews{BaseURL: "https://hn.algolia.com"},
		&Kariyer{BaseURL: "https://candidatewebapigw.kariyer.net", SiteURL: "https://www.kariyer.net", PageSize: 25, DetailLimit: 20},
		&SecretCV{BaseURL: "https://www.secretcv.com", SiteURL: "https://www.secretcv.com", DetailLimit: 10},
		&ISKUR{BaseURL: "https://esube.iskur.gov.tr", SiteURL: "https://esube.iskur.gov.tr", DetailLimit: 10},
		&KariyerKapisi{APIURL: "https://api.kariyerkapisi.gov.tr/api", SiteURL: "https://kariyerkapisi.gov.tr", DetailLimit: 15},
	} {
		r[s.ATS()] = s
	}
	return r
}

func htmlEscape(s string) string { return html.EscapeString(s) }
