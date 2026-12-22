package sources

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Remotive reads GET {BaseURL}/api/remote-jobs?category=<slug>, one request
// per category in Company.Queries (default: no category = all categories).
//
// Terms (shown in the API response itself): link back to the Remotive URL and
// name Remotive as the source; the data is delayed by 24 h; at most about
// four requests a day. Vardiya keeps the Remotive URL as the job URL, labels
// the source "Remotive" in the UI, and skips Remotive in "fetch all" when it
// was fetched less than MinGap ago.
type Remotive struct {
	BaseURL string
}

func (r *Remotive) ATS() model.ATS { return model.ATSRemotive }

type remotiveResponse struct {
	Jobs []struct {
		ID                      int64    `json:"id"`
		URL                     string   `json:"url"`
		Title                   string   `json:"title"`
		CompanyName             string   `json:"company_name"`
		Category                string   `json:"category"`
		Tags                    []string `json:"tags"`
		JobType                 string   `json:"job_type"`
		PublicationDate         string   `json:"publication_date"`
		CandidateRequiredLocale string   `json:"candidate_required_location"`
		Salary                  string   `json:"salary"`
		Description             string   `json:"description"`
	} `json:"jobs"`
}

func (r *Remotive) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	var res Result
	seen := map[int64]bool{}
	for _, cat := range queriesOr(req.Company, "") {
		var body remotiveResponse
		// An empty category means every category (verified live).
		u := r.BaseURL + "/api/remote-jobs"
		if cat != "" {
			u += "?category=" + url.QueryEscape(cat)
		}
		if _, _, _, err := getJSON(ctx, c, "GET", u, nil, nil, &body); err != nil {
			return Result{}, err
		}
		if body.Jobs == nil {
			return Result{}, errNoList
		}
		for _, j := range body.Jobs {
			if seen[j.ID] {
				continue
			}
			seen[j.ID] = true
			loc := strings.TrimSpace(j.CandidateRequiredLocale)
			res.Jobs = append(res.Jobs, RawJob{
				SourceID:        strconv.FormatInt(j.ID, 10),
				URL:             j.URL,
				Title:           strings.TrimSpace(j.Title),
				Company:         strings.TrimSpace(j.CompanyName),
				Department:      j.Category,
				FilterText:      strings.Join(j.Tags, " "),
				LocationText:    joinNonEmpty(" · ", "Remote", loc),
				RemoteHint:      model.RemoteRemote,
				EmploymentHint:  employmentFromLabel(j.JobType),
				DescriptionHTML: j.Description,
				PostedAt:        timeFrom(j.PublicationDate),
				SalaryText:      strings.TrimSpace(j.Salary),
			})
		}
	}
	return res, nil
}
