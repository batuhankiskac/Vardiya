// Package collect fetches boards concurrently, normalizes and deduplicates
// postings, and writes them to the store.
//
// Concurrency model: one run at a time (FetchAll / FetchCompanies return
// ErrBusy while another run is active). Within a run, Workers goroutines take
// companies from a queue; politeness is enforced per host by HostLimiter in
// the HTTP client, so many companies on the same ATS host are serialized at
// the configured interval while different hosts proceed in parallel.
package collect

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// UserAgent is sent with every request (spec: polite fetching).
const UserAgent = "Vardiya/" + AppVersion + " (personal job search app)"

// AppVersion is the single place the app version lives (UI, User-Agent).
const AppVersion = "0.9.4"

// FeedExpiry is how long a posting of a feed source (aggregator, platform)
// may go unseen before it is closed.
const FeedExpiry = 30 * 24 * time.Hour

// feedMissed is how long its answers must have come without the posting by then: the first
// one after a month of errors, or without the app, proves nothing.
const feedMissed = 7 * 24 * time.Hour

// ErrBusy is returned when a fetch run is already in progress.
var ErrBusy = errors.New("a fetch is already running")

// Options configures a Collector. Zero values get sensible defaults.
type Options struct {
	Workers      int                      // concurrent companies (default 6)
	MinInterval  time.Duration            // per-host default spacing (default 1s)
	HostInterval map[string]time.Duration // per-host overrides
	Timeout      time.Duration            // per HTTP request (default 30s)
	Client       sources.Doer             // override the HTTP client (tests)
	// AllowNonPublic builds the default client WITHOUT the SSRF dial guard and
	// WITHOUT webfetch's per-hop redirect policy (the bare polite client), so
	// loopback, private and link-local addresses can be fetched again. It
	// exists for tests and local dev tools that fetch httptest/loopback
	// servers; production wiring never sets it — doing so re-opens the
	// SSRF/DNS-rebinding window the guard closes.
	AllowNonPublic bool
	Emit           func(model.FetchProgress)
	Now            func() time.Time
}

// AdjustFunc may rewrite a company right before it is fetched (the services
// layer derives platform queries from the user's profile). Nil = no change.
type AdjustFunc func(ctx context.Context, co model.Company) model.Company

// Collector runs fetches. Safe for concurrent use.
type Collector struct {
	store   *store.Store
	sources sources.Registry
	client  sources.Doer
	workers int
	emit    func(model.FetchProgress)
	now     func() time.Time
	// Adjust is set once at wiring time, before the first fetch.
	Adjust AdjustFunc
	// Fetched, set like Adjust, is told the adjusted company of every fetch that worked.
	Fetched func(co model.Company)

	running  atomic.Bool
	mu       sync.Mutex
	progress model.FetchProgress
}

// New builds a collector over st using the adapters in reg.
func New(st *store.Store, reg sources.Registry, o Options) *Collector {
	if o.Workers <= 0 {
		o.Workers = 6
	}
	if o.MinInterval <= 0 {
		o.MinInterval = time.Second
	}
	if o.Timeout <= 0 {
		o.Timeout = 30 * time.Second
	}
	if o.HostInterval == nil {
		// Workable is behind Cloudflare and rate-limits bursts with 429.
		o.HostInterval = map[string]time.Duration{
			"apply.workable.com":            3 * time.Second,
			"candidatewebapigw.kariyer.net": 2500 * time.Millisecond, // undocumented gateway: be gentler than 1 s
			"www.secretcv.com":              3 * time.Second,         // HTML listings + detail pages
			"esube.iskur.gov.tr":            3 * time.Second,         // stateless form GET + POST + details
			"api.kariyerkapisi.gov.tr":      2 * time.Second,         // one list POST + capped detail POSTs
		}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Emit == nil {
		o.Emit = func(model.FetchProgress) {}
	}
	client := o.Client
	if client == nil {
		// The default client carries the SSRF defenses (dial guard + per-hop
		// redirect policy) unless AllowNonPublic opts out for loopback tests.
		client = newPoliteClient(o.MinInterval, o.HostInterval, o.Timeout, o.AllowNonPublic)
	}
	return &Collector{store: st, sources: reg, client: client, workers: o.Workers, emit: o.Emit, now: o.Now}
}

// Progress returns a snapshot of the current (or last) run.
func (c *Collector) Progress() model.FetchProgress {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.progress
}

// FetchAll fetches every enabled, not user-disabled source. Sources with a
// minimum refresh gap (sources.MinGap) that succeeded recently are skipped.
// It blocks until the run ends.
func (c *Collector) FetchAll(ctx context.Context) (model.FetchProgress, error) {
	all, err := c.store.Companies(ctx)
	if err != nil {
		return model.FetchProgress{}, err
	}
	companies := all[:0:0]
	for _, co := range all {
		if gap := sources.MinGap(co.ATS); gap > 0 {
			if last, _ := c.store.LastSuccess(ctx, co.Slug); last != "" {
				if t, err := time.Parse(model.TimeFormat, last); err == nil {
					if ago := c.now().Sub(t); ago >= 0 && ago < gap { // below 0: saved while the clock was wrong
						continue
					}
				}
			}
		}
		companies = append(companies, co)
	}
	return c.run(ctx, companies, true)
}

// FetchCompanies fetches the given company slugs.
func (c *Collector) FetchCompanies(ctx context.Context, slugs ...string) (model.FetchProgress, error) {
	var list []model.Company
	for _, s := range slugs {
		co, err := c.store.Company(ctx, s)
		if err != nil {
			return model.FetchProgress{}, fmt.Errorf("company %q: %w", s, err)
		}
		list = append(list, co)
	}
	return c.run(ctx, list, false)
}

func (c *Collector) update(f func(p *model.FetchProgress)) {
	c.mu.Lock()
	f(&c.progress)
	snap := c.progress
	c.mu.Unlock()
	c.emit(snap)
}

func (c *Collector) run(ctx context.Context, companies []model.Company, enabledOnly bool) (model.FetchProgress, error) {
	if !c.running.CompareAndSwap(false, true) {
		return c.Progress(), ErrBusy
	}
	defer c.running.Store(false)

	c.update(func(p *model.FetchProgress) {
		*p = model.FetchProgress{Running: true, Total: len(companies), StartedAt: model.FormatTime(c.now())}
	})

	queue := make(chan model.Company)
	var wg sync.WaitGroup
	for range min(c.workers, max(len(companies), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for co := range queue {
				var seen, inserted int
				var err error
				if c.wanted(ctx, co.Slug, enabledOnly) {
					seen, inserted, err = c.fetchOne(ctx, co)
				}
				c.update(func(p *model.FetchProgress) {
					p.Done++
					p.Current = co.Slug
					p.JobsSeen += seen
					p.NewJobs += inserted
					if err != nil && ctx.Err() == nil { // stopped: not the source's fault
						p.Failed++
						p.LastError = co.Name + ": " + err.Error()
					}
				})
			}
		}()
	}
feed:
	for _, co := range companies {
		select {
		case queue <- co:
		case <-ctx.Done():
			break feed
		}
	}
	close(queue)
	wg.Wait()

	c.update(func(p *model.FetchProgress) {
		p.Running = false
		p.FinishedAt = model.FormatTime(c.now())
	})
	return c.Progress(), ctx.Err()
}

// wanted reports whether the user still has the company, and with enabledOnly
// has not switched it off: the run may have waited for a long time.
func (c *Collector) wanted(ctx context.Context, slug string, enabledOnly bool) bool {
	if enabledOnly {
		all, err := c.store.Companies(ctx)
		return err != nil || slices.ContainsFunc(all, func(co model.Company) bool { return co.Slug == slug })
	}
	_, err := c.store.Company(ctx, slug)
	return !errors.Is(err, sql.ErrNoRows)
}

// fetchOne fetches, normalizes and stores one company and records its health.
// It returns the number of postings the board returned and of new jobs.
func (c *Collector) fetchOne(ctx context.Context, co model.Company) (seen, inserted int, err error) {
	started := c.now()
	startedAt := model.FormatTime(started)
	rec := store.FetchRecord{StartedAt: startedAt}
	cfg := co // before Adjust
	if cur, err := c.store.Company(ctx, co.Slug); err == nil {
		co, cfg = cur, cur // the run may have waited while the user changed the filter
	}
	defer func() {
		rec.DurationMs = c.now().Sub(started).Milliseconds()
		rec.Err = err
		if err != nil && ctx.Err() != nil {
			return // stopped by the user or by quitting: not the source's fault
		}
		if now, cerr := c.store.Company(context.WithoutCancel(ctx), co.Slug); cerr == nil &&
			(!slices.Equal(now.Keywords, cfg.Keywords) || !slices.Equal(now.Queries, cfg.Queries)) {
			rec.ETag, rec.LastModified = "", "" // fetched with the old filter: a 304 must not hide the rest
		}
		// Health bookkeeping must not be lost because the run was cancelled.
		_ = c.store.RecordFetch(context.WithoutCancel(ctx), co.Slug, rec)
	}()

	src, ok := c.sources[co.ATS]
	if !ok {
		return 0, 0, fmt.Errorf("no adapter for ATS %q", co.ATS)
	}
	if c.Adjust != nil {
		co = c.Adjust(ctx, co)
	}
	etag, lm, err := c.store.Validators(ctx, co.Slug)
	if err != nil {
		return 0, 0, err
	}
	req := sources.Request{Company: co, ETag: etag, LastModified: lm}
	if co.ATS.Kind() == model.KindPlatform {
		if req.Known, err = c.store.KnownSourceIDs(ctx, co.ATS, co.Slug); err != nil {
			return 0, 0, err
		}
		minLen := 1
		if co.ATS == model.ATSKariyerKapisi {
			minLen = 400 // its postings always have a short summary
		}
		if req.Thin, err = c.store.ThinSourceIDs(ctx, co.ATS, co.Slug, minLen, c.now()); err != nil {
			return 0, 0, err
		}
	}
	res, err := src.Fetch(ctx, c.client, req)
	if err != nil {
		return 0, 0, err
	}
	if c.Fetched != nil {
		c.Fetched(co)
	}
	if !c.wanted(ctx, co.Slug, false) {
		return 0, 0, nil // removed during the request
	}
	rec.ETag, rec.LastModified = res.ETag, res.LastModified
	if res.NotModified {
		// Keep the old validators if the 304 did not repeat them.
		if rec.ETag == "" {
			rec.ETag = etag
		}
		if rec.LastModified == "" {
			rec.LastModified = lm
		}
		return 0, 0, c.store.TouchCompany(ctx, co.Slug, startedAt)
	}

	if len(res.Jobs) > 0 && !slices.ContainsFunc(res.Jobs, func(r sources.RawJob) bool { return r.Title != "" && r.URL != "" }) {
		// A changed format, not an empty board: going on would close every job.
		return 0, 0, i18n.Errorf("sources.decl.noUsableItems")
	}
	if n := len(res.Jobs); n > 1 && !slices.ContainsFunc(res.Jobs, func(r sources.RawJob) bool { return r.SourceID != res.Jobs[0].SourceID }) {
		// The id field is gone: the postings would overwrite and close each other.
		return 0, 0, i18n.Errorf("sources.decl.noUsableItems")
	}
	// The filter chooses new jobs. One the user works on is still on the board:
	// leaving it out would call it closed.
	keySlug, err := c.store.KeySlug(ctx, co)
	if err != nil {
		return len(res.Jobs), 0, err
	}
	apart := map[string]bool{}
	if keySlug != co.Slug {
		if apart, err = c.store.CopiesApart(ctx, co.ATS, co.Slug, keySlug); err != nil {
			return len(res.Jobs), 0, err
		}
	}
	tracked, err := c.store.TrackedSourceIDs(ctx, co.ATS, co.Slug)
	if err != nil {
		return 0, 0, err
	}
	jobs := make([]model.Job, 0, len(res.Jobs))
	for _, r := range res.Jobs {
		if r.Title == "" || r.URL == "" {
			continue
		}
		if !tracked[r.SourceID] && !sources.MatchKeywords(co.Keywords, plainField(r.Title), plainField(r.Department), r.FilterText) {
			continue
		}
		j := Normalize(co, r)
		if keySlug != co.Slug && !co.ATS.IsFeed() && !apart[r.SourceID] && !apart[j.CanonicalKey] {
			j.CanonicalKey = CanonicalKey(keySlug, j.Title, j.City)
		}
		if !tracked[r.SourceID] && len(co.Countries) > 0 && !inCountries(co.Countries, j) {
			continue
		}
		jobs = append(jobs, j)
	}
	if co.ATS.IsFeed() {
		jobs = c.alignEmployerKeys(ctx, jobs)
	}
	jobs = Dedup(jobs)
	if co.ATS.IsFeed() {
		// A feed or search result is never a complete listing: upsert without
		// closing, then expire postings that have not been seen for a long time.
		_, inserted, err := c.store.UpsertJobs(ctx, startedAt, jobs)
		if err != nil {
			return len(res.Jobs), 0, err
		}
		cutoff := model.FormatTime(started.Add(-FeedExpiry))
		if _, err := c.store.ExpireStale(ctx, co.ATS, co.Slug, startedAt, cutoff, model.FormatTime(started.Add(-feedMissed))); err != nil {
			return len(res.Jobs), inserted, err
		}
		return len(res.Jobs), inserted, nil
	}
	// Jobs a feed brought before this company had a board of its own carry the
	// employer's name; the board must find them, not add them again as new.
	if name, slug := textnorm.Key(co.Name), textnorm.Key(keySlug); name != "" && name != slug {
		if err := c.store.RenameEmployerKeys(ctx, name, slug); err != nil {
			return len(res.Jobs), 0, err
		}
	}
	ar, err := c.store.ApplyFetch(ctx, co.Slug, startedAt, jobs)
	if err != nil {
		return len(res.Jobs), 0, err
	}
	return len(res.Jobs), ar.Inserted, nil
}

// inCountries reports whether j is open in one of the wanted countries. An
// opening in several places carries the country of the first one only. One that
// names no place at all ("Remote") may be open there.
func inCountries(want []string, j model.Job) bool {
	if slices.Contains(want, j.Country) || j.Country == "" && j.City == "" && noPlace[textnorm.Key(j.LocationText)] {
		return true
	}
	places := strings.FieldsFunc(placeJoins.Replace(j.LocationText), func(r rune) bool { return r == ';' || r == '|' })
	if len(places) == 1 {
		places = cityList(places[0])
	}
	return len(places) > 1 && slices.ContainsFunc(places, func(p string) bool {
		_, country := contract.ResolvePlace(strings.TrimSpace(p), "", "")
		return slices.Contains(want, country)
	})
}

var noPlace = map[string]bool{"": true, "remote": true, "fully remote": true, "100 remote": true, "hybrid": true, "uzaktan": true, "hibrit": true, "anywhere": true, "worldwide": true, "remote worldwide": true, "remote anywhere": true}

var placeJoins = strings.NewReplacer(" / ", ";", " or ", ";", " veya ", ";", " & ", ";")

// cityList splits "Berlin, Istanbul, Remote". A comma mostly parts the lines of
// one address, so every part must be a city by itself.
func cityList(s string) []string {
	parts := strings.Split(s, ",")
	for _, p := range parts {
		if k := textnorm.Key(p); k != "remote" && k != "hybrid" {
			if city, _ := contract.ResolvePlace(strings.TrimSpace(p), "", ""); city == "" || textnorm.Key(city) != k {
				return nil
			}
		}
	}
	return parts
}

// alignEmployerKeys makes a feed posting of a curated company share the
// canonical key its own ATS board produces. Normalize keys ATS postings on the
// company slug ("dreamgames") and feed postings on the employer name
// ("Dream Games"), so without this the same job showed up twice. Employers are
// matched on name or slug with spaces and punctuation ignored; unknown
// employers keep their own key.
func (c *Collector) alignEmployerKeys(ctx context.Context, jobs []model.Job) []model.Job {
	cos, err := c.store.Companies(ctx)
	if err != nil {
		return jobs // best effort: duplicates are worse than nothing, but not an error
	}
	compact := func(s string) string { return strings.ReplaceAll(textnorm.Key(s), " ", "") }
	slugs := map[string]string{}
	for _, co := range cos {
		if co.ATS.IsFeed() {
			continue
		}
		slug, err := c.store.KeySlug(ctx, co)
		if err != nil {
			return jobs
		}
		slugs[compact(co.Name)] = slug
		slugs[compact(co.Slug)] = slug
	}
	for i := range jobs {
		if slug, ok := slugs[compact(jobs[i].Company)]; ok {
			jobs[i].CanonicalKey = CanonicalKey(slug, jobs[i].Title, jobs[i].City)
		}
	}
	return jobs
}

// Dedup merges jobs with the same canonical key, keeping the first one's
// fields, filling its gaps from later duplicates, keeping the earliest
// posted_at and the latest deadline, and collecting every posting and place. Order of first appearance is kept.
func Dedup(jobs []model.Job) []model.Job {
	idx := map[string]int{}
	places := map[int]map[string]bool{} // folded places of out[i], once it has a duplicate
	out := make([]model.Job, 0, len(jobs))
	for _, j := range jobs {
		i, ok := idx[j.CanonicalKey]
		if !ok {
			idx[j.CanonicalKey] = len(out)
			out = append(out, j)
			continue
		}
		p := &out[i]
		if places[i] == nil {
			places[i] = map[string]bool{}
		}
		p.LocationText = addPlaces(p.LocationText, j.LocationText, p.City, places[i])
		for _, np := range j.Postings {
			dup := false
			for _, ep := range p.Postings {
				if ep.Source == np.Source && ep.SourceID == np.SourceID {
					dup = true
					break
				}
			}
			if !dup {
				p.Postings = append(p.Postings, np)
			}
		}
		if len(j.DescriptionHTML) > len(p.DescriptionHTML) {
			p.DescriptionHTML, p.DescriptionText = j.DescriptionHTML, j.DescriptionText
		}
		if j.PostedAt != "" && (p.PostedAt == "" || j.PostedAt < p.PostedAt) {
			p.PostedAt = j.PostedAt
		}
		if p.ApplyURL == "" {
			p.ApplyURL = j.ApplyURL
		}
		if p.SalaryText == "" {
			// The text and the amounts parsed from it travel together
			// (FAZ 6C: the parse happens here at ingestion, not in the store),
			// so the merged job keeps text and structured salary consistent.
			p.SalaryText = j.SalaryText
			p.SalaryMin, p.SalaryMax = j.SalaryMin, j.SalaryMax
			p.SalaryCurrency, p.SalaryPeriod, p.SalaryNet = j.SalaryCurrency, j.SalaryPeriod, j.SalaryNet
		}
		p.DeadlineAt = max(p.DeadlineAt, j.DeadlineAt) // open until the last one is over
		if p.Remote == model.RemoteUnknown {
			p.Remote = j.Remote
		}
	}
	return out
}

// addPlaces appends the places of more that text does not name yet, so that an
// opening listed once per town ("Store Manager" in Nashville and in Phoenix,
// towns Normalize does not know) stays findable in each. Other spellings of
// the job's own city are left out. has holds the places seen so far; it is
// filled here, so that a chain with thousands of towns is not read again for each.
func addPlaces(text, more, city string, has map[string]bool) string {
	if text == "" {
		return more
	}
	if len(has) == 0 {
		has[""] = true
		for _, p := range strings.Split(text, " / ") {
			has[textnorm.Key(p)] = true
		}
	}
	for _, p := range strings.Split(more, " / ") {
		if k := textnorm.Key(p); !has[k] {
			has[k] = true
			if c, _ := contract.ResolvePlace(p, "", ""); c == "" || c != city {
				text += " / " + p
			}
		}
	}
	return text
}

// ProbeResult summarizes one test fetch of a board (the "test" button of
// "Şirket ekle"). Nothing is stored.
type ProbeResult struct {
	Jobs        int      `json:"jobs"`
	Turkey      int      `json:"turkey"`
	Remote      int      `json:"remote"`
	Internships int      `json:"internships"`
	Sample      []string `json:"sample"` // first few titles, never nil
}

// Probe fetches a board once through the polite client and counts what came
// back, without touching the database or any keyword/country filter.
func (c *Collector) Probe(ctx context.Context, co model.Company) (ProbeResult, error) {
	out := ProbeResult{Sample: []string{}}
	src, ok := c.sources[co.ATS]
	if !ok || co.ATS.Kind() != model.KindATS {
		return out, fmt.Errorf("ATS %q cannot be tested here", co.ATS)
	}
	res, err := src.Fetch(ctx, c.client, sources.Request{Company: co})
	if err != nil {
		return out, err
	}
	for _, r := range res.Jobs {
		if r.Title == "" || r.URL == "" {
			continue
		}
		j := Normalize(co, r)
		out.Jobs++
		if j.Country == "TR" {
			out.Turkey++
		}
		if j.Remote == model.RemoteRemote {
			out.Remote++
		}
		if j.EmploymentType == model.EmploymentInternship {
			out.Internships++
		}
		if len(out.Sample) < 5 {
			out.Sample = append(out.Sample, j.Title)
		}
	}
	return out, nil
}
