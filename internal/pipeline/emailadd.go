package pipeline

import (
	"context"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

// EmailAddResult is the outcome of adding one job found in an alert e-mail.
type EmailAddResult struct {
	JobID   int64  `json:"jobId"`
	Title   string `json:"title"`
	Company string `json:"company"`
	Created bool   `json:"created"` // false: the link was already in the pool, nothing changed
	Fetched bool   `json:"fetched"` // the job page was downloaded
	Warning string `json:"warning"`
}

// AddEmailJob stores one candidate from an alert e-mail as source
// "email:<site>". The candidate comes from the UI, so its link is classified
// again here: only links to the known job sites are accepted, and the site
// (hence the fetch policy) is derived from the link, not from the payload.
//
// LinkedIn, Indeed and Glassdoor pages are never fetched (their terms forbid
// scraping): the job keeps what the e-mail said, with the e-mail text as the
// description. Kariyer.net and Youthall pages are fetched politely (robots.txt
// honoured); when that fails the e-mail data is used and a warning is set.
// A link already in the pool is left untouched.
func (p *Pipeline) AddEmailJob(ctx context.Context, f *webfetch.Fetcher, c emailimport.Candidate) (EmailAddResult, error) {
	var res EmailAddResult
	link, ok := emailimport.Classify(c.URL)
	if !ok {
		return res, i18n.NewError("pipeline.unsupportedPostingLink")
	}
	source := emailimport.SourceFor(link.Site)
	if id, found, err := p.KnownPosting(ctx, link); err != nil {
		return res, err
	} else if found {
		res.JobID, err = p.Store.KeptJob(ctx, id)
		return res, err
	}

	title := strings.TrimSpace(c.Title)
	if title == "" {
		title = i18n.L("pipeline.untitledJob", siteName(link.Site), link.ID)
	}
	raw := sources.RawJob{
		SourceID: link.URL, URL: link.URL, ApplyURL: link.URL,
		Title: title, LocationText: strings.TrimSpace(c.Location),
		DescriptionHTML: webfetch.TextToHTML(c.Description()),
		PostedAt:        c.PostedAt,
	}
	org := strings.TrimSpace(c.Company)

	if link.Site.MayFetchPage() {
		page, pageOrg, fromLD, err := fetchRawJob(ctx, f, link.URL)
		mailTitle := strings.TrimSpace(c.Title)
		switch {
		case err != nil:
			res.Warning = i18n.L("pipeline.pageUnreadable", err.Error())
		case !fromLD && mailTitle != "" && !sameJob(page.Title, mailTitle): // a robot check, a login page
			res.Warning = i18n.L("pipeline.pageOtherJob")
		default:
			res.Fetched = true
			page.SourceID, page.URL, page.ApplyURL = link.URL, link.URL, link.URL
			if page.PostedAt == "" {
				page.PostedAt = c.PostedAt
			}
			// The same rules as in fillFromPage: without its data as JSON-LD the page
			// may name only the site, and the mail knows better.
			if !fromLD && mailTitle != "" {
				page.Title = mailTitle
			}
			if strings.TrimSpace(page.LocationText) == "" {
				page.LocationText = raw.LocationText
			}
			raw = page
			if pageOrg != "" && (fromLD || org == "") {
				org = pageOrg
			}
		}
	}

	var slug string
	if k := textnorm.Key(org); k != "" {
		slug = "email-" + strings.ReplaceAll(k, " ", "-")
	} else {
		slug = "email-" + string(link.Site) + "-" + link.ID
	}
	job := collect.Normalize(model.Company{Slug: slug, Name: org, ATS: model.ATS(source)}, raw)
	// Two shops of a chain both look for a "Nurse", and an alert knows little more:
	// one job per posting. A copy on another site is flagged as a duplicate.
	job.CanonicalKey += "|" + string(link.Site) + ":" + strings.ToLower(link.ID)
	ids, inserted, err := p.Store.UpsertJobs(ctx, model.FormatTime(p.Now()), []model.Job{job})
	if err != nil {
		return res, err
	}
	res.Title, res.Company, res.Created = job.Title, job.Company, inserted > 0
	if res.JobID, err = p.Store.KeptJob(ctx, ids[0]); err != nil {
		return res, err
	}

	if res.Fetched {
		// Only pages with real text are worth an LLM call.
		if _, qerr := p.EnqueueExtraction(ctx, []int64{res.JobID}, false, store.PriorityUserSingle); qerr != nil && !llm.IsPermanent(qerr) {
			return res, qerr
		}
	}
	return res, nil
}

// KnownPosting finds the job of a posting on a job site, also when it came another way: by
// the extension, or from the list of the site.
func (p *Pipeline) KnownPosting(ctx context.Context, link emailimport.Link) (int64, bool, error) {
	id, found, err := p.Store.JobIDBySource(ctx, emailimport.SourceFor(link.Site), link.URL)
	if err != nil || found {
		return id, found, err
	}
	posts, err := p.Store.PostingsNaming(ctx, link.ID)
	if err != nil {
		return 0, false, err
	}
	for _, s := range posts {
		for _, u := range []string{s.URL, s.ApplyURL} {
			if l, ok := emailimport.ClassifyDirect(u); ok && l.Site == link.Site && strings.EqualFold(l.ID, link.ID) {
				return s.JobID, true, nil
			}
		}
	}
	return 0, false, nil
}

func siteName(s emailimport.Site) string {
	switch s {
	case emailimport.SiteLinkedIn:
		return "LinkedIn"
	case emailimport.SiteIndeed:
		return "Indeed"
	case emailimport.SiteGlassdoor:
		return "Glassdoor"
	case emailimport.SiteKariyerNet:
		return "Kariyer.net"
	case emailimport.SiteYouthall:
		return "Youthall"
	}
	return string(s)
}
