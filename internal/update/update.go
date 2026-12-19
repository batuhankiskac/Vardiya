// Package update checks GitHub for a newer Vardiya release. It never
// downloads or replaces anything: the user opens the release page and
// installs by hand (builds are not code-signed yet).
//
// Invariants:
//   - Unauthenticated GET of the public "latest release" endpoint only; no
//     user data is sent (the User-Agent carries just the app version).
//   - Any failure (offline, 404 while the repo is private, rate limit, bad
//     JSON) is a quiet StatusUnavailable, never an error shown as a failure.
package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// LatestURL is the public API endpoint of the latest non-draft, non-prerelease release.
const LatestURL = "https://api.github.com/repos/batuhankiskac/Vardiya/releases/latest"

// Status of a check.
const (
	StatusUpToDate    = "up-to-date"
	StatusAvailable   = "available"
	StatusUnavailable = "unavailable" // could not be checked (offline, private repo, ...)
)

// Result is what the UI shows.
type Result struct {
	Status  string `json:"status"`
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Notes   string `json:"notes"` // excerpt of the release notes
	URL     string `json:"url"`   // release page (github.com only)
	Checked string `json:"checked"`
}

// notesLimit caps the release-notes excerpt in runes.
const notesLimit = 400

type release struct {
	Tag        string `json:"tag_name"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// Parse reads "v1.2.3", "1.2" or "1.2.3-beta.1" into numeric parts; the
// pre-release suffix is reported separately. ok is false for non-versions.
func Parse(s string) (parts [3]int, pre string, ok bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "v"))
	if i := strings.IndexAny(s, "+"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, "-"); i >= 0 {
		s, pre = s[:i], s[i+1:]
	}
	f := strings.Split(s, ".")
	if len(f) == 0 || len(f) > 3 || s == "" {
		return parts, "", false
	}
	for i, p := range f {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return parts, "", false
		}
		parts[i] = n
	}
	return parts, pre, true
}

// Compare returns -1, 0, 1 for a < b, a == b, a > b. A pre-release sorts below
// the same release. ok is false when either side is not a version.
func Compare(a, b string) (int, bool) {
	pa, prea, ok1 := Parse(a)
	pb, preb, ok2 := Parse(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1, true
			}
			return 1, true
		}
	}
	switch {
	case prea == preb:
		return 0, true
	case prea == "":
		return 1, true
	case preb == "":
		return -1, true
	case prea < preb:
		return -1, true
	}
	return 1, true
}

// Excerpt shortens release notes to a few plain lines.
func Excerpt(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#"))
		if l != "" {
			lines = append(lines, l)
		}
	}
	s := strings.Join(lines, "\n")
	if utf8.RuneCountInString(s) > notesLimit {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:notesLimit])) + "…"
	}
	return s
}

// SafeReleaseURL accepts only a github.com https link.
func SafeReleaseURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host == "github.com"
}

// Check queries the API. A nil client uses a 10 s timeout default client.
func Check(ctx context.Context, client *http.Client, endpoint, current string, now time.Time) Result {
	res := Result{Status: StatusUnavailable, Current: current, Checked: now.UTC().Format(time.RFC3339)}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return res
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Vardiya/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return res
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res
	}
	var rel release
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&rel); err != nil {
		return res
	}
	if rel.Draft || rel.Prerelease {
		return res
	}
	cmp, ok := Compare(current, rel.Tag)
	if !ok {
		return res
	}
	res.Latest = strings.TrimPrefix(strings.TrimSpace(rel.Tag), "v")
	if cmp >= 0 {
		res.Status = StatusUpToDate
		return res
	}
	res.Status = StatusAvailable
	res.Notes = Excerpt(rel.Body)
	if SafeReleaseURL(rel.HTMLURL) {
		res.URL = rel.HTMLURL
	}
	return res
}
