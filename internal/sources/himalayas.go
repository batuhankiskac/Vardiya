package sources

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Himalayas reads GET {BaseURL}/jobs/api/search?q=<phrase>&page=N (20
// postings per page), once per phrase in Company.Queries (default: one empty phrase = newest
// postings of every category). Every Himalayas job
// is remote; locationRestrictions name the countries it is open to. The job
// URL is the Himalayas page (link back / attribution).
type Himalayas struct {
	BaseURL  string
	MaxPages int
}

func (h *Himalayas) ATS() model.ATS { return model.ATSHimalayas }

type himalayasResponse struct {
	Jobs []struct {
		Title                string   `json:"title"`
		CompanyName          string   `json:"companyName"`
		EmploymentType       string   `json:"employmentType"`
		MinSalary            float64  `json:"minSalary"`
		MaxSalary            float64  `json:"maxSalary"`
		Currency             string   `json:"currency"`
		SalaryPeriod         string   `json:"salaryPeriod"` // annual, monthly, hourly, ...
		Seniority            []string `json:"seniority"`
		LocationRestrictions []string `json:"locationRestrictions"`
		Categories           []string `json:"categories"`
		ParentCategories     []string `json:"parentCategories"`
		Description          string   `json:"description"`
		Excerpt              string   `json:"excerpt"`
		PubDate              int64    `json:"pubDate"`
		ExpiryDate           int64    `json:"expiryDate"` // the posting goes offline
		ApplicationLink      string   `json:"applicationLink"`
		GUID                 string   `json:"guid"`
	} `json:"jobs"`
}

func (h *Himalayas) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	var res Result
	seen := map[string]bool{}
	for _, q := range queriesOr(req.Company, "") {
		for p := 1; p <= max(h.MaxPages, 1); p++ {
			var body himalayasResponse
			u := fmt.Sprintf("%s/jobs/api/search?q=%s&page=%d", h.BaseURL, url.QueryEscape(q), p)
			if _, _, _, err := getJSON(ctx, c, "GET", u, nil, nil, &body); err != nil {
				return Result{}, err
			}
			if body.Jobs == nil {
				return Result{}, errNoList
			}
			for _, j := range body.Jobs {
				if j.GUID == "" || seen[j.GUID] {
					continue
				}
				seen[j.GUID] = true
				rj := RawJob{
					SourceID:        j.GUID,
					URL:             j.GUID,
					ApplyURL:        j.ApplicationLink,
					Title:           strings.TrimSpace(j.Title),
					Company:         strings.TrimSpace(j.CompanyName),
					Department:      strings.Join(j.ParentCategories, ", "),
					FilterText:      strings.Join(append(append([]string{}, j.Categories...), j.Seniority...), " "),
					LocationText:    joinNonEmpty(" · ", "Remote", strings.Join(j.LocationRestrictions, ", ")),
					RemoteHint:      model.RemoteRemote,
					EmploymentHint:  employmentFromLabel(j.EmploymentType),
					DescriptionHTML: j.Description,
					PostedAt:        timeFromEpoch(j.PubDate),
					DeadlineAt:      timeFromEpoch(j.ExpiryDate),
					SalaryText:      salaryText(j.MinSalary, j.MaxSalary, j.Currency),
				}
				if rj.SalaryText != "" {
					rj.SalaryText = strings.TrimSpace(rj.SalaryText + " " + himalayasPeriod(j.SalaryPeriod))
				}
				if len(j.LocationRestrictions) == 1 {
					rj.CountryHint = j.LocationRestrictions[0]
				}
				res.Jobs = append(res.Jobs, rj)
			}
			if len(body.Jobs) < 20 {
				break
			}
		}
	}
	return res, nil
}

// himalayasPeriod turns "annual" or "hourly" into the form salary.Parse reads.
func himalayasPeriod(s string) string {
	switch s = strings.ToLower(strings.TrimSpace(s)); s {
	case "annual", "annually":
		return "per year"
	case "daily":
		return "per day"
	}
	return PayInterval(s)
}
