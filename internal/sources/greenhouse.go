package sources

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Greenhouse reads GET {base}/v1/boards/{board}/jobs?content=true.
// The same host also serves EU-hosted boards (job-boards.eu.greenhouse.io),
// verified with the "dreamgames" board. "content" is entity-escaped HTML.
type Greenhouse struct {
	BaseURL string
}

func (g *Greenhouse) ATS() model.ATS { return model.ATSGreenhouse }

type ghResponse struct {
	Jobs []struct {
		ID                  int64  `json:"id"`
		Title               string `json:"title"`
		AbsoluteURL         string `json:"absolute_url"`
		UpdatedAt           string `json:"updated_at"`
		FirstPublished      string `json:"first_published"`
		ApplicationDeadline any    `json:"application_deadline"`
		Content             string `json:"content"`
		Location            struct {
			Name string `json:"name"`
		} `json:"location"`
		Departments []struct {
			Name string `json:"name"`
		} `json:"departments"`
		Offices []struct {
			Name     string `json:"name"`
			Location string `json:"location"`
		} `json:"offices"`
		Metadata []struct {
			Name  string `json:"name"`
			Value any    `json:"value"`
		} `json:"metadata"`
	} `json:"jobs"`
}

func (g *Greenhouse) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	u := fmt.Sprintf("%s/v1/boards/%s/jobs?content=true", g.BaseURL, url.PathEscape(req.Company.Board))
	var body ghResponse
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
		rj := RawJob{
			SourceID:        strconv.FormatInt(j.ID, 10),
			URL:             j.AbsoluteURL,
			Title:           strings.TrimSpace(j.Title),
			LocationText:    strings.TrimSpace(j.Location.Name),
			DescriptionHTML: html.UnescapeString(j.Content),
			PostedAt:        timeFrom(j.FirstPublished),
		}
		if rj.PostedAt == "" {
			rj.PostedAt = timeFrom(j.UpdatedAt)
		}
		if d, ok := j.ApplicationDeadline.(string); ok {
			rj.DeadlineAt = timeFrom(wholeDay(d))
		}
		if len(j.Departments) > 0 {
			rj.Department = j.Departments[0].Name
		}
		if rj.LocationText == "" && len(j.Offices) > 0 {
			rj.LocationText = j.Offices[0].Name
		}
		for _, m := range j.Metadata {
			name := strings.ToLower(m.Name)
			v, ok := m.Value.(string)
			if !ok {
				continue
			}
			if strings.Contains(name, "time type") || strings.Contains(name, "employment type") || strings.Contains(name, "job type") {
				if h := employmentFromLabel(v); h != model.EmploymentUnknown { // "Job Type: Corporate"
					rj.EmploymentHint = h
				}
			}
		}
		res.Jobs = append(res.Jobs, rj)
	}
	return res, nil
}

var (
	reFullLabel = regexp.MustCompile(`fulltime|tamzamanli|tamsureli`)
	rePartLabel = regexp.MustCompile(`parttime|yarizamanli|kismizamanli|kismisureli`)
)

// notIntern takes out the longer words that begin with "intern".
var notIntern = strings.NewReplacer("international", "", "internal", "")

// employmentFromLabel maps free-form board labels ("Full time", "FullTime",
// "Intern", "Contract") to an employment type hint.
func employmentFromLabel(s string) model.EmploymentType {
	k := strings.ToLower(strings.NewReplacer("-", "", "_", "", " ", "").Replace(s))
	k = notIntern.Replace(k)
	switch {
	case k == "":
		return model.EmploymentUnknown
	case strings.Contains(k, "intern") || strings.Contains(k, "staj") || strings.Contains(k, "trainee"):
		return model.EmploymentInternship
	case reFullLabel.MatchString(textnorm.Fold(k)) && rePartLabel.MatchString(textnorm.Fold(k)):
		return model.EmploymentUnknown // "Full-time or part-time": either
	case strings.Contains(k, "parttime"):
		return model.EmploymentPartTime
	case strings.Contains(k, "contract") || strings.Contains(k, "temporary") || strings.Contains(k, "freelance") || strings.Contains(k, "fixedterm"):
		return model.EmploymentContract
	case strings.Contains(k, "fulltime") || strings.Contains(k, "permanent"):
		return model.EmploymentFullTime
	}
	switch f := textnorm.Fold(k); { // free-form labels of Turkish employers
	case strings.Contains(f, "yarizamanli") || strings.Contains(f, "kismizamanli") || strings.Contains(f, "kismisureli"):
		return model.EmploymentPartTime
	case strings.Contains(f, "sozlesmeli") || strings.Contains(f, "gecici"):
		return model.EmploymentContract
	case strings.Contains(f, "tamzamanli") || strings.Contains(f, "tamsureli"):
		return model.EmploymentFullTime
	}
	return model.EmploymentUnknown
}
