package sources

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Aggregator and platform adapters share three conventions:
//
//   - Request.Company is the feed itself (slug "remotive", ...); the real
//     employer of each posting travels in RawJob.Company.
//   - Request.Company.Queries are the sub-requests (categories, search
//     phrases, feed paths); an empty list means the adapter's defaults.
//   - Keyword filtering is done by the collector (MatchKeywords), but an
//     adapter may call it early to avoid expensive per-posting requests.

// MatchKeywords reports whether any keyword matches the folded text. Keywords
// of up to three runes must match a whole word ("ai" must not match "air");
// longer ones match at a word start so "intern" also matches "internship".
// An empty keyword list matches everything.
func MatchKeywords(keywords []string, texts ...string) bool {
	if len(keywords) == 0 {
		return true
	}
	hay := textnorm.Fold(strings.Join(texts, " "))
	for _, k := range keywords {
		re := keywordRegexp(k)
		if re == nil {
			continue
		}
		for _, w := range re.FindAllString(hay, -1) {
			if !falseFriends[strings.TrimSpace(w)] {
				return true
			}
		}
	}
	return false
}

// falseFriends are words that start with a common keyword but mean
// something else ("intern" must not find "Internal Tools").
var falseFriends = map[string]bool{
	"internal": true, "internally": true, "internals": true,
	"international": true, "internationally": true, "internet": true,
}

var kwCache sync.Map // folded keyword -> *regexp.Regexp (nil = empty keyword)

func isWordByte(b byte) bool {
	return b == '_' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z'
}

func keywordRegexp(k string) *regexp.Regexp {
	f := textnorm.Fold(strings.TrimSpace(k))
	if f == "" {
		return nil
	}
	if v, ok := kwCache.Load(f); ok {
		return v.(*regexp.Regexp)
	}
	// \b only works next to a word character: "c++", "c#" and ".net" start or
	// end with something else.
	pat := regexp.QuoteMeta(f)
	if isWordByte(f[0]) {
		pat = `\b` + pat
	}
	switch {
	case !isWordByte(f[len(f)-1]):
	case len([]rune(f)) <= 3:
		pat += `\b`
	default:
		pat += `\w*` // word-start match; the whole word is checked against falseFriends
	}
	re := regexp.MustCompile(pat)
	kwCache.Store(f, re)
	return re
}

// getBytes performs a GET and returns the body (capped at maxBody).
func getBytes(ctx context.Context, c Doer, url, accept string) ([]byte, error) {
	hr, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Accept", accept)
	resp, err := c.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w: %s", ErrBoardNotFound, url)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &HTTPError{Status: resp.StatusCode, URL: url}
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBody))
}

// queriesOr returns the company's queries or the adapter defaults.
func queriesOr(c model.Company, def ...string) []string {
	if len(c.Queries) > 0 {
		return c.Queries
	}
	return def
}

func timeFromEpoch(sec int64) string {
	if sec <= 0 {
		return ""
	}
	return model.FormatTime(time.Unix(sec, 0))
}

// salaryText renders a salary range, or "" when the feed has none.
func salaryText(min, max float64, currency string) string {
	f := func(v float64) string {
		if v >= 1000 && math.Mod(v, 1000) == 0 {
			return fmt.Sprintf("%.0fk", v/1000)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	switch {
	case min > 0 && max > 0:
		return strings.TrimSpace(currency + " " + f(min) + " - " + f(max))
	case min > 0:
		return strings.TrimSpace(currency + " " + f(min) + "+")
	case max > 0:
		return strings.TrimSpace(currency + " up to " + f(max))
	}
	return ""
}

// MinGap is the minimum time between two successful "fetch all" refreshes of
// a source, 0 for none. Remotive asks for at most about four requests a day.
func MinGap(a model.ATS) time.Duration {
	if a == model.ATSRemotive {
		return 6 * time.Hour
	}
	return 0
}
