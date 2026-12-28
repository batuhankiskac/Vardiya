package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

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
	if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil {
		if r := route(u.Fragment); r != "" {
			pageURL += "#" + (&url.URL{Fragment: r}).EscapedFragment()
		}
	}
	raw, org, fromLD, err := rawJobFromPage(pageURL, html)
	if err != nil {
		return AddResult{}, err
	}
	return p.addManual(ctx, pageURL, raw, org, fromLD)
}

// route is the part of a fragment that says which posting a single-page app
// shows ("#/ilan/2", "#!job=2", "#jobs/2"), or "": "#apply" is only a place on
// the page and "#utm_source=mail" where the visitor came from.
func route(f string) string {
	f, _, _ = strings.Cut(f, ":~:") // text the browser highlights
	if !strings.ContainsAny(f, "/!=") {
		return ""
	}
	head, query, asked := strings.Cut(f, "?")
	if strings.Contains(head, "/") || strings.HasPrefix(head, "!") {
		if query = keptParams(query); asked && query != "" {
			head += "?" + query
		}
		return head
	}
	return keptParams(f)
}

// keptParams drops the parameters that only say where the visitor came from.
func keptParams(q string) string {
	parts := slices.DeleteFunc(strings.Split(q, "&"), func(p string) bool {
		k, _, _ := strings.Cut(p, "=")
		return visitParam(k)
	})
	return strings.Join(parts, "&")
}

// addManual stores a job the user added by hand and queues its extraction.
func (p *Pipeline) addManual(ctx context.Context, pageURL string, raw sources.RawJob, org string, fromLD bool) (AddResult, error) {
	res := AddResult{FromLD: fromLD}
	address, err := p.postingAddress(ctx, pageURL)
	if err != nil {
		return res, err
	}
	if raw.URL == pageURL {
		raw.URL = address
	}
	if raw.ApplyURL == pageURL {
		raw.ApplyURL = address
	}
	pageURL = address
	raw.SourceID = pageURL // one manual job per URL
	if other, err := p.showsAnother(ctx, pageURL, raw, fromLD); err != nil {
		return res, err
	} else if other {
		raw.SourceID = besideID(pageURL, raw.Title)
	}
	ownOrg := org != ""
	if !ownOrg {
		if u, err := url.Parse(pageURL); err == nil {
			org = strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	slug := strings.ReplaceAll(textnorm.Key(org), " ", "-")
	job := collect.Normalize(model.Company{Slug: "manual-" + slug, Name: org, ATS: model.ATSManual}, raw)
	job.CanonicalKey += "|" + pageKey(pageURL) // two branches of a hospital both look for a "Nurse"
	res.Title, res.Company = job.Title, job.Company
	known, err := p.collectedJob(ctx, pageURL, job, fromLD, ownOrg)
	if err != nil {
		return res, err
	}
	if known != 0 {
		if j, err := p.Store.GetJob(ctx, known); err == nil {
			res.Title, res.Company = j.Title, j.Company
		}
	} else {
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
		if !res.Created {
			res.Warning = i18n.L("pipeline.knownNoProvider")
		}
	case qerr != nil:
		return res, qerr
	default:
		res.Queued = n > 0
	}
	return res, nil
}

// besideID names another posting at the address of a job.
func besideID(pageURL, title string) string {
	return pageURL + "#:" + strings.ReplaceAll(textnorm.Key(title), " ", "-")
}

// showsAnother reports that the address of a job the user added before shows
// something else now: the next posting, a login wall, "this job is closed". An
// edited title goes with much the same text. A page that shows no posting is
// refused, and so is another title on a big job site, whose address names the
// posting, when the user already works with the job. A page that does not describe a
// posting as data becomes a job of its own: this one or the first may be a wall, and
// walls have many titles; so does one beside a job the user hid, and one stored before
// goes to its own job. A posting replaces a wall known as one.
func (p *Pipeline) showsAnother(ctx context.Context, pageURL string, raw sources.RawJob, fromLD bool) (bool, error) {
	id, found, err := p.Store.JobIDBySource(ctx, string(model.ATSManual), pageURL)
	if err != nil || !found {
		return false, err
	}
	old, err := p.Store.GetJob(ctx, id)
	if err != nil {
		return false, err
	}
	now := collect.Normalize(model.Company{Slug: "x", Name: "x", ATS: model.ATSManual}, raw)
	if old.DescriptionText == "" || sameTitle(now.Title, old.Title, pageURL, commonWords(now.DescriptionText, old.DescriptionText)) || noPosting(old.Title) {
		return false, nil
	}
	wall := !fromLD && noPosting(now.Title)
	_, direct := emailimport.ClassifyDirect(pageURL)
	untouched := old.UserState == model.StateNew && old.Notes == ""
	if direct && fromLD && untouched {
		return false, nil
	}
	if _, stored, err := p.Store.JobIDBySource(ctx, string(model.ATSManual), besideID(pageURL, raw.Title)); err != nil || stored && !wall {
		return stored, err
	}
	hidden := old.UserState == model.StateHidden && old.Notes == ""
	if direct && !untouched && !hidden || wall {
		return false, i18n.NewError("pipeline.pageShowsAnother", old.Title)
	}
	return true, nil
}

// reNoPosting is the title of a page that shows no posting.
var reNoPosting = regexp.MustCompile(`^(oturum ac(in)?\b|giris yap(in)?\b|uye (girisi|ol(un)?$)|(join|sign up( to| for)?|register)( linkedin| indeed)?$|(linkedin|indeed) log ?in\b|(additional )?verification required|(bu )?ilan yayindan|sign in\b|log ?in( to\b.*)?$|(security|robot) (check|verification)$|guvenlik (kontrolu|dogrulamasi)$|are you (a )?(human|robot)|just a moment|access denied|erisim engellendi|attention required|captcha|(403|404)\b|page not found|sayfa bulunamadi|ilan (yayindan|bulunamadi|kapandi|sona erdi)|(this |the )?job (is |has )?(closed|expired|no longer|been removed))`)

func noPosting(title string) bool {
	return reNoPosting.MatchString(strings.TrimSpace(textnorm.Fold(titleParts.Split(title, 2)[0])))
}

// sameTitle reports two titles of one page address that name one job. The name of
// the site is no part of a title. Titles that only partly agree need common, the
// share of words in both texts, to agree a little as well.
func sameTitle(a, b, pageURL string, common float64) bool {
	if common >= 0.8 || textnorm.Key(a) == textnorm.Key(b) {
		return true
	}
	a, b = withoutSite(a, pageURL), withoutSite(b, pageURL)
	if a == "" || b == "" {
		return false
	}
	return textnorm.Key(a) == textnorm.Key(b) || common >= 0.2 && sameJob(a, b)
}

// withoutSite drops the parts of a title that are the name of the site: "Hemşire |
// Acme Kariyer" on kariyer.acme.com. "Nurse" on nursejobs.com is a title.
func withoutSite(title, pageURL string) string {
	u, err := url.Parse(pageURL)
	if err != nil {
		return title
	}
	labels := strings.FieldsFunc(textnorm.Key(strings.ReplaceAll(u.Hostname(), ".", " ")), func(r rune) bool { return r == ' ' || r == '-' })
	var kept []string
	for _, part := range titleParts.Split(title, -1) {
		words := strings.Fields(textnorm.Key(part))
		if !slices.Contains(labels, strings.Join(words, "")) && slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(labels, w) }) {
			kept = append(kept, strings.TrimSpace(part))
		}
	}
	return strings.Join(kept, " - ")
}

// commonWords is the share of the words of two texts that is in both.
func commonWords(a, b string) float64 {
	words := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields(textnorm.Key(s)) {
			m[w] = true
		}
		return m
	}
	x, y, both := words(a), words(b), 0
	for w := range x {
		if y[w] {
			both++
		}
	}
	return float64(both) / float64(max(1, len(x)+len(y)-both))
}

// postingAddress is the address a posting is stored under. A big job site shows
// one posting under many, so its own number of it finds the one used before.
func (p *Pipeline) postingAddress(ctx context.Context, pageURL string) (string, error) {
	link, ok := emailimport.ClassifyDirect(pageURL)
	if !ok {
		return p.usedAddress(ctx, pageURL)
	}
	known, err := p.Store.SourceIDsWith(ctx, string(model.ATSManual), link.ID)
	if err != nil {
		return "", err
	}
	for _, a := range known {
		if strings.Contains(a, "#:") {
			continue // another job of that address, see showsAnother
		}
		if l, ok := emailimport.ClassifyDirect(a); ok && l.Site == link.Site && l.ID == link.ID {
			return a, nil
		}
	}
	if q := strings.ToLower(pageURL); strings.Contains(q, "currentjobid=") || strings.Contains(q, "vjk=") {
		return link.URL, nil // the address of the list shows something else tomorrow
	}
	return pageURL, nil
}

// usedAddress is the address the same page was added under before, or pageURL.
func (p *Pipeline) usedAddress(ctx context.Context, pageURL string) (string, error) {
	u, err := url.Parse(pageURL)
	if err != nil || u.Hostname() == "" {
		return pageURL, nil
	}
	known, err := p.Store.SourceIDsWith(ctx, string(model.ATSManual), strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."))
	if err != nil || slices.Contains(known, pageURL) {
		return pageURL, err
	}
	for _, a := range known {
		if !strings.Contains(a, "#:") && samePage(a, pageURL) { // "#:" see showsAnother
			return a, nil
		}
	}
	return pageURL, nil
}

// rePostingRef is the number of a posting as sites write it, in groups of digits and letters:
// "77", "R77", "2026-0077", "PFLEGE-077", "77 (2026)".
var rePostingRef = regexp.MustCompile(`^#?(?:\p{L}{0,8}\d+\p{L}?|\p{L}+)(?:[-_/., ()#]+(?:\p{L}{0,8}\d+\p{L}?|\p{L}+))*\)?$`)

// twoPostings tells two references of postings from two tokens of visits. In doubt they are
// references: taken for tokens, the second posting would overwrite the first; the other way
// round there are two jobs.
func twoPostings(a, b string) bool {
	number := func(s string) bool {
		if strings.Trim(s, "0123456789") == "" {
			return true
		}
		return utf8.RuneCountInString(s) <= 40 && strings.ContainsAny(s, "0123456789") && rePostingRef.MatchString(s)
	}
	for _, s := range []*string{&a, &b} {
		if d, err := url.QueryUnescape(*s); err == nil {
			*s = d
		}
	}
	return number(a) && number(b)
}

// samePage reports two addresses of one page. Unlike pageKey, which goes with the title, it
// must not take two postings for one: "refid" may be the number of the posting. Another
// number beside it may be that of the menu; a "refid" that is no number names a visit then.
func samePage(a, b string) bool {
	read := func(s string) (page string, params []string, ref string) {
		u, err := url.Parse(s)
		if err != nil {
			return s, nil, ""
		}
		for _, p := range strings.Split(u.RawQuery, "&") {
			k, v, _ := strings.Cut(p, "=")
			if strings.EqualFold(k, "refid") {
				ref = v
			} else if p != "" && !visitParam(k) {
				p = k + "=" + v
				if d, err := url.QueryUnescape(p); err == nil {
					p = d
				}
				params = append(params, p)
			}
		}
		slices.Sort(params)
		return strings.TrimPrefix(strings.ToLower(u.Host), "www.") + strings.TrimSuffix(u.Path, "/") + " " + route(u.Fragment), params, ref
	}
	pa, qa, ra := read(a)
	pb, qb, rb := read(b)
	if pa != pb || !slices.Equal(qa, qb) {
		return false
	}
	if ra == rb || ra == "" || rb == "" {
		return true
	}
	return !twoPostings(ra, rb) && strings.ContainsAny(pa[strings.IndexAny(pa+"/", "/"):]+strings.Join(qa, ""), "0123456789")
}

var (
	reGreenhouseJob = regexp.MustCompile(`/jobs/(\d+)(?:/|$)`)
	reBoardUUID     = regexp.MustCompile(`^/[^/]+/([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})(?:/|$)`)
)

// boardPosting reads the board's own id of a posting from an address: one posting has
// several, for the page, the form and the frame in the site of the employer.
func boardPosting(u *url.URL) (model.ATS, string) {
	host, q := strings.ToLower(u.Hostname()), u.Query()
	on := func(domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) }
	digits := func(s string) string {
		if strings.Trim(s, "0123456789") != "" {
			return ""
		}
		return s
	}
	switch {
	case on("greenhouse.io"):
		if m := reGreenhouseJob.FindStringSubmatch(u.Path); m != nil {
			return model.ATSGreenhouse, m[1]
		}
		return model.ATSGreenhouse, digits(cmp.Or(q.Get("token"), q.Get("gh_jid")))
	case q.Get("gh_jid") != "":
		return model.ATSGreenhouse, digits(q.Get("gh_jid"))
	case on("lever.co"), on("ashbyhq.com"):
		if m := reBoardUUID.FindStringSubmatch(strings.ToLower(u.Path)); m != nil {
			if on("lever.co") {
				return model.ATSLever, m[1]
			}
			return model.ATSAshby, m[1]
		}
	}
	return "", ""
}

// collectedJob finds the open job a source has already brought from this page
// (0 = none). The title must agree too, as some boards give all their jobs one
// address, unless the site's own number of the posting says it. A page the user
// added before stays the user's own job. fromLD: the page describes the job as
// data, and names the employer when ownOrg is set too.
func (p *Pipeline) collectedJob(ctx context.Context, pageURL string, job model.Job, fromLD, ownOrg bool) (int64, error) {
	u, err := url.Parse(pageURL)
	if err != nil {
		return 0, nil
	}
	if own, err := p.Store.HasCanonicalKey(ctx, job.CanonicalKey); err != nil || own {
		return 0, err
	}
	if link, ok := emailimport.ClassifyDirect(pageURL); ok {
		id, found, err := p.Store.JobIDBySource(ctx, emailimport.SourceFor(link.Site), link.URL)
		if err != nil {
			return 0, err
		}
		if found {
			if id, err = p.fillFromPage(ctx, id, job, fromLD, ownOrg); err != nil || id != 0 {
				return id, err
			}
		}
	}
	if ats, ref := boardPosting(u); ref != "" {
		id, found, err := p.Store.JobIDBySource(ctx, string(ats), ref)
		if err != nil {
			return 0, err
		}
		if found {
			if id, err = p.fillFromPage(ctx, id, job, fromLD, ownOrg); err != nil || id != 0 {
				return id, err
			}
		}
	}
	posts, err := p.Store.OpenPostingsAt(ctx, strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."))
	if err != nil {
		return 0, err
	}
	key := pageKey(pageURL)
	for _, s := range posts {
		if textnorm.Key(s.Title) == textnorm.Key(job.Title) && (pageKey(s.URL) == key || pageKey(s.ApplyURL) == key) {
			if id, err := p.fillFromPage(ctx, s.JobID, job, fromLD, ownOrg); err != nil || id != 0 {
				return id, err
			}
		}
	}
	return 0, nil
}

// fillFromPage returns the job that stands for id (0 = it is closed). One known
// from an alert mail has no text of its own and takes that of the page; what the
// mail said of employer and place stays where the page says nothing. A page that
// does not name the job (a login wall) adds nothing.
func (p *Pipeline) fillFromPage(ctx context.Context, id int64, page model.Job, fromLD, ownOrg bool) (int64, error) {
	id, err := p.Store.KeptJob(ctx, id)
	if err != nil {
		return 0, err
	}
	j, err := p.Store.GetJob(ctx, id)
	if err != nil || j.Closed {
		return 0, err
	}
	if !strings.HasPrefix(string(j.Source), emailimport.SourcePrefix) || len(page.DescriptionText) <= len(j.DescriptionText) {
		return id, nil
	}
	page.Source, page.CompanySlug, page.SourceID, page.CanonicalKey = j.Source, j.CompanySlug, j.SourceID, j.CanonicalKey
	// Its own address: GetJob gives that of a merged copy when only this is online.
	if page.URL, page.ApplyURL, err = p.Store.OwnAddress(ctx, id); err != nil {
		return 0, err
	}
	if !fromLD && !sameJob(page.Title, j.Title) {
		return id, nil
	}
	if !fromLD && j.Title != "" {
		page.Title = j.Title // the page's may be "Nurse | Acme | LinkedIn"
	}
	if !(fromLD && ownOrg) && j.Company != "" {
		page.Company = j.Company
	}
	if page.LocationText == "" {
		page.LocationText, page.City, page.Country, page.Remote = j.LocationText, j.City, j.Country, j.Remote
	}
	if page.PostedAt == "" {
		page.PostedAt = j.PostedAt
	}
	_, _, err = p.Store.UpsertJobs(ctx, model.FormatTime(p.Now()), []model.Job{page})
	return id, err
}

// sameJob reports titles that may be of one job: alert mails shorten a title or
// add the city, so the words before the first separator of one have to be in the
// other. One word is too little: "Security Verification" is no "Security Officer".
func sameJob(a, b string) bool {
	stems := func(s string) []string {
		var out []string
		for _, w := range strings.Fields(textnorm.Key(s)) {
			if r := []rune(w); len(r) >= 3 && !titleFiller[w] {
				out = append(out, string(r[:min(5, len(r))]))
			}
		}
		return out
	}
	in := func(a, b string) bool {
		if s := strings.TrimRight(a, ". "); strings.HasSuffix(s, "…") || strings.HasSuffix(a, "...") { // cut inside a word
			a = s[:max(strings.LastIndex(s, " "), 0)]
		}
		head, all := stems(titleParts.Split(strings.TrimSpace(a), 2)[0]), stems(b)
		if len(head) == 0 { // "IT - Sistem Destek Uzmanı"
			if head = stems(a); len(head) == 0 {
				return !reLongWord.MatchString(a) // "QA" says too little to refuse a page
			}
		}
		return !slices.ContainsFunc(head, func(w string) bool { return !slices.Contains(all, w) })
	}
	return in(a, b) || in(b, a)
}

var reLongWord = regexp.MustCompile(`\pL{3}`)

var titleFiller = map[string]bool{"the": true, "and": true, "for": true, "with": true, "ile": true, "icin": true, "job": true, "jobs": true, "ilan": true, "ilani": true}

// visitParams say where a visitor came from, not which page is shown.
var visitParams = []string{"gclid", "fbclid", "msclkid", "trk", "trackingid", "refid", "gh_src", "lever-source"}

func visitParam(k string) bool {
	k = strings.ToLower(k)
	return strings.HasPrefix(k, "utm_") || slices.Contains(visitParams, k)
}

// pageKey names one page, see pageAddress.
func pageKey(pageURL string) string { return textnorm.Key(pageAddress(pageURL)) }

// pageAddress is an address without the parameters that only say where the visitor came from.
func pageAddress(pageURL string) string {
	u, err := url.Parse(pageURL)
	if err != nil {
		return pageURL
	}
	q := u.Query()
	for k := range q {
		if visitParam(k) {
			q.Del(k)
		}
	}
	key := strings.TrimPrefix(strings.ToLower(u.Host), "www.") + strings.TrimSuffix(u.Path, "/") + " " + q.Encode()
	if r := route(u.Fragment); r != "" {
		key += " " + r
	}
	return key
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
	for i := range jps {
		if jps[i].ApplyURL != "" && pageKey(jps[i].ApplyURL) == key {
			return &jps[i]
		}
	}
	h1, heading := postingTitle(meta.H1), " "+postingTitle(meta.H1+" "+meta.Title)+" "
	best := -1
	for i := range jps {
		switch t := postingTitle(jps[i].Title); {
		case t == "" || !strings.Contains(heading, " "+t+" "):
		case t == h1:
			return &jps[i]
		case best < 0 || len(t) > len(postingTitle(jps[best].Title)):
			best = i
		}
	}
	if best >= 0 {
		if h1 != "" && (!leadsTitle(meta.H1, jps[best].Title) || sameFolder(jps[best].ApplyURL, pageURL)) && otherPosting(jps[best].ApplyURL, pageURL) {
			return nil // "Nurse" of before, on the page of the "Senior Nurse"
		}
		return &jps[best]
	}
	// Its own address often differs harmlessly (a canonical link), so only one
	// of the same site under another heading is taken for another posting.
	if len(jps) == 1 && h1 != "" && strings.Contains(" "+postingTitle(jps[0].Title)+" ", " "+h1+" ") && strings.HasPrefix(pageKey(jps[0].ApplyURL), key) {
		return &jps[0] // "/ilan/2/apply"
	}
	if u, err := url.Parse(jps[0].ApplyURL); page != nil && err == nil && jps[0].ApplyURL != "" && meta.H1 != "" && u.Path != "" && u.Path != "/" &&
		strings.TrimPrefix(u.Host, "www.") == strings.TrimPrefix(page.Host, "www.") {
		return nil
	}
	for _, jp := range jps[1:] {
		// "Nurse - Berlin" and "Nurse - Hamburg" under "Nurse", with one text, are one posting.
		places := h1 != "" && leadsTitle(jps[0].Title, meta.H1) && leadsTitle(jp.Title, meta.H1) && jp.Description == jps[0].Description
		if postingTitle(jp.Title) != postingTitle(jps[0].Title) && !places {
			return nil // a list: none of them is the page
		}
	}
	return &jps[0]
}

// leadsTitle: "Nurse - Ankara" and "Nurse | Acme" are the posting "Nurse".
func leadsTitle(h1, title string) bool {
	first := strings.TrimSpace(titleParts.Split(h1, 2)[0])
	return postingTitle(first) == postingTitle(title)
}

// sameFolder: "/ilan/1001" and "/ilan/1002" are two postings, whatever their
// titles; a canonical address under another path may have a number of its own.
func sameFolder(a, b string) bool {
	x, err := url.Parse(a)
	y, err2 := url.Parse(b)
	return err == nil && err2 == nil && path.Dir(strings.TrimRight(x.Path, "/")) == path.Dir(strings.TrimRight(y.Path, "/"))
}

var titleParts = regexp.MustCompile(`\s[-–—]\s|[|,·]`)

// otherPosting reports an address on the same site that names another posting
// than the page's: by another number, or by another name in the same place.
func otherPosting(ldURL, pageURL string) bool {
	a, err := url.Parse(ldURL)
	b, err2 := url.Parse(pageURL)
	if err != nil || err2 != nil || a.Path == "" || strings.TrimPrefix(a.Host, "www.") != strings.TrimPrefix(b.Host, "www.") {
		return false
	}
	na, nb := digitRuns.FindAllString(a.RequestURI(), -1), digitRuns.FindAllString(b.RequestURI(), -1)
	if len(na) > 0 && len(nb) > 0 {
		return !slices.ContainsFunc(na, func(n string) bool { return slices.Contains(nb, n) })
	}
	return len(na)+len(nb) == 0 && path.Dir(a.Path) == path.Dir(b.Path) && path.Base(a.Path) != path.Base(b.Path)
}

var digitRuns = regexp.MustCompile(`\d+`)

var titleExtras = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)

// postingTitle is a title for comparing, without "(m/f/d)" and the like.
func postingTitle(s string) string { return textnorm.Key(titleExtras.ReplaceAllString(s, " ")) }
