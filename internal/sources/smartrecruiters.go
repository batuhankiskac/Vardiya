package sources

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// SmartRecruiters reads the public Posting API:
//
//	GET {base}/v1/companies/{board}/postings?limit=100&offset=N[&country=xx]
//	GET {base}/v1/companies/{board}/postings/{id}   (description, URLs)
//
// The list has no description, so every posting costs one detail request.
// Keep SmartRecruiters companies narrow with Company.Countries (verified: the
// API filters server-side with ?country=tr). Caveat from research: unknown
// company ids also answer 200 with totalFound=0, so an empty board is not an
// error signal; companies.yaml only lists ids verified to return postings.
type SmartRecruiters struct {
	BaseURL string
	// MaxPostings caps detail requests per company (0 = 300). A board larger
	// than this fails instead of returning a partial listing.
	MaxPostings int
}

func (s *SmartRecruiters) ATS() model.ATS { return model.ATSSmartRecruiters }

type srLocation struct {
	City         string `json:"city"`
	Country      string `json:"country"`
	Remote       bool   `json:"remote"`
	Hybrid       bool   `json:"hybrid"`
	FullLocation string `json:"fullLocation"`
}

type srPosting struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	ReleasedDate     string                 `json:"releasedDate"`
	Location         srLocation             `json:"location"`
	Department       struct{ Label string } `json:"department"`
	Function         struct{ Label string } `json:"function"`
	TypeOfEmployment struct{ Label string } `json:"typeOfEmployment"`
	ExperienceLevel  struct{ ID string }    `json:"experienceLevel"`
}

type srList struct {
	TotalFound int         `json:"totalFound"`
	Content    []srPosting `json:"content"`
}

type srDetail struct {
	PostingURL string `json:"postingUrl"`
	ApplyURL   string `json:"applyUrl"`
	JobAd      struct {
		Sections map[string]struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"sections"`
	} `json:"jobAd"`
}

func (s *SmartRecruiters) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	maxN := s.MaxPostings
	if maxN <= 0 {
		maxN = 300
	}
	board := url.PathEscape(req.Company.Board)
	countries := req.Company.Countries
	if len(countries) == 0 {
		countries = []string{""}
	}
	var res Result
	// All pages first, the slow details after them: a posting taken down in
	// between would shift the next page and hide one that is still online.
	var postings []srPosting
	seen := map[string]bool{}
	for _, cc := range countries {
		total := 0
		for offset := 0; ; {
			u := fmt.Sprintf("%s/v1/companies/%s/postings?limit=100&offset=%d", s.BaseURL, board, offset)
			if cc != "" {
				u += "&country=" + url.QueryEscape(strings.ToLower(cc))
			}
			var list srList
			if _, _, _, err := getJSON(ctx, c, "GET", u, nil, nil, &list); err != nil {
				return Result{}, err
			}
			if list.Content == nil || len(list.Content) == 0 && offset < list.TotalFound {
				return Result{}, errNoList // an incomplete listing would close the rest
			}
			if list.TotalFound > maxN {
				return Result{}, fmt.Errorf("smartrecruiters board %q has %d postings (cap %d); narrow it with countries", req.Company.Board, list.TotalFound, maxN)
			}
			if offset > 0 && list.TotalFound < total {
				return Result{}, fmt.Errorf("smartrecruiters board %q changed while it was read", req.Company.Board)
			}
			total = list.TotalFound
			for _, p := range list.Content {
				if p.ID == "" {
					return Result{}, errNoList
				}
				if seen[p.ID] {
					continue
				}
				seen[p.ID] = true
				postings = append(postings, p)
			}
			offset += len(list.Content) // a page may be shorter than asked for
			if len(list.Content) == 0 || offset >= list.TotalFound {
				break
			}
		}
	}
	for _, p := range postings {
		var d srDetail
		du := fmt.Sprintf("%s/v1/companies/%s/postings/%s", s.BaseURL, board, url.PathEscape(p.ID))
		if _, _, _, err := getJSON(ctx, c, "GET", du, nil, nil, &d); errors.Is(err, ErrBoardNotFound) {
			continue // taken down since the listing
		} else if err != nil {
			return Result{}, err
		}
		var desc strings.Builder
		for _, key := range []string{"companyDescription", "jobDescription", "qualifications", "additionalInformation"} {
			if sec, ok := d.JobAd.Sections[key]; ok && strings.TrimSpace(sec.Text) != "" {
				fmt.Fprintf(&desc, "<h3>%s</h3>%s", htmlEscape(sec.Title), sec.Text)
			}
		}
		rj := RawJob{
			SourceID:        p.ID,
			URL:             d.PostingURL,
			ApplyURL:        d.ApplyURL,
			Title:           strings.TrimSpace(p.Name),
			Department:      joinNonEmpty(" · ", p.Department.Label, p.Function.Label),
			LocationText:    strings.Trim(strings.ReplaceAll(p.Location.FullLocation, ", ,", ","), " ,"),
			CityHint:        p.Location.City,
			CountryHint:     p.Location.Country,
			EmploymentHint:  employmentFromLabel(p.TypeOfEmployment.Label),
			DescriptionHTML: desc.String(),
			PostedAt:        timeFrom(p.ReleasedDate),
		}
		if p.ExperienceLevel.ID == "internship" {
			rj.EmploymentHint = model.EmploymentInternship
		}
		switch {
		case p.Location.Remote:
			rj.RemoteHint = model.RemoteRemote
		case p.Location.Hybrid:
			rj.RemoteHint = model.RemoteHybrid
		}
		if rj.URL == "" {
			rj.URL = fmt.Sprintf("https://jobs.smartrecruiters.com/%s/%s", board, p.ID)
		}
		res.Jobs = append(res.Jobs, rj)
	}
	if len(res.Jobs) == 0 && len(seen) > 1 {
		return Result{}, ErrBoardNotFound // no detail page answers: an empty result would close the board
	}
	return res, nil
}
