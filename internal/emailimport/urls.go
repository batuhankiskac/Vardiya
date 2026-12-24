package emailimport

import (
	"net/url"
	"regexp"
	"strings"
)

// Site identifies a job board that sends alert e-mails.
type Site string

const (
	SiteLinkedIn   Site = "linkedin"
	SiteIndeed     Site = "indeed"
	SiteGlassdoor  Site = "glassdoor"
	SiteKariyerNet Site = "kariyernet"
	SiteYouthall   Site = "youthall"
)

// SourcePrefix prefixes the job source of every e-mail imported job.
const SourcePrefix = "email:"

// SourceFor is the jobs.source value for a site ("email:linkedin").
func SourceFor(s Site) string { return SourcePrefix + string(s) }

// MayFetchPage reports whether Vardiya may download the job page itself.
// LinkedIn, Indeed and Glassdoor forbid scraping, so for them only what the
// e-mail contains is stored; the others are fetched politely (robots.txt
// honoured by the fetcher).
func (s Site) MayFetchPage() bool { return s == SiteKariyerNet || s == SiteYouthall }

// Link is a classified job link.
type Link struct {
	Site Site
	ID   string // site specific job id (Youthall: path slug, or employer/slug)
	URL  string // canonical URL without tracking parameters
}

// wrapperParams are query parameters that tracking redirects use to carry
// the real destination.
var wrapperParams = []string{"url", "u", "redirect", "redirect_url", "redirecturl", "target", "dest", "destination", "link", "to", "q", "uri", "r"}

// Classify returns the canonical job link behind raw, unwrapping up to four
// levels of tracking redirects whose destination is a query parameter.
// Redirects that need a network round trip are not followed.
func Classify(raw string) (Link, bool) {
	cur := strings.TrimSpace(raw)
	for range 5 {
		u, err := url.Parse(cur)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return Link{}, false
		}
		if l, ok := classifyDirect(u); ok {
			return l, true
		}
		next := ""
		q := u.Query()
		for _, p := range wrapperParams {
			v := q.Get(p)
			if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
				next = v
				break
			}
		}
		if next == "" {
			return Link{}, false
		}
		cur = next
	}
	return Link{}, false
}

func hostIs(host, domain string) bool {
	host = strings.ToLower(host)
	return host == domain || strings.HasSuffix(host, "."+domain)
}

var (
	reLinkedInView = regexp.MustCompile(`^/(?:comm/)?jobs/view/(?:[^/?#]*-)?(\d{5,})/?$`)
	reLinkedInSrch = regexp.MustCompile(`^/(?:comm/)?jobs/(?:search|collections)`)
	reDigits5      = regexp.MustCompile(`^\d{5,}$`)
	reJK           = regexp.MustCompile(`^[0-9a-fA-F]{8,32}$`)
	reGlassdoor    = regexp.MustCompile(`(^|\.)glassdoor\.(com|[a-z]{2}|com?\.[a-z]{2})$`)
	reKariyerPath  = regexp.MustCompile(`^/is-ilani/[^/?#]+?-?(\d{5,})/?$`)
	reYouthallPath = regexp.MustCompile(`^/(?:(?:tr|en)/)?(?:jobs|internships|job|internship|is-ilanlari|staj-ilanlari)/([^/?#]+)/?$`)
	// The site itself names a posting by employer: /tr/Shell/it-internship_1330/.
	reYouthallJob = regexp.MustCompile(`^/(?:tr|en)/([^/?#]+/[^/?#]+_\d+)/?$`)
)

func classifyDirect(u *url.URL) (Link, bool) {
	host := strings.ToLower(u.Hostname())
	path := u.Path
	q := u.Query()
	switch {
	case hostIs(host, "linkedin.com"):
		if m := reLinkedInView.FindStringSubmatch(path); m != nil {
			return linkedinLink(m[1]), true
		}
		if reLinkedInSrch.MatchString(path) {
			if id := q.Get("currentJobId"); reDigits5.MatchString(id) {
				return linkedinLink(id), true
			}
		}
	case hostIs(host, "indeed.com"):
		jk := q.Get("jk")
		if reJK.MatchString(jk) && indeedPath(path) {
			h := host
			if h == "indeed.com" {
				h = "www.indeed.com"
			}
			return Link{Site: SiteIndeed, ID: strings.ToLower(jk), URL: "https://" + h + "/viewjob?jk=" + strings.ToLower(jk)}, true
		}
	case reGlassdoor.MatchString(host):
		id := firstNonEmptyStr(q.Get("jl"), q.Get("jobListingId"), q.Get("jlid"))
		if reDigits5.MatchString(id) && (strings.Contains(path, "job-listing") || strings.Contains(path, "jobListing") || strings.HasPrefix(path, "/partner/")) {
			h := host
			if !strings.HasPrefix(h, "www.") {
				h = "www." + h
			}
			return Link{Site: SiteGlassdoor, ID: id, URL: "https://" + h + "/job-listing/j?jl=" + id}, true
		}
	case hostIs(host, "kariyer.net"):
		if m := reKariyerPath.FindStringSubmatch(path); m != nil {
			return Link{Site: SiteKariyerNet, ID: m[1], URL: "https://www.kariyer.net" + strings.TrimRight(path, "/")}, true
		}
	case hostIs(host, "youthall.com"):
		m := reYouthallPath.FindStringSubmatch(path)
		if m == nil {
			m = reYouthallJob.FindStringSubmatch(path)
		}
		if m != nil {
			return Link{Site: SiteYouthall, ID: m[1], URL: "https://www.youthall.com" + strings.TrimRight(path, "/") + "/"}, true
		}
	}
	return Link{}, false
}

func linkedinLink(id string) Link {
	return Link{Site: SiteLinkedIn, ID: id, URL: "https://www.linkedin.com/jobs/view/" + id}
}

func indeedPath(p string) bool {
	for _, pre := range []string{"/viewjob", "/rc/clk", "/pagead/clk", "/clk", "/m/viewjob", "/m/basecamp/viewjob", "/cmp/"} {
		if strings.HasPrefix(p, pre) {
			return true
		}
	}
	return false
}

func firstNonEmptyStr(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// SiteFromSender guesses the board from the sender domain ("" when unknown).
func SiteFromSender(domain string) Site {
	switch {
	case hostIs(domain, "linkedin.com"):
		return SiteLinkedIn
	case hostIs(domain, "indeed.com"):
		return SiteIndeed
	case reGlassdoor.MatchString(strings.ToLower(domain)):
		return SiteGlassdoor
	case hostIs(domain, "kariyer.net"):
		return SiteKariyerNet
	case hostIs(domain, "youthall.com"):
		return SiteYouthall
	}
	return ""
}
