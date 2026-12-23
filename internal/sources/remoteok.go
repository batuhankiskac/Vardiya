package sources

import (
	"context"
	"strconv"
	"strings"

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
		DescriptionHTML: desc,
		PostedAt:        timeFrom(date),
		SalaryText:      salaryText(smin, smax, "USD"),
	}
}
