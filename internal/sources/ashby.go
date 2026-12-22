package sources

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Ashby reads GET {base}/posting-api/job-board/{board}?includeCompensation=true.
// Postings with isListed=false are skipped (they are not public).
type Ashby struct {
	BaseURL string
}

func (a *Ashby) ATS() model.ATS { return model.ATSAshby }

type ashbyLocation struct {
	Location string `json:"location"`
	Address  struct {
		PostalAddress struct {
			AddressCountry  string `json:"addressCountry"`
			AddressLocality string `json:"addressLocality"`
		} `json:"postalAddress"`
	} `json:"address"`
}

type ashbyResponse struct {
	Jobs []struct {
		ID                 string          `json:"id"`
		Title              string          `json:"title"`
		Department         string          `json:"department"`
		Team               string          `json:"team"`
		EmploymentType     string          `json:"employmentType"`
		Location           string          `json:"location"`
		SecondaryLocations []ashbyLocation `json:"secondaryLocations"`
		PublishedAt        string          `json:"publishedAt"`
		IsListed           *bool           `json:"isListed"`
		IsRemote           *bool           `json:"isRemote"`
		WorkplaceType      string          `json:"workplaceType"`
		Address            struct {
			PostalAddress struct {
				AddressCountry  string `json:"addressCountry"`
				AddressLocality string `json:"addressLocality"`
			} `json:"postalAddress"`
		} `json:"address"`
		JobURL          string `json:"jobUrl"`
		ApplyURL        string `json:"applyUrl"`
		DescriptionHTML string `json:"descriptionHtml"`
		Compensation    *struct {
			Summary string `json:"compensationTierSummary"`
		} `json:"compensation"`
	} `json:"jobs"`
}

func (a *Ashby) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	u := fmt.Sprintf("%s/posting-api/job-board/%s?includeCompensation=true", a.BaseURL, url.PathEscape(req.Company.Board))
	var body ashbyResponse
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
		if j.IsListed != nil && !*j.IsListed {
			continue
		}
		locs := []string{j.Location}
		for _, s := range j.SecondaryLocations {
			locs = append(locs, s.Location)
		}
		rj := RawJob{
			SourceID:        j.ID,
			URL:             j.JobURL,
			ApplyURL:        j.ApplyURL,
			Title:           strings.TrimSpace(j.Title),
			Department:      joinNonEmpty(" · ", j.Department, j.Team),
			LocationText:    joinNonEmpty(" / ", locs...),
			CityHint:        j.Address.PostalAddress.AddressLocality,
			CountryHint:     j.Address.PostalAddress.AddressCountry,
			RemoteHint:      remoteFromLabel(j.WorkplaceType),
			EmploymentHint:  employmentFromLabel(j.EmploymentType),
			DescriptionHTML: j.DescriptionHTML,
			PostedAt:        timeFrom(j.PublishedAt),
		}
		if rj.RemoteHint == model.RemoteUnknown && j.IsRemote != nil && *j.IsRemote {
			rj.RemoteHint = model.RemoteRemote
		}
		if j.Compensation != nil {
			rj.SalaryText = j.Compensation.Summary
		}
		res.Jobs = append(res.Jobs, rj)
	}
	return res, nil
}
