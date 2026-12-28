// Package youthall collects postings from youthall.com, the main Turkish
// student/new-grad platform. It has no API: the sitemaps list job and talent
// program pages, and every job page carries schema.org JobPosting JSON-LD
// (programs carry a Course).
//
// Politeness (spec): robots.txt is honoured by webfetch, requests go through
// the shared rate-limited client (>= 2 s between requests to the host), the
// run is incremental (only new or changed sitemap URLs are fetched, newest
// first, capped per run) and every job keeps its source URL.
package youthall

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// Source is the id used in url_state / source_runs and as job source.
const Source = "youthall"

// MinInterval is the required spacing between requests to youthall.com.
const MinInterval = 2 * time.Second

// URL kinds stored in url_state.kind.
const (
	KindJob     = "job"
	KindProgram = "program"
)

// Crawler runs one incremental Youthall collection.
type Crawler struct {
	Store   *store.Store
	Fetcher *webfetch.Fetcher
	// Base is the site origin (tests point it at an httptest server).
	Base string
	// MaxPages caps page fetches per run (default 60): at 2 s per request a
	// run stays around two minutes; the next run continues with the rest.
	MaxPages int
	Now      func() time.Time
	// Progress, if set, is called after each page (done, total).
	Progress func(done, total int)
}

// Result summarizes a run.
type Result struct {
	Discovered int // URLs in the sitemaps
	Pending    int // new or changed, before the per-run cap
	Fetched    int // pages fetched this run
	NewJobs    int
	Closed     int
	Errors     int
	LastError  string
}

type sitemapEntry struct {
	Loc     string `xml:"loc"`
	Lastmod string `xml:"lastmod"`
}

func parseSitemap(b []byte) ([]sitemapEntry, error) {
	var d struct {
		XMLName  xml.Name
		URLs     []sitemapEntry `xml:"url"`
		Sitemaps []sitemapEntry `xml:"sitemap"`
	}
	if err := xml.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	// A maintenance or login page served with status 200 can be well-formed XML
	// too; reading it as an empty sitemap would close every stored job.
	if d.XMLName.Local != "urlset" && d.XMLName.Local != "sitemapindex" {
		return nil, fmt.Errorf("unexpected root element <%s>", d.XMLName.Local)
	}
	all := append(d.URLs, d.Sitemaps...)
	for i := range all {
		all[i].Loc = strings.TrimSpace(all[i].Loc) // a pretty-printed file wraps it
	}
	return all, nil
}

type target struct {
	url     string
	lastmod string
	kind    string
}

func (c *Crawler) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Run discovers URLs from the sitemaps and fetches the new or changed ones.
func (c *Crawler) Run(ctx context.Context) (res Result, err error) {
	defer func() {
		if ctx.Err() != nil {
			return // stopped: not the source's fault
		}
		msg := ""
		if err != nil {
			msg = err.Error()
		} else if res.LastError != "" {
			msg = res.LastError
		}
		_ = c.Store.RecordSourceRun(context.WithoutCancel(ctx), Source, msg, res.Fetched, res.NewJobs)
	}()
	base := strings.TrimRight(c.Base, "/")
	if base == "" {
		base = "https://www.youthall.com"
	}
	max := c.MaxPages
	if max <= 0 {
		max = 60
	}

	jobsMap, progMap, err := c.discoverSitemaps(ctx, base)
	if err != nil {
		return res, err
	}
	var targets []target
	for _, e := range jobsMap {
		targets = append(targets, target{e.Loc, e.Lastmod, KindJob})
	}
	for _, e := range progMap {
		if strings.HasSuffix(strings.TrimRight(e.Loc, "/"), "/degerlendirmeler") {
			continue // company reviews page of a program, not a posting
		}
		targets = append(targets, target{e.Loc, e.Lastmod, KindProgram})
	}
	res.Discovered = len(targets)

	known, err := c.Store.URLStates(ctx, Source)
	if err != nil {
		return res, err
	}
	var todo []target
	current := map[string]bool{}
	for _, t := range targets {
		current[t.url] = true
		st, ok := known[t.url]
		if !ok || st.Status == "error" || st.Lastmod != t.lastmod {
			todo = append(todo, t)
		}
	}
	res.Pending = len(todo)
	// Jobs before programs, newest lastmod first: what is fresh matters most
	// and a capped run must not starve it.
	failedBefore := func(t target) bool {
		st, ok := known[t.url]
		return ok && st.Status == "error" && st.Lastmod == t.lastmod
	}
	sort.SliceStable(todo, func(i, j int) bool {
		// A page that failed as it is now must not take the slot of a new one.
		if a, b := failedBefore(todo[i]), failedBefore(todo[j]); a != b {
			return b
		}
		if todo[i].kind != todo[j].kind {
			return todo[i].kind == KindJob
		}
		return todo[i].lastmod > todo[j].lastmod
	})
	if len(todo) > max {
		todo = todo[:max]
	}

	// Pages that vanished from a complete sitemap are closed. A sitemap without
	// a single entry is taken for a fault, not for the end of all postings.
	listed := map[string]bool{KindJob: len(jobsMap) > 0, KindProgram: len(progMap) > 0}
	for u, st := range known {
		if !current[u] && listed[st.Kind] && st.Status != "gone" {
			if err := c.Store.CloseJobByURL(ctx, Source, u); err != nil {
				return res, err
			}
			st.Status = "gone"
			st.Lastmod = "" // fetched again if the page comes back, even unchanged
			_ = c.Store.SaveURLState(ctx, st, "")
			if st.JobID != 0 {
				res.Closed++
			}
		}
	}

	// A page that did not change is not read again, but it was seen.
	var seen []int64
	for u := range current {
		if st := known[u]; st.JobID != 0 && st.Status != "gone" {
			seen = append(seen, st.JobID)
		}
	}
	if len(seen) > 0 {
		if err := c.Store.TouchJobs(ctx, Source, model.FormatTime(c.now()), seen); err != nil {
			return res, err
		}
	}

	noData, fresh := 0, 0
	for i, t := range todo {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		newJob, err := c.fetchOne(ctx, t, known[t.url])
		res.Fetched++
		switch {
		case err == nil:
			if newJob {
				res.NewJobs++
			}
		case errors.Is(err, webfetch.ErrGone):
			res.Closed++
		case errors.Is(err, errNoData): // read again on the next run
			noData++
			if !failedBefore(t) {
				fresh++
			}
		default:
			res.Errors++
			res.LastError = err.Error()
			slog.Warn("youthall page failed", "url", t.url, "err", err)
		}
		if c.Progress != nil {
			c.Progress(i+1, len(todo))
		}
	}
	// One odd page is no fault; new pages that all lack data are, and so are
	// old ones as long as no page has ever been read.
	everRead := false
	for _, st := range known {
		everRead = everRead || st.JobID != 0
	}
	if noData > 1 && noData == res.Fetched && (fresh > 1 || !everRead) {
		res.Errors, res.LastError = noData, errNoData.Error()
	}
	return res, nil
}

// discoverSitemaps reads the sitemap index and returns the job and talent
// program entries. If the index lacks the expected names the conventional
// file names are tried, so a layout change degrades instead of breaking.
func (c *Crawler) discoverSitemaps(ctx context.Context, base string) (jobs, programs []sitemapEntry, err error) {
	jobsURL := base + "/sitemap.tr-jobs.xml"
	progURL := base + "/sitemap.tr-talent_programs.xml"
	if b, ierr := c.Fetcher.FetchSitemap(ctx, base+"/sitemap.xml"); ierr == nil {
		if entries, perr := parseSitemap(b); perr == nil {
			for _, e := range entries {
				switch {
				case strings.HasSuffix(e.Loc, "sitemap.tr-jobs.xml"):
					jobsURL = rebase(e.Loc, base)
				case strings.HasSuffix(e.Loc, "sitemap.tr-talent_programs.xml"):
					progURL = rebase(e.Loc, base)
				}
			}
		}
	} else if errors.Is(ierr, webfetch.ErrDisallowed) || ctx.Err() != nil {
		return nil, nil, ierr
	}
	jb, err := c.Fetcher.FetchSitemap(ctx, jobsURL)
	if err != nil {
		return nil, nil, fmt.Errorf(i18n.L("youthall.jobPostingSitemap"), err)
	}
	if jobs, err = parseSitemap(jb); err != nil {
		return nil, nil, fmt.Errorf(i18n.L("youthall.couldNotParseTheJob"), err)
	}
	pb, err := c.Fetcher.FetchSitemap(ctx, progURL)
	if err != nil {
		return nil, nil, fmt.Errorf(i18n.L("youthall.talentProgramSitemap"), err)
	}
	if programs, err = parseSitemap(pb); err != nil {
		return nil, nil, fmt.Errorf(i18n.L("youthall.couldNotParseTheTalent"), err)
	}
	return jobs, programs, nil
}

// rebase keeps the sitemap path but swaps the origin, so tests (and a
// future host move) can serve the index from another base.
func rebase(loc, base string) string {
	if i := strings.Index(loc, "://"); i >= 0 {
		if j := strings.Index(loc[i+3:], "/"); j >= 0 {
			return base + loc[i+3+j:]
		}
	}
	return loc
}

var errNoData = errors.New("no job data on page")

// fetchOne stores one page; jobID is the job it had so far (0 for a new page).
func (c *Crawler) fetchOne(ctx context.Context, t target, was store.URLState) (newJob bool, err error) {
	st := store.URLState{URL: t.url, Source: Source, Kind: t.kind, Lastmod: t.lastmod, JobID: was.JobID, FetchedAt: model.FormatTime(c.now())}
	pg, err := c.Fetcher.FetchPage(ctx, t.url)
	if errors.Is(err, webfetch.ErrGone) {
		if cerr := c.Store.CloseJobByURL(ctx, Source, t.url); cerr != nil {
			return false, cerr
		}
		st.Status = "gone"
		if was.Status != "error" || was.Error != "" || was.Lastmod != t.lastmod { // no text: a 404
			st.Status = "error" // asked once more: it may be a short outage
		}
		_ = c.Store.SaveURLState(ctx, st, "")
		return false, err
	}
	if err != nil {
		if ctx.Err() != nil {
			return false, err
		}
		st.Status = "error"
		_ = c.Store.SaveURLState(ctx, st, err.Error())
		return false, err
	}
	raw, org, ok := BuildRawJob(pg.HTML, t.url)
	if !ok {
		st.Status = "error" // read again on the next run
		_ = c.Store.SaveURLState(ctx, st, errNoData.Error())
		return false, errNoData
	}
	job := collect.Normalize(companyFor(org), raw)
	ids, inserted, err := c.Store.UpsertJobs(ctx, st.FetchedAt, []model.Job{job})
	if err != nil {
		st.Status = "error"
		_ = c.Store.SaveURLState(ctx, st, err.Error())
		return false, err
	}
	st.Status, st.JobID = "ok", ids[0]
	return inserted > 0, c.Store.SaveURLState(ctx, st, "")
}

func companyFor(org string) model.Company {
	if org == "" {
		org = "Youthall"
	}
	slug := strings.ReplaceAll(textnorm.Key(org), " ", "-")
	if slug == "" {
		slug = "youthall"
	}
	return model.Company{Slug: slug, Name: org, ATS: model.ATSYouthall}
}

// BuildRawJob turns a Youthall page into a RawJob: schema.org JobPosting
// JSON-LD when present, else Course JSON-LD (programs). A page with neither is
// no posting (a maintenance page). org is the hiring company.
func BuildRawJob(page, pageURL string) (raw sources.RawJob, org string, ok bool) {
	_, text := webfetch.ReadableText(page)
	if jps := webfetch.ParseJobPostings(page); len(jps) > 0 {
		return webfetch.RawFromJobPosting(jps[0], pageURL, text), jps[0].OrgName, true
	}
	if c, found := webfetch.ParseCourse(page); found {
		raw = sources.RawJob{
			SourceID: "program:" + lastSegment(pageURL), URL: pageURL, ApplyURL: pageURL, Title: c.Name,
			// The classes and places it takes stand above the text, in the header.
			DescriptionHTML: webfetch.TextToHTML(strings.TrimSpace(strings.Join(webfetch.YouthallTags(page), "\n") + "\n" + text)),
		}
		if len(c.Locations) > 0 {
			l := c.Locations[0]
			raw.LocationText = strings.Join(nonEmpty(joinPlaces(c.Locations), l.Country), ", ")
			raw.CityHint, raw.CountryHint = l.City, l.Country
			raw.Structured = []string{"city", "country"}
		}
		if c.Remote {
			raw.RemoteHint = model.RemoteRemote
		}
		return raw, c.OrgName, true
	}
	return raw, "", false
}

func joinPlaces(ps []webfetch.PlaceLD) string {
	var cities []string
	for _, p := range ps {
		cities = append(cities, p.City)
	}
	return strings.Join(nonEmpty(cities...), ", ")
}

func lastSegment(u string) string {
	u = strings.TrimRight(u, "/")
	if i := strings.LastIndex(u, "/"); i >= 0 {
		return u[i+1:]
	}
	return u
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, v := range s {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}
