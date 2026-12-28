package sources

import (
	"context"
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Lever reads GET {base}/v0/postings/{board}?mode=json, which returns every
// published posting as a JSON array (no paging needed without limit=).
// Companies hosted in Lever's EU region use api.eu.lever.co (Region "eu").
type Lever struct {
	BaseURL   string
	EUBaseURL string
}

func (l *Lever) ATS() model.ATS { return model.ATSLever }

type leverPosting struct {
	ID          string `json:"id"`
	Text        string `json:"text"`
	HostedURL   string `json:"hostedUrl"`
	ApplyURL    string `json:"applyUrl"`
	CreatedAt   int64  `json:"createdAt"`
	Country     string `json:"country"`
	Workplace   string `json:"workplaceType"`
	Description string `json:"description"`
	Additional  string `json:"additional"`
	Categories  struct {
		Commitment   string   `json:"commitment"`
		Department   string   `json:"department"`
		Location     string   `json:"location"`
		Team         string   `json:"team"`
		AllLocations []string `json:"allLocations"`
	} `json:"categories"`
	Lists []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	} `json:"lists"`
	SalaryRange *struct {
		Min      float64 `json:"min"`
		Max      float64 `json:"max"`
		Currency string  `json:"currency"`
		Interval string  `json:"interval"`
	} `json:"salaryRange"`
}

func (l *Lever) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	base := l.BaseURL
	if req.Company.Region == "eu" && l.EUBaseURL != "" {
		base = l.EUBaseURL
	}
	u := fmt.Sprintf("%s/v0/postings/%s?mode=json", base, url.PathEscape(req.Company.Board))
	var body []leverPosting
	nm, etag, lm, err := getJSON(ctx, c, "GET", u, nil, &req, &body)
	if err != nil {
		return Result{}, err
	}
	res := Result{NotModified: nm, ETag: etag, LastModified: lm}
	if nm {
		return res, nil
	}
	if body == nil { // "null"; an empty board is "[]"
		return Result{}, errNoList
	}
	for _, p := range body {
		var desc strings.Builder
		desc.WriteString(p.Description)
		for _, li := range p.Lists {
			fmt.Fprintf(&desc, "<h3>%s</h3><ul>%s</ul>", html.EscapeString(li.Text), li.Content)
		}
		desc.WriteString(p.Additional)

		loc := p.Categories.Location
		if len(p.Categories.AllLocations) > 1 {
			loc = strings.Join(p.Categories.AllLocations, " / ")
		}
		rj := RawJob{
			SourceID:        p.ID,
			URL:             p.HostedURL,
			ApplyURL:        p.ApplyURL,
			Title:           strings.TrimSpace(p.Text),
			Department:      joinNonEmpty(" · ", p.Categories.Department, p.Categories.Team),
			LocationText:    strings.TrimSpace(loc),
			CountryHint:     p.Country,
			RemoteHint:      remoteFromLabel(p.Workplace),
			EmploymentHint:  employmentFromLabel(p.Categories.Commitment),
			DescriptionHTML: desc.String(),
			PostedAt:        timeFromMillis(p.CreatedAt),
		}
		if s := p.SalaryRange; s != nil && (s.Min > 0 || s.Max > 0) {
			pay := PayAmount(s.Min) + "–" + PayAmount(s.Max)
			switch { // one end only
			case s.Max <= 0:
				pay = PayAmount(s.Min)
			case s.Min <= 0:
				pay = "max. " + PayAmount(s.Max)
			}
			rj.SalaryText = strings.TrimSpace(fmt.Sprintf("%s %s %s", pay, s.Currency, PayInterval(s.Interval)))
		}
		res.Jobs = append(res.Jobs, rj)
	}
	return res, nil
}

// PayAmount writes an amount in at most two decimals: salary.Parse reads
// "28.125" (58,500 a year by the hour) as 28,125.
func PayAmount(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

// reHalfPay: "semi-month-salary" is no monthly pay.
var reHalfPay = regexp.MustCompile(`\b(semi|bi)[-_ ]?(week|month)`)

// PayInterval turns "per-year-salary", "per-hour-wage" or "YEAR" into "per year" and
// "per hour", the form salary.Parse reads.
func PayInterval(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if m := reHalfPay.FindStringSubmatch(s); m != nil {
		return m[1] + "-" + m[2] + "ly" // salary.Parse reads no amount from it
	}
	for _, u := range []string{"year", "month", "week", "day", "hour"} {
		if strings.Contains(s, u) {
			return "per " + u
		}
	}
	return s
}

// remoteFromLabel maps board workplace labels ("onsite", "OnSite", "Remote",
// "hybrid", "unspecified") to a hint.
func remoteFromLabel(s string) model.Remote {
	k := strings.ToLower(strings.NewReplacer("-", "", "_", "", " ", "").Replace(s))
	switch k {
	case "onsite", "office", "inoffice":
		return model.RemoteOnsite
	case "remote", "fullyremote":
		return model.RemoteRemote
	case "hybrid":
		return model.RemoteHybrid
	}
	return model.RemoteUnknown
}
