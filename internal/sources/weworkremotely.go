package sources

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// WeWorkRemotely reads the public RSS feeds
// {BaseURL}/categories/<feed>.rss, one per entry of Company.Queries (default
// the site-wide feed of every category). Titles are "Company: Role". The
// job URL is the weworkremotely.com page (attribution), without RSS utm
// parameters.
type WeWorkRemotely struct {
	BaseURL string
}

func (w *WeWorkRemotely) ATS() model.ATS { return model.ATSWeWorkRemotely }

type wwrFeed struct {
	XMLName xml.Name `xml:"rss"`
	Items   []struct {
		Title       string `xml:"title"`
		Region      string `xml:"region"`
		Category    string `xml:"category"`
		Type        string `xml:"type"`
		Description string `xml:"description"`
		PubDate     string `xml:"pubDate"`
		GUID        string `xml:"guid"`
		Link        string `xml:"link"`
	} `xml:"channel>item"`
}

// wwrAllFeed is the pseudo category of the site-wide feed (/remote-jobs.rss,
// every profession); other queries are category names under /categories/.
const wwrAllFeed = "all"

func (w *WeWorkRemotely) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	var res Result
	seen := map[string]bool{}
	for _, feed := range queriesOr(req.Company, wwrAllFeed) {
		feedURL := fmt.Sprintf("%s/categories/%s.rss", w.BaseURL, feed)
		if feed == wwrAllFeed {
			feedURL = w.BaseURL + "/remote-jobs.rss"
		}
		b, err := getBytes(ctx, c, feedURL, "application/rss+xml, application/xml")
		if err != nil {
			return Result{}, err
		}
		var f wwrFeed
		if err := xml.Unmarshal(b, &f); err != nil {
			return Result{}, fmt.Errorf("decode %s feed: %w", feed, err)
		}
		for _, it := range f.Items {
			u := strings.TrimSpace(it.GUID)
			if u == "" {
				u = strings.TrimSpace(it.Link)
			}
			if u == "" || seen[u] {
				continue
			}
			seen[u] = true
			company, role, ok := strings.Cut(it.Title, ": ")
			if !ok {
				company, role = "", it.Title
			}
			posted := ""
			if t, err := time.Parse(time.RFC1123Z, strings.TrimSpace(it.PubDate)); err == nil {
				posted = model.FormatTime(t)
			}
			res.Jobs = append(res.Jobs, RawJob{
				SourceID:        u[strings.LastIndex(u, "/")+1:],
				URL:             u,
				Title:           strings.TrimSpace(role),
				Company:         strings.TrimSpace(company),
				Department:      it.Category,
				LocationText:    joinNonEmpty(" · ", "Remote", it.Region),
				RemoteHint:      model.RemoteRemote,
				EmploymentHint:  employmentFromLabel(it.Type),
				DescriptionHTML: it.Description,
				PostedAt:        posted,
			})
		}
	}
	return res, nil
}
