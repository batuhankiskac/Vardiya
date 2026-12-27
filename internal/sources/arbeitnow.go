package sources

import (
	"context"
	"fmt"
	"html"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Arbeitnow reads GET {BaseURL}/api/job-board-api?page=N (300 postings per
// page, newest first, updated hourly). Terms: free public API, do not abuse,
// link back to the site (the job URL is the Arbeitnow page). Only the first
// MaxPages pages are read.
type Arbeitnow struct {
	BaseURL  string
	MaxPages int
}

func (a *Arbeitnow) ATS() model.ATS { return model.ATSArbeitnow }

type arbeitnowResponse struct {
	Data []struct {
		Slug        string   `json:"slug"`
		CompanyName string   `json:"company_name"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Remote      bool     `json:"remote"`
		URL         string   `json:"url"`
		Tags        []string `json:"tags"`
		JobTypes    []string `json:"job_types"`
		Location    string   `json:"location"`
		CreatedAt   int64    `json:"created_at"`
	} `json:"data"`
	Links struct {
		Next string `json:"next"`
	} `json:"links"`
}

func (a *Arbeitnow) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	pages := max(a.MaxPages, 1)
	var res Result
	seen := map[string]bool{}
	for p := 1; p <= pages; p++ {
		var body arbeitnowResponse
		if _, _, _, err := getJSON(ctx, c, "GET", fmt.Sprintf("%s/api/job-board-api?page=%d", a.BaseURL, p), nil, nil, &body); err != nil {
			return Result{}, err
		}
		if body.Data == nil {
			return Result{}, errNoList
		}
		before := len(res.Jobs)
		for _, j := range body.Data {
			if j.Slug != "" && seen[j.Slug] { // moved to the next page meanwhile
				continue
			}
			seen[j.Slug] = true
			rj := RawJob{
				SourceID: j.Slug,
				URL:      j.URL,
				Title:    strings.TrimSpace(j.Title),
				Company:  strings.TrimSpace(j.CompanyName),
				// The API HTML-escapes the markup once ("&lt;p&gt;").
				DescriptionHTML: html.UnescapeString(j.Description),
				FilterText:      strings.Join(append(append([]string{}, j.Tags...), j.JobTypes...), " "),
				LocationText:    strings.TrimSpace(j.Location),
				EmploymentHint:  employmentFromLabel(strings.Join(j.JobTypes, " ")),
				PostedAt:        timeFromEpoch(j.CreatedAt),
			}
			if j.Remote {
				rj.RemoteHint = model.RemoteRemote
				rj.LocationText = joinNonEmpty(" · ", "Remote", rj.LocationText)
			}
			res.Jobs = append(res.Jobs, rj)
		}
		if body.Links.Next == "" || len(res.Jobs) == before {
			break
		}
	}
	return res, nil
}
