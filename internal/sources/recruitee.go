package sources

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Recruitee reads GET https://{board}.recruitee.com/api/offers/ (BaseURLPattern
// holds the %s for the board). An unknown board answers 404.
type Recruitee struct {
	BaseURLPattern string
}

func (r *Recruitee) ATS() model.ATS { return model.ATSRecruitee }

type recruiteeResponse struct {
	Offers []struct {
		ID                 int64  `json:"id"`
		Title              string `json:"title"`
		Status             string `json:"status"`
		CareersURL         string `json:"careers_url"`
		CareersApplyURL    string `json:"careers_apply_url"`
		Location           string `json:"location"`
		City               string `json:"city"`
		Country            string `json:"country"`
		CountryCode        string `json:"country_code"`
		Remote             bool   `json:"remote"`
		Hybrid             bool   `json:"hybrid"`
		OnSite             bool   `json:"on_site"`
		EmploymentTypeCode string `json:"employment_type_code"`
		Department         string `json:"department"`
		Description        string `json:"description"`
		Requirements       string `json:"requirements"`
		PublishedAt        string `json:"published_at"`
		CloseAt            string `json:"close_at"`
		// Seen with null values only: numbers and texts are both read.
		Salary struct {
			Min      any    `json:"min"`
			Max      any    `json:"max"`
			Currency string `json:"currency"`
			Period   string `json:"period"`
		} `json:"salary"`
		Locations []struct {
			City    string `json:"city"`
			Country string `json:"country"`
		} `json:"locations"`
	} `json:"offers"`
}

func (r *Recruitee) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	u := fmt.Sprintf(r.BaseURLPattern, req.Company.Board) + "/api/offers/"
	var body recruiteeResponse
	nm, etag, lm, err := getJSON(ctx, c, "GET", u, nil, &req, &body)
	if err != nil {
		return Result{}, err
	}
	res := Result{NotModified: nm, ETag: etag, LastModified: lm}
	if nm {
		return res, nil
	}
	if body.Offers == nil {
		return Result{}, errNoList
	}
	for _, o := range body.Offers {
		if o.Status != "" && o.Status != "published" {
			continue
		}
		loc := o.Location
		// Recruitee puts "Remote job" in location for remote offers; keep the
		// concrete city next to it so city filters still work.
		if o.City != "" && !strings.Contains(strings.ToLower(loc), strings.ToLower(o.City)) {
			loc = joinNonEmpty(" · ", o.City, loc)
		}
		// location and city name the first place only.
		for _, l := range o.Locations {
			if c := textnorm.Key(l.City); c != "" && !strings.Contains(" "+textnorm.Key(loc)+" ", " "+c+" ") {
				loc = joinNonEmpty(" / ", loc, joinNonEmpty(", ", l.City, l.Country))
			}
		}
		rj := RawJob{
			SourceID:        strconv.FormatInt(o.ID, 10),
			URL:             o.CareersURL,
			ApplyURL:        o.CareersApplyURL,
			Title:           strings.TrimSpace(o.Title),
			Department:      o.Department,
			LocationText:    loc,
			CityHint:        o.City,
			CountryHint:     contract.FirstNonEmpty(o.CountryCode, o.Country),
			EmploymentHint:  employmentFromLabel(o.EmploymentTypeCode),
			DescriptionHTML: o.Description + o.Requirements,
			PostedAt:        timeFrom(o.PublishedAt),
			DeadlineAt:      timeFrom(wholeDay(o.CloseAt)),
		}
		if pay := salaryText(payNumber(o.Salary.Min), payNumber(o.Salary.Max), o.Salary.Currency); pay != "" {
			rj.SalaryText = strings.TrimSpace(pay + " " + PayInterval(o.Salary.Period))
		}
		switch {
		case o.Remote:
			rj.RemoteHint = model.RemoteRemote
		case o.Hybrid:
			rj.RemoteHint = model.RemoteHybrid
		case o.OnSite:
			rj.RemoteHint = model.RemoteOnsite
		}
		res.Jobs = append(res.Jobs, rj)
	}
	return res, nil
}

// payNumber reads 3000 and "3000.0"; anything else is no amount.
func payNumber(v any) float64 {
	switch v := v.(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f
	}
	return 0
}
