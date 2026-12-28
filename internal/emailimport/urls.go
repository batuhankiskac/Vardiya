package emailimport

import (
	"github.com/batuhankiskac/vardiya/internal/contract"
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

// HostUnder reports whether host is one of domains itself or a subdomain of
// one: the comparison is case-insensitive and ignores a trailing dot.
func HostUnder(host string, domains map[string]bool) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// hostOf returns the host of a URL or a bare host name, lower-cased and
// without a leading "www.".
func hostOf(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
}

// boardDomains maps each site whose job links Classify parses to the domains
// it answers on. JobBoardDomains (response.go) contains all of them plus the
// boards whose links are not parsed: a board is added in one place only.
var boardDomains = map[Site]map[string]bool{
	SiteLinkedIn:   {"linkedin.com": true},
	SiteIndeed:     {"indeed.com": true},
	SiteGlassdoor:  {"glassdoor.com": true}, // the country TLDs: reGlassdoor below
	SiteKariyerNet: {"kariyer.net": true},
	SiteYouthall:   {"youthall.com": true},
}

// multiLabelSuffixes are common public suffixes made of two labels: the
// registrable domain of acme.com.tr is acme.com.tr, not com.tr.
var multiLabelSuffixes = map[string]bool{
	"com.tr": true, "org.tr": true, "net.tr": true, "gov.tr": true, "edu.tr": true,
	"gen.tr": true, "biz.tr": true, "info.tr": true, "av.tr": true, "dr.tr": true,
	"bel.tr": true, "pol.tr": true, "k12.tr": true,
	"co.uk": true, "org.uk": true, "me.uk": true, "ltd.uk": true, "plc.uk": true,
	"net.uk": true, "ac.uk": true, "gov.uk": true, "edu.uk": true,
	"com.au": true, "net.au": true, "org.au": true, "edu.au": true, "gov.au": true,
	"asn.au": true, "id.au": true,
	"co.nz": true, "net.nz": true, "org.nz": true, "govt.nz": true, "ac.nz": true,
	"com.de": true, "com.br": true, "net.br": true, "org.br": true,
	"co.jp": true, "ne.jp": true, "or.jp": true, "ac.jp": true, "go.jp": true,
	"co.in": true, "net.in": true, "org.in": true, "gov.in": true, "ac.in": true,
	"co.za": true, "org.za": true, "com.mx": true, "com.sg": true, "com.hk": true,
	"com.tw": true, "com.cn": true, "net.cn": true, "org.cn": true, "com.ar": true,
	"com.ua": true, "com.ru": true, "co.kr": true, "or.kr": true, "ac.kr": true,
	"com.pl": true,
}

// genericSuffixSLDs are second-level labels that form a two-label public
// suffix with any two-letter country-code TLD ("com.pl", "com.fr"): the rule
// covers the long tail of country suffixes multiLabelSuffixes lists only in
// part. domainCompany used to keep this rule as its own switch.
var genericSuffixSLDs = map[string]bool{
	"co": true, "com": true, "org": true, "net": true,
	"edu": true, "gov": true, "ac": true, "gen": true,
}

// suffixLabels returns how many trailing labels of host form its public
// suffix: two for a two-label suffix ("com.tr", "com.pl"), one otherwise.
// host must be lower-cased and free of a trailing dot. It is the single rule
// both Registrable and domainCompany use.
func suffixLabels(host string) int {
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return 1
	}
	if multiLabelSuffixes[parts[len(parts)-2]+"."+parts[len(parts)-1]] {
		return 2
	}
	if genericSuffixSLDs[parts[len(parts)-2]] && len([]rune(parts[len(parts)-1])) == 2 {
		return 2
	}
	return 1
}

// Registrable returns the registrable domain of host: acme.com.tr for
// mail.acme.com.tr, not com.tr.
func Registrable(host string) string {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return host
	}
	take := suffixLabels(host) + 1
	if len(parts) < take {
		return host
	}
	return strings.Join(parts[len(parts)-take:], ".")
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

// ClassifyDirect is Classify for the address of the page itself, not for one it
// carries in a parameter.
func ClassifyDirect(raw string) (Link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return Link{}, false
	}
	// Indeed names the posting it shows beside a list by another parameter.
	if q := u.Query(); HostUnder(strings.ToLower(u.Hostname()), boardDomains[SiteIndeed]) && (u.Path == "/jobs" || u.Path == "/" || u.Path == "") && reJK.MatchString(q.Get("vjk")) {
		open := *u
		open.Path, open.RawQuery = "/viewjob", "jk="+q.Get("vjk")
		u = &open
	}
	return classifyDirect(u)
}

func classifyDirect(u *url.URL) (Link, bool) {
	host := strings.ToLower(u.Hostname())
	path := u.Path
	q := u.Query()
	switch {
	case HostUnder(host, boardDomains[SiteLinkedIn]):
		if m := reLinkedInView.FindStringSubmatch(path); m != nil {
			return linkedinLink(m[1]), true
		}
		if reLinkedInSrch.MatchString(path) {
			if id := q.Get("currentJobId"); reDigits5.MatchString(id) {
				return linkedinLink(id), true
			}
		}
	case HostUnder(host, boardDomains[SiteIndeed]):
		jk := q.Get("jk")
		if reJK.MatchString(jk) && indeedPath(path) {
			h := host
			if h == "indeed.com" {
				h = "www.indeed.com"
			}
			return Link{Site: SiteIndeed, ID: strings.ToLower(jk), URL: "https://" + h + "/viewjob?jk=" + strings.ToLower(jk)}, true
		}
	case reGlassdoor.MatchString(host):
		id := contract.FirstNonBlank(q.Get("jl"), q.Get("jobListingId"), q.Get("jlid"))
		if reDigits5.MatchString(id) && (strings.Contains(path, "job-listing") || strings.Contains(path, "jobListing") || strings.HasPrefix(path, "/partner/")) {
			h := host
			if !strings.HasPrefix(h, "www.") {
				h = "www." + h
			}
			return Link{Site: SiteGlassdoor, ID: id, URL: "https://" + h + "/job-listing/j?jl=" + id}, true
		}
	case HostUnder(host, boardDomains[SiteKariyerNet]):
		if m := reKariyerPath.FindStringSubmatch(path); m != nil {
			return Link{Site: SiteKariyerNet, ID: m[1], URL: "https://www.kariyer.net" + strings.TrimRight(path, "/")}, true
		}
	case HostUnder(host, boardDomains[SiteYouthall]):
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
