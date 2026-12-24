package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Kariyer reads the public JSON gateway behind kariyer.net's candidate site:
//
//	POST {BaseURL}/search  {currentPage,size,sortType,sortDirection,keyword}
//	GET  {BaseURL}/job?jobId=<id>        (description, closing date)
//
// It needs no cookie or token (verified 2026-12-16; documented by the MIT
// project career-ops). The HTML pages are behind a bot challenge and are
// never fetched. It is an undocumented API: a few small searches per run
// (collect spaces them >= 2.5 s apart), PageSize rows each, and at most
// DetailLimit detail requests for postings that match the keyword filter and
// are not stored yet. If the gateway changes or starts refusing, the source
// reports the error and Vardiya works without it.
type Kariyer struct {
	BaseURL     string
	SiteURL     string // origin joined with relative jobUrl values
	PageSize    int
	DetailLimit int
}

// kariyerDefaultQueries is one empty keyword: the newest postings of every
// profession (verified live: the gateway returns the unfiltered list).
// QueriesFromProfile derives narrower phrases from the user's profile.
var kariyerDefaultQueries = []string{""}

func (k *Kariyer) ATS() model.ATS { return model.ATSKariyer }

type kariyerSearch struct {
	Data struct {
		Jobs struct {
			Items []kariyerItem `json:"items"`
		} `json:"jobs"`
	} `json:"data"`
}

type kariyerItem struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	CompanyName  string `json:"companyName"`
	JobURL       string `json:"jobUrl"`
	LocationText string `json:"locationText"`
	AllLocations string `json:"allLocations"`
	WorkType     string `json:"workType"`
	WorkModel    string `json:"workModel"`
	ShowTime     string `json:"showTime"`
	PostingDate  string `json:"postingDate"`
	Locations    []struct {
		CountryName string `json:"countryName"`
		CityName    string `json:"cityName"`
	} `json:"locations"`
	Redirected *struct {
		URL string `json:"redirectedJobUrl"`
	} `json:"redirectedInformation"`
}

type kariyerDetail struct {
	Data struct {
		General struct {
			QualificationsHTML string `json:"qualificationsWithHtml"`
			ClosingDate        string `json:"closingDate"`
		} `json:"jobGeneralInformation"`
	} `json:"data"`
}

// trt is Turkey's fixed UTC+3 (no DST since 2016); showTime has no offset.
var trt = time.FixedZone("TRT", 3*3600)

func (k *Kariyer) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	var res Result
	seen := map[int64]bool{}
	var fresh, retry []int // indexes into res.Jobs worth a detail request
	for _, q := range queriesOr(req.Company, kariyerDefaultQueries...) {
		body, _ := json.Marshal(map[string]any{
			"currentPage": 1, "size": max(k.PageSize, 1),
			"sortType": "SortByDate", "sortDirection": "Descending", "keyword": q,
		})
		var out kariyerSearch
		if _, _, _, err := getJSON(ctx, c, "POST", k.BaseURL+"/search", bytes.NewReader(body), nil, &out); err != nil {
			return Result{}, err
		}
		if out.Data.Jobs.Items == nil {
			return Result{}, errNoList
		}
		for _, it := range out.Data.Jobs.Items {
			if it.ID == 0 || seen[it.ID] || strings.TrimSpace(it.Title) == "" {
				continue
			}
			seen[it.ID] = true
			rj := k.raw(it)
			if known := req.Known[rj.SourceID]; (!known || req.Thin[rj.SourceID]) && MatchKeywords(req.Company.Keywords, rj.Title, rj.Department) {
				if known {
					retry = append(retry, len(res.Jobs))
				} else {
					fresh = append(fresh, len(res.Jobs))
				}
			}
			res.Jobs = append(res.Jobs, rj)
		}
	}
	// Postings beyond the cap are left out of this run: once stored they count
	// as known and would never get a description.
	later := map[int]bool{}
	for n, i := range withRetries(fresh, retry, k.DetailLimit) {
		if n >= k.DetailLimit {
			later[i] = true
			continue
		}
		var d kariyerDetail
		u := k.BaseURL + "/job?jobId=" + url.QueryEscape(res.Jobs[i].SourceID)
		if _, _, _, err := getJSON(ctx, c, "GET", u, nil, nil, &d); err != nil {
			// A failed detail must not fail the run: the listing is still good.
			continue
		}
		res.Jobs[i].DescriptionHTML = d.Data.General.QualificationsHTML
		res.Jobs[i].DeadlineAt = parseTurkishDate(d.Data.General.ClosingDate)
	}
	if len(later) > 0 {
		kept := res.Jobs[:0]
		for i, rj := range res.Jobs {
			if !later[i] {
				kept = append(kept, rj)
			}
		}
		res.Jobs = kept
	}
	return res, nil
}

func (k *Kariyer) raw(it kariyerItem) RawJob {
	rj := RawJob{
		SourceID:     strconv.FormatInt(it.ID, 10),
		URL:          strings.TrimRight(k.SiteURL, "/") + it.JobURL,
		Title:        strings.TrimSpace(it.Title),
		Company:      strings.TrimSpace(it.CompanyName),
		LocationText: strings.TrimSpace(contract.FirstNonEmpty(it.AllLocations, it.LocationText)),
		PostedAt:     kariyerTime(it.ShowTime, it.PostingDate),
	}
	if it.Redirected != nil && strings.HasPrefix(it.Redirected.URL, "https://") && !strings.Contains(it.Redirected.URL, "the-network.com") {
		rj.ApplyURL = it.Redirected.URL
	}
	if len(it.Locations) > 0 {
		rj.CityHint, rj.CountryHint = it.Locations[0].CityName, it.Locations[0].CountryName
	}
	switch strings.ToLower(it.WorkModel) {
	case "remote":
		rj.RemoteHint = model.RemoteRemote
	case "hybrid":
		rj.RemoteHint = model.RemoteHybrid
	case "onsite":
		rj.RemoteHint = model.RemoteOnsite
	}
	rj.EmploymentHint = employmentFromLabel(it.WorkType)
	return rj
}

func kariyerTime(showTime, date string) string {
	if t, err := time.ParseInLocation("2006-01-02T15:04", showTime, trt); err == nil {
		return model.FormatTime(t)
	}
	if t, err := time.ParseInLocation("2006-01-02", date, trt); err == nil {
		return model.FormatTime(t)
	}
	return ""
}

var turkishMonths = map[string]time.Month{
	"ocak": 1, "şubat": 2, "mart": 3, "nisan": 4, "mayıs": 5, "haziran": 6,
	"temmuz": 7, "ağustos": 8, "eylül": 9, "ekim": 10, "kasım": 11, "aralık": 12,
}

// parseTurkishDate parses "30 Aralık 2026" (end of that day, Turkey time).
func parseTurkishDate(s string) string {
	f := strings.Fields(strings.ToLower(strings.TrimSpace(s)))
	if len(f) != 3 {
		return ""
	}
	day, err1 := strconv.Atoi(f[0])
	year, err2 := strconv.Atoi(f[2])
	month, ok := turkishMonths[f[1]]
	if err1 != nil || err2 != nil || !ok {
		return ""
	}
	return model.FormatTime(time.Date(year, month, day, 23, 59, 0, 0, trt))
}
