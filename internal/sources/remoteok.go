package sources

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// RemoteOK reads GET {BaseURL}/api: a JSON array whose first element is a
// legal notice and the rest are postings (about 100 recent ones).
//
// Terms (first array element): link back to the RemoteOK URL of each job and
// name Remote OK as the source. Vardiya keeps that URL as the job URL and
// labels the source "RemoteOK" ("via RemoteOK" in the detail pane).
type RemoteOK struct {
	BaseURL string
}

func (r *RemoteOK) ATS() model.ATS { return model.ATSRemoteOK }

func (r *RemoteOK) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	// The legal-notice element has a different shape; decode leniently.
	var raw []map[string]any
	if _, _, _, err := getJSON(ctx, c, "GET", r.BaseURL+"/api", nil, nil, &raw); err != nil {
		return Result{}, err
	}
	var res Result
	for _, m := range raw {
		id, _ := m["id"].(string)
		if n, ok := m["id"].(float64); ok {
			id = strconv.FormatFloat(n, 'f', -1, 64)
		}
		pos, _ := m["position"].(string)
		if id == "" || pos == "" {
			continue // the legal notice
		}
		str := func(k string) string { s, _ := m[k].(string); return s }
		var tags []string
		if l, ok := m["tags"].([]any); ok {
			for _, t := range l {
				if s, ok := t.(string); ok {
					tags = append(tags, s)
				}
			}
		}
		num := func(k string) float64 { f, _ := m[k].(float64); return f }
		u := str("url")
		if u == "" {
			u = str("apply_url")
		}
		res.Jobs = append(res.Jobs, remoteOKRaw(id, pos, str("company"), str("date"), str("location"), str("description"), u, tags, num("salary_min"), num("salary_max")))
	}
	if len(res.Jobs) == 0 {
		return Result{}, errNoList // the list always holds the recent postings
	}
	return res, nil
}

// reTwiceEncoded is a letter whose UTF-8 bytes were taken for letters.
var reTwiceEncoded = regexp.MustCompile(`[\x{C2}-\x{DF}][\x{80}-\x{BF}]|[\x{E0}-\x{EF}][\x{80}-\x{BF}]{2}|[\x{F0}-\x{F4}][\x{80}-\x{BF}]{3}`)

// onceEncoded repairs a text that was encoded as UTF-8 twice, as RemoteOK sends
// many descriptions. Only control characters, or a "Â" before a fixed space, give
// such a text away: a real "Â£" stays.
func onceEncoded(s string) string {
	if !strings.Contains(s, "\u00c2\u00a0") && !strings.ContainsFunc(s, func(r rune) bool { return r >= 0x80 && r <= 0x9f }) {
		return s
	}
	return reTwiceEncoded.ReplaceAllStringFunc(s, func(m string) string {
		var b []byte
		for _, r := range m {
			b = append(b, byte(r))
		}
		if !utf8.Valid(b) {
			return m
		}
		return string(b)
	})
}

// remoteOKRaw builds the RawJob of one RemoteOK posting.
func remoteOKRaw(id, position, company, date, location, desc, url string, tags []string, smin, smax float64) RawJob {
	return RawJob{
		SourceID:        id,
		URL:             url,
		Title:           strings.TrimSpace(position),
		Company:         strings.TrimSpace(company),
		FilterText:      strings.Join(tags, " "),
		LocationText:    joinNonEmpty(" · ", "Remote", location),
		RemoteHint:      model.RemoteRemote,
		DescriptionHTML: onceEncoded(desc),
		PostedAt:        timeFrom(date),
		SalaryText:      salaryText(smin, smax, "USD"),
	}
}
