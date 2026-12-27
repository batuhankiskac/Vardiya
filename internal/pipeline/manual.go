package pipeline

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// AddResult is the outcome of "URL ile ekle".
type AddResult struct {
	JobID   int64  `json:"jobId"`
	Title   string `json:"title"`
	Company string `json:"company"`
	Created bool   `json:"created"`    // false when the URL was already in the pool
	Queued  bool   `json:"queued"`     // extraction was queued
	FromLD  bool   `json:"fromJsonLd"` // page had schema.org JobPosting data
	Warning string `json:"warning"`    // e.g. no provider configured yet
}

// AddByURL fetches one job page the user pasted, stores it as source
// "manual" and queues extraction. JSON-LD JobPosting is used when the page
// has it; otherwise the readable page text becomes the description and the
// LLM extraction fills the fields. robots.txt is honoured.
func (p *Pipeline) AddByURL(ctx context.Context, f *webfetch.Fetcher, rawURL string) (AddResult, error) {
	var res AddResult
	pageURL, ok := webfetch.ValidHTTPURL(rawURL)
	if !ok {
		return res, i18n.NewError("pipeline.enterAValidHttpS")
	}
	raw, org, fromLD, err := fetchRawJob(ctx, f, pageURL)
	if err != nil {
		return res, err
	}
	return p.addManual(ctx, pageURL, raw, org, fromLD)
}

// AddPage is AddByURL for a page the user has open in the browser and sent to
// the app: html is what the browser shows, so nothing is downloaded.
func (p *Pipeline) AddPage(ctx context.Context, rawURL, html string) (AddResult, error) {
	pageURL, ok := webfetch.ValidHTTPURL(rawURL)
	if !ok {
		return AddResult{}, i18n.NewError("pipeline.enterAValidHttpS")
	}
	if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil && routeFragment(u.Fragment) {
		pageURL += "#" + u.EscapedFragment()
	}
	raw, org, fromLD, err := rawJobFromPage(pageURL, html)
	if err != nil {
		return AddResult{}, err
	}
	return p.addManual(ctx, pageURL, raw, org, fromLD)
}

// routeFragment: a single-page app may keep the open posting behind the "#"
// ("#/ilan/2", "#!job=2"); "#apply" is only a place on the page.
func routeFragment(f string) bool { return strings.HasPrefix(f, "/") || strings.HasPrefix(f, "!") }

// addManual stores a job the user added by hand and queues its extraction.
func (p *Pipeline) addManual(ctx context.Context, pageURL string, raw sources.RawJob, org string, fromLD bool) (AddResult, error) {
	res := AddResult{FromLD: fromLD}
	raw.SourceID = pageURL // one manual job per URL
	if org == "" {
		if u, err := url.Parse(pageURL); err == nil {
			org = strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	slug := strings.ReplaceAll(textnorm.Key(org), " ", "-")
	job := collect.Normalize(model.Company{Slug: "manual-" + slug, Name: org, ATS: model.ATSManual}, raw)
	job.CanonicalKey += "|" + pageKey(pageURL) // two branches of a hospital both look for a "Nurse"
	res.Title, res.Company = job.Title, job.Company
	known, err := p.collectedJob(ctx, pageURL, job)
	if err != nil {
		return res, err
	}
	if known == 0 {
		ids, inserted, err := p.Store.UpsertJobs(ctx, model.FormatTime(p.Now()), []model.Job{job})
		if err != nil {
			return res, err
		}
		known, res.Created = ids[0], inserted > 0
	}
	if res.JobID, err = p.Store.KeptJob(ctx, known); err != nil {
		return res, err
	}

	n, qerr := p.EnqueueExtraction(ctx, []int64{res.JobID}, false, store.PriorityUserSingle)
	switch {
	case qerr != nil && llm.IsPermanent(qerr):
		res.Warning = i18n.L("pipeline.addedNoProvider")
	case qerr != nil:
		return res, qerr
	default:
		res.Queued = n > 0
	}
	return res, nil
}

// collectedJob finds the open job a source has already brought from this page
// (0 = none). The title must agree too: some boards give all their jobs one
// address. A page the user added before stays the user's own job. A posting
// known from an alert mail has no text of its own and takes that of the page.
func (p *Pipeline) collectedJob(ctx context.Context, pageURL string, job model.Job) (int64, error) {
	u, err := url.Parse(pageURL)
	if err != nil {
		return 0, nil
	}
	if own, err := p.Store.HasCanonicalKey(ctx, job.CanonicalKey); err != nil || own {
		return 0, err
	}
	posts, err := p.Store.OpenPostingsAt(ctx, strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."))
	if err != nil {
		return 0, err
	}
	key := pageKey(pageURL)
	for _, s := range posts {
		if textnorm.Key(s.Title) != textnorm.Key(job.Title) || pageKey(s.URL) != key && pageKey(s.ApplyURL) != key {
			continue
		}
		if strings.HasPrefix(s.Source, emailimport.SourcePrefix) && len(job.DescriptionText) > s.TextLen {
			job.Source, job.CompanySlug, job.SourceID, job.CanonicalKey = model.ATS(s.Source), s.CompanySlug, s.SourceID, s.CanonicalKey
			if _, _, err := p.Store.UpsertJobs(ctx, model.FormatTime(p.Now()), []model.Job{job}); err != nil {
				return 0, err
			}
		}
		return s.JobID, nil
	}
	return 0, nil
}

// visitParams say where a visitor came from, not which page is shown.
var visitParams = []string{"gclid", "fbclid", "msclkid", "trk", "trackingid", "refid", "gh_src", "lever-source"}

// pageKey names one page: its address without the parameters that only say where the visitor came from.
func pageKey(pageURL string) string {
	u, err := url.Parse(pageURL)
	if err != nil {
		return textnorm.Key(pageURL)
	}
	q := u.Query()
	for k := range q {
		switch l := strings.ToLower(k); {
		case strings.HasPrefix(l, "utm_"), slices.Contains(visitParams, l):
			q.Del(k)
		}
	}
	key := strings.TrimPrefix(u.Host, "www.") + u.Path + " " + q.Encode()
	if routeFragment(u.Fragment) {
		key += " " + u.Fragment
	}
	return textnorm.Key(key)
}

// fetchRawJob downloads one job page (robots.txt honoured) and turns it into
// a RawJob: JSON-LD JobPosting when the page has it, else the readable page
// text. Shared by "URL ile ekle" and the e-mail import.
func fetchRawJob(ctx context.Context, f *webfetch.Fetcher, pageURL string) (raw sources.RawJob, org string, fromLD bool, err error) {
	pg, err := f.FetchPage(ctx, pageURL)
	switch {
	case errors.Is(err, webfetch.ErrDisallowed):
		return raw, "", false, fmt.Errorf(i18n.L("pipeline.weCannotAddThisPage"), err)
	case errors.Is(err, webfetch.ErrGone):
		return raw, "", false, i18n.NewError("pipeline.pageNotFound404410")
	case err != nil:
		return raw, "", false, err
	}
	return rawJobFromPage(pageURL, pg.HTML)
}

// rawJobFromPage reads the posting out of a page's HTML.
func rawJobFromPage(pageURL, html string) (raw sources.RawJob, org string, fromLD bool, err error) {
	meta, text := webfetch.ReadableText(html)
	if jp := openPosting(webfetch.ParseJobPostings(html), pageURL, meta); jp != nil {
		return webfetch.RawFromJobPosting(*jp, pageURL, text), jp.OrgName, true, nil
	}
	title := contract.FirstNonEmpty(meta.H1, meta.Title)
	if meta.Title != "" && textnorm.Key(title) == textnorm.Key(meta.SiteName) {
		title = meta.Title // the heading is the logo of the site
	}
	if title == "" || len(text) < 80 {
		return raw, "", false, i18n.NewError("pipeline.noPostingTextFoundOn")
	}
	raw = sources.RawJob{SourceID: pageURL, URL: pageURL, ApplyURL: pageURL, Title: title, DescriptionHTML: webfetch.TextToHTML(text)}
	return raw, meta.SiteName, false, nil
}

// openPosting picks the JSON-LD block of the posting the page shows. A list or
// a single-page app may carry the blocks of others, also only that of the job
// opened before (nil = the page text is read instead).
func openPosting(jps []webfetch.JobPostingLD, pageURL string, meta webfetch.PageMeta) *webfetch.JobPostingLD {
	if len(jps) == 0 {
		return nil
	}
	page, _ := url.Parse(pageURL)
	key := pageKey(pageURL)
	heading := postingTitle(meta.H1 + " " + meta.Title)
	titled := func(jp webfetch.JobPostingLD) bool {
		t := postingTitle(jp.Title)
		return t != "" && (strings.Contains(" "+heading+" ", " "+t+" ") || meta.H1 != "" && strings.Contains(" "+t+" ", " "+postingTitle(meta.H1)+" "))
	}
	for i := range jps {
		if jps[i].ApplyURL != "" && pageKey(jps[i].ApplyURL) == key {
			return &jps[i]
		}
	}
	for i := range jps {
		if titled(jps[i]) {
			return &jps[i]
		}
	}
	// Its own address often differs harmlessly (a canonical link), so only one
	// of the same site under another heading is taken for another posting.
	if u, err := url.Parse(jps[0].ApplyURL); page != nil && err == nil && jps[0].ApplyURL != "" && meta.H1 != "" && u.Path != "" && u.Path != "/" &&
		strings.TrimPrefix(u.Host, "www.") == strings.TrimPrefix(page.Host, "www.") {
		return nil
	}
	return &jps[0]
}

var titleExtras = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)

// postingTitle is a title for comparing, without "(m/f/d)" and the like.
func postingTitle(s string) string { return textnorm.Key(titleExtras.ReplaceAllString(s, " ")) }
