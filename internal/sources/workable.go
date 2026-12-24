package sources

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Workable reads the public widget endpoint:
//
//	GET {base}/api/v1/widget/accounts/{board}?details=true
//
// It returns every published job of the account (the description only with
// details=true). Workable sits behind Cloudflare and answers 429 to bursts,
// so the collector gives apply.workable.com a slower per-host interval.
type Workable struct {
	BaseURL string
}

func (w *Workable) ATS() model.ATS { return model.ATSWorkable }

type workableResponse struct {
	Name string `json:"name"`
	Jobs []struct {
		Title          string `json:"title"`
		Shortcode      string `json:"shortcode"`
		EmploymentType string `json:"employment_type"`
		Telecommuting  bool   `json:"telecommuting"`
		Department     string `json:"department"`
		URL            string `json:"url"`
		ApplicationURL string `json:"application_url"`
		PublishedOn    string `json:"published_on"`
		CreatedAt      string `json:"created_at"`
		Country        string `json:"country"`
		City           string `json:"city"`
		State          string `json:"state"`
		Description    string `json:"description"`
		Locations      []struct {
			Country     string `json:"country"`
			CountryCode string `json:"countryCode"`
			City        string `json:"city"`
			Region      string `json:"region"`
			Hidden      bool   `json:"hidden"`
		} `json:"locations"`
	} `json:"jobs"`
}

func (w *Workable) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	u := fmt.Sprintf("%s/api/v1/widget/accounts/%s?details=true", w.BaseURL, url.PathEscape(req.Company.Board))
	var body workableResponse
	nm, etag, lm, err := getJSON(ctx, c, "GET", u, nil, &req, &body)
	if err != nil {
		return Result{}, err
	}
	res := Result{NotModified: nm, ETag: etag, LastModified: lm}
	if nm {
		return res, nil
	}
	if body.Jobs == nil {
		return Result{}, errNoList
	}
	for _, j := range body.Jobs {
		var locs []string
		country := j.Country
		for _, l := range j.Locations {
			if l.Hidden {
				continue
			}
			locs = append(locs, joinNonEmpty(", ", l.City, l.Country))
			if country == "" {
				country = contract.FirstNonEmpty(l.CountryCode, l.Country)
			}
		}
		if len(locs) == 0 {
			locs = append(locs, joinNonEmpty(", ", j.City, j.State, j.Country))
		}
		if j.Telecommuting {
			locs = append(locs, "Remote")
		}
		rj := RawJob{
			SourceID:        j.Shortcode,
			URL:             j.URL,
			ApplyURL:        j.ApplicationURL,
			Title:           strings.TrimSpace(j.Title),
			Department:      j.Department,
			LocationText:    joinNonEmpty(" / ", locs...),
			CityHint:        j.City,
			CountryHint:     country,
			EmploymentHint:  employmentFromLabel(j.EmploymentType),
			DescriptionHTML: j.Description,
			PostedAt:        timeFrom(contract.FirstNonEmpty(j.PublishedOn, j.CreatedAt)),
		}
		if j.Telecommuting {
			rj.RemoteHint = model.RemoteRemote
		}
		if rj.URL == "" && j.Shortcode != "" {
			rj.URL = fmt.Sprintf("https://apply.workable.com/%s/j/%s/", req.Company.Board, j.Shortcode)
		}
		res.Jobs = append(res.Jobs, rj)
	}
	return res, nil
}
