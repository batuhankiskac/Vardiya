package collect

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"hash/crc32"
	"html"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"golang.org/x/text/encoding/charmap"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// A model of the job boards: a fake site for each kind of source serves
// generated postings in the format of the real one, with faults, and the real
// adapter, HTTP client, collector and store read it.

type r40Post struct {
	n        int
	id       string // as the board writes it
	title    string
	company  string
	city     string // the city that must be stored
	towns    []string
	remote   model.Remote
	posted   time.Time
	deadline time.Time // zero: none
	lines    []string  // the text, line by line
	min, max int
	extra    bool // unknown fields and null in optional ones
}

type r40Board struct {
	ats      model.ATS
	complete bool // the listing is the whole board: missing postings close
	details  bool // the text comes from one request per posting
	lookup   func(id int) string
	deadline bool
	pay      bool
	towns    bool // gives every town
	remote   bool // gives the work mode
	company  bool // names the employer
	wholeDay bool // deadlines are dates
	def      *sources.Def
	size     int // page size of the site
	registry func(url string) sources.Source
	serve    func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool)
}

func (p *r40Post) url(site string) string { return site + "/ilan/" + p.id }

func (p *r40Post) html() string {
	var sb strings.Builder
	for i, l := range p.lines {
		l = html.EscapeString(l)
		switch i % 4 {
		case 0:
			sb.WriteString("<p style=\"color:red\">" + l + "</p>")
		case 1:
			sb.WriteString("<ul><li><span><b>" + l + "</b></span></li></ul>")
		case 2:
			sb.WriteString("<div><div>" + l + "<br/></div></div>")
		default:
			sb.WriteString("<table><tr><td>" + l + "</td></tr></table>")
		}
	}
	return sb.String()
}

var r40Trt = time.FixedZone("TRT", 3*3600)

type r40obj = map[string]any

// opt adds what a tolerant reader must accept.
func (p *r40Post) opt(o r40obj, nullable ...string) r40obj {
	if p.extra {
		o["brandNewField"] = r40obj{"a": []any{1, nil, "x"}}
		for _, k := range nullable {
			o[k] = nil
		}
	}
	return o
}

func r40Map(all []*r40Post, f func(p *r40Post) r40obj) []r40obj {
	out := make([]r40obj, 0, len(all))
	for _, p := range all {
		out = append(out, f(p))
	}
	return out
}

func r40Find(all []*r40Post, id string) *r40Post {
	for _, p := range all {
		if p.id == id {
			return p
		}
	}
	return nil
}

func r40Page(all []*r40Post, off, n int) []*r40Post {
	off = min(max(off, 0), len(all))
	return all[off:min(off+n, len(all))]
}

func r40Atoi(s string) int { n, _ := strconv.Atoi(s); return n }

const r40Site = "https://site.example"

func r40Num(n int) string { return strconv.Itoa(700000 + n) }

func r40Boards() []*r40Board {
	key := func(n int) string { return fmt.Sprintf("a1b2c3d4-%04d", n) }
	remoteWord := func(p *r40Post) string {
		return map[model.Remote]string{model.RemoteRemote: "Remote", model.RemoteHybrid: "Hybrid", model.RemoteOnsite: "OnSite"}[p.remote]
	}
	return []*r40Board{
		{ats: model.ATSKariyer, details: true, lookup: r40Num, deadline: true, towns: true, remote: true, company: true, wholeDay: true,
			registry: func(u string) sources.Source {
				return &sources.Kariyer{BaseURL: u, SiteURL: r40Site, PageSize: 25, DetailLimit: 8}
			},
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				if r.URL.Path == "/job" {
					p := r40Find(all, r.URL.Query().Get("jobId"))
					if p == nil {
						return nil, false
					}
					months := strings.Fields("Ocak Şubat Mart Nisan Mayıs Haziran Temmuz Ağustos Eylül Ekim Kasım Aralık")
					g := r40obj{"qualificationsWithHtml": p.html(), "closingDate": nil}
					if d := p.deadline.In(r40Trt); !p.deadline.IsZero() {
						g["closingDate"] = fmt.Sprintf("%d %s %d", d.Day(), months[d.Month()-1], d.Year())
					}
					return r40obj{"data": r40obj{"jobGeneralInformation": p.opt(g)}}, true
				}
				var q struct{ CurrentPage, Size int }
				_ = json.NewDecoder(r.Body).Decode(&q)
				return r40obj{"data": r40obj{"jobs": r40obj{"items": r40Map(r40Page(all, (q.CurrentPage-1)*q.Size, q.Size), func(p *r40Post) r40obj {
					var locs []r40obj
					for _, t := range p.towns {
						locs = append(locs, r40obj{"countryName": "Türkiye", "cityName": t})
					}
					return p.opt(r40obj{"id": r40Atoi(p.id), "title": p.title, "companyName": p.company, "jobUrl": "/ilan/" + p.id, "locationText": p.towns[0],
						"allLocations": strings.Join(p.towns, ", "), "workType": "FullTime", "workModel": remoteWord(p),
						"showTime": p.posted.In(r40Trt).Format("2006-01-02T15:04"), "locations": locs}, "redirectedInformation", "postingDate")
				})}}}, true
			}},
		{ats: model.ATSISKUR, details: true, lookup: func(n int) string { return fmt.Sprintf("%011d", 9900000+n) }, deadline: true, wholeDay: true,
			registry: func(u string) sources.Source { return &sources.ISKUR{BaseURL: u, SiteURL: r40Site, DetailLimit: 8} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				if strings.HasSuffix(r.URL.Path, "Detay.aspx") {
					p := r40Find(all, r.URL.Query().Get("uiID"))
					if p == nil {
						return nil, false
					}
					return `<!DOCTYPE html><html><body><span id="ctl01_ctlIsIlanBilgileri_ctlGenelSartlar">` + p.html() + `</span></body></html>`, true
				}
				var sb strings.Builder
				sb.WriteString(`<html><body><form id="form1"><input type="hidden" name="__VIEWSTATE" value="x"/><table>`)
				if r.Method == "POST" {
					for _, p := range r40Page(all, 0, 15) {
						d := ""
						if !p.deadline.IsZero() {
							d = p.deadline.In(r40Trt).Format("02.01.2006")
						}
						fmt.Fprintf(&sb, `<tr><td><a onclick="window.open('/Istihdam/AcikIsIlanDetay.aspx?uiID=%s')">%s</a><a data-ilanno='%s' data-sontarih='%s' data-il='İl Geneli Başvuru  (%s / MERKEZ) ' data-calismasekli='Tam Zamanlı'></a></td></tr>`,
							p.id, html.EscapeString(p.title), p.id, d, strings.ToUpperSpecial(unicode.TurkishCase, p.towns[0]))
					}
				}
				return sb.String() + `</table></form></body></html>`, true
			}},
		{ats: model.ATSKariyerKapisi, details: true, lookup: key, deadline: true, company: true,
			registry: func(u string) sources.Source {
				return &sources.KariyerKapisi{APIURL: u, SiteURL: r40Site, DetailLimit: 8}
			},
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				var q map[string]any
				_ = json.NewDecoder(r.Body).Decode(&q)
				if strings.HasSuffix(r.URL.Path, "GetIlanPreviewPublic") {
					p := r40Find(all, fmt.Sprint(q["ilanGuid"]))
					if p == nil {
						return nil, false
					}
					var sb strings.Builder
					for i, l := range p.lines {
						sb.WriteString([]string{"[justify][size=14pt]%s[/size][/justify]\r\n", "[b]%s[/b]\n", "[table][tr][td]%s[/td][/tr][/table]"}[i%3])
						s := strings.Replace(sb.String(), "%s", l, 1)
						sb.Reset()
						sb.WriteString(s)
					}
					return p.opt(r40obj{"ilanMetni": sb.String()}, "kurumAdi"), true
				}
				return r40obj{"searchIlan": r40Map(all, func(p *r40Post) r40obj {
					o := r40obj{"guid": p.id, "kurumAdi": p.company, "birimAdi": "Personel", "ilanBaslik": p.company + " - " + p.title, "ilanTipi": 1,
						"ilanTuru": "Sözleşmeli Personel İlanları, ", "basTarih": p.posted.In(r40Trt).Format("2006-01-02T15:04:05"), "bitTarih": nil}
					if !p.deadline.IsZero() {
						o["bitTarih"] = p.deadline.In(r40Trt).Format("2006-01-02T15:04:05")
					}
					return p.opt(o, "basvuruLinki", "birimAdi")
				})}, true
			}},
		{ats: model.ATSSecretCV, details: true, lookup: r40Num, deadline: true, towns: true, company: true, wholeDay: true,
			registry: func(u string) sources.Source { return &sources.SecretCV{BaseURL: u, SiteURL: r40Site, DetailLimit: 8} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				if r.URL.Path != "/is-ilanlari" {
					p := r40Find(all, r.URL.Path[strings.LastIndex(r.URL.Path, "-")+1:])
					if p == nil {
						return nil, false
					}
					o := r40obj{"@type": "JobPosting", "title": p.title, "datePosted": p.posted.In(r40Trt).Format("2006-01-02T15:04:05-07:00"), "description": strings.Join(p.lines, "\n"),
						"employmentType": "Tam Zamanlı, Engelli", "hiringOrganization": r40obj{"name": p.company},
						"jobLocation": r40obj{"address": r40obj{"addressLocality": p.towns[0], "addressRegion": p.towns[0], "addressCountry": "TR"}}}
					if p.n%2 == 0 {
						o["description"] = p.html()
					}
					if !p.deadline.IsZero() {
						o["validThrough"] = p.deadline.In(r40Trt).Format("2006-01-02")
					}
					j, _ := json.Marshal(p.opt(o, "baseSalary"))
					if p.n%3 == 0 { // line breaks inside the strings, as many pages have
						j = bytes.ReplaceAll(j, []byte(`\n`), []byte("\n"))
					}
					return `<html><head><script type="application/ld+json">` + string(j) + `</script></head><body></body></html>`, true
				}
				var sb strings.Builder
				for _, p := range r40Page(all, 0, 20) {
					fmt.Fprintf(&sb, `<div class="cv-job-box job-list"><a data-job-detail-link href="https://www.secretcv.com/firma/ilan-%s" title="x"> %s </a><a data-company-link class="company ">%s</a><span class="city d-grid">`,
						p.id, html.EscapeString(p.title), html.EscapeString(p.company))
					for _, t := range p.towns {
						sb.WriteString("<span><i></i>\n " + t + "</span>")
					}
					sb.WriteString(`<small>İlan Tarihi: 1 gün önce</small></span></div>`)
				}
				return `<html><body>` + sb.String() + `</body></html>`, true
			}},
		{ats: model.ATSGreenhouse, complete: true, lookup: r40Num, deadline: true, towns: true,
			registry: func(u string) sources.Source { return &sources.Greenhouse{BaseURL: u} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				return r40obj{"jobs": r40Map(all, func(p *r40Post) r40obj {
					o := r40obj{"id": r40Atoi(p.id), "title": p.title, "absolute_url": p.url(r40Site), "content": html.EscapeString(p.html()),
						"first_published": p.posted.In(time.FixedZone("", -5*3600)).Format(time.RFC3339), "updated_at": "2026-12-15T11:52:20-05:00",
						"location": r40obj{"name": strings.Join(p.towns, "; ")}, "departments": []any{}, "application_deadline": nil,
						"metadata": []any{r40obj{"name": "Employment Type", "value": "Full-time"}, r40obj{"name": "Disciplines", "value": []any{}}}}
					if !p.deadline.IsZero() {
						o["application_deadline"] = p.deadline.In(time.FixedZone("", -5*3600)).Format(time.RFC3339)
					}
					return p.opt(o, "metadata", "departments", "offices")
				}), "meta": r40obj{"total": len(all)}}, true
			}},
		{ats: model.ATSLever, complete: true, lookup: key, pay: true, towns: true, remote: true,
			registry: func(u string) sources.Source { return &sources.Lever{BaseURL: u} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				return r40Map(all, func(p *r40Post) r40obj {
					o := r40obj{"id": p.id, "text": p.title, "hostedUrl": p.url(r40Site), "applyUrl": p.url(r40Site) + "/apply", "createdAt": p.posted.UnixMilli(), "country": "TR",
						"workplaceType": strings.ToLower(remoteWord(p)), "description": "<div>" + p.html() + "</div>", "lists": []any{}, "additional": "",
						"categories": p.opt(r40obj{"commitment": "Full-time", "location": p.towns[0], "allLocations": p.towns}, "team", "department")}
					if p.max > 0 {
						o["salaryRange"] = r40obj{"min": p.min, "max": p.max, "currency": "TRY", "interval": "per-month-salary"}
					}
					return p.opt(o, "additional", "lists")
				}), true
			}},
		{ats: model.ATSSmartRecruiters, complete: true, details: true, lookup: r40Num, size: 7, remote: true,
			registry: func(u string) sources.Source { return &sources.SmartRecruiters{BaseURL: u} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				loc := func(p *r40Post) r40obj {
					return r40obj{"city": p.towns[0], "country": "tr", "remote": p.remote == model.RemoteRemote, "hybrid": p.remote == model.RemoteHybrid, "fullLocation": p.towns[0] + ", , Türkiye"}
				}
				if !strings.HasSuffix(r.URL.Path, "/postings") {
					p := r40Find(all, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
					if p == nil {
						return nil, false
					}
					return p.opt(r40obj{"id": p.id, "postingUrl": p.url(r40Site), "applyUrl": p.url(r40Site) + "?oga=true", "jobAd": r40obj{"sections": r40obj{
						"companyDescription": r40obj{"title": "Company", "text": nil}, "jobDescription": r40obj{"title": "Job", "text": p.html()}, "videos": r40obj{"urls": []any{}}}}}), true
				}
				off := r40Atoi(r.URL.Query().Get("offset"))
				return r40obj{"offset": off, "limit": b.size, "totalFound": len(all), "content": r40Map(r40Page(all, off, b.size), func(p *r40Post) r40obj {
					return p.opt(r40obj{"id": p.id, "name": p.title, "releasedDate": p.posted.UTC().Format("2006-01-02T15:04:05.000Z"), "location": loc(p),
						"function": r40obj{"label": "HR"}, "typeOfEmployment": r40obj{"label": "Full-time"}}, "department", "experienceLevel")
				})}, true
			}},
		{ats: model.ATSAshby, complete: true, lookup: key, pay: true, towns: true, remote: true,
			registry: func(u string) sources.Source { return &sources.Ashby{BaseURL: u} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				return r40obj{"apiVersion": "1", "jobs": r40Map(all, func(p *r40Post) r40obj {
					var more []r40obj
					for _, t := range p.towns[1:] {
						more = append(more, r40obj{"location": t})
					}
					o := r40obj{"id": p.id, "title": p.title, "employmentType": "FullTime", "location": p.towns[0], "secondaryLocations": more, "publishedAt": p.posted.UTC().Format("2006-01-02T15:04:05.000+00:00"),
						"isListed": true, "workplaceType": remoteWord(p), "jobUrl": p.url(r40Site), "applyUrl": p.url(r40Site) + "/application", "descriptionHtml": p.html(),
						"address": r40obj{"postalAddress": r40obj{"addressCountry": "Turkey", "addressLocality": p.towns[0]}}}
					if p.max > 0 {
						o["compensation"] = r40obj{"compensationTierSummary": fmt.Sprintf("TRY %d – TRY %d per month", p.min, p.max)}
					}
					return p.opt(o, "team", "department")
				})}, true
			}},
		{ats: model.ATSWorkable, complete: true, lookup: func(n int) string { return fmt.Sprintf("372BD%05d", n) }, towns: true,
			registry: func(u string) sources.Source { return &sources.Workable{BaseURL: u} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				return r40obj{"name": "X", "jobs": r40Map(all, func(p *r40Post) r40obj {
					var locs []r40obj
					for _, t := range p.towns {
						locs = append(locs, r40obj{"country": "Turkey", "countryCode": "TR", "city": t, "hidden": false})
					}
					return p.opt(r40obj{"title": p.title, "shortcode": p.id, "employment_type": "Full-time", "telecommuting": p.remote == model.RemoteRemote, "url": p.url(r40Site),
						"application_url": p.url(r40Site) + "/apply", "published_on": p.posted.UTC().Format("2006-01-02"), "country": "Turkey", "city": p.towns[0], "locations": locs, "description": p.html()}, "department", "state")
				})}, true
			}},
		{ats: model.ATSRecruitee, complete: true, lookup: r40Num, deadline: true, towns: true, remote: true,
			registry: func(u string) sources.Source { return &sources.Recruitee{BaseURLPattern: u + "/%s"} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				return r40obj{"offers": r40Map(all, func(p *r40Post) r40obj {
					var locs []r40obj
					for _, t := range p.towns {
						locs = append(locs, r40obj{"country": "Türkiye", "city": t})
					}
					o := r40obj{"id": r40Atoi(p.id), "title": p.title, "status": "published", "careers_url": p.url(r40Site), "careers_apply_url": p.url(r40Site) + "/c/new", "location": p.towns[0] + ", Türkiye",
						"city": p.towns[0], "country": "Türkiye", "country_code": "TR", "remote": p.remote == model.RemoteRemote, "hybrid": p.remote == model.RemoteHybrid, "on_site": p.remote == model.RemoteOnsite,
						"employment_type_code": "fulltime_permanent", "description": p.html(), "requirements": "<p>şart</p>", "published_at": p.posted.UTC().Format("2006-01-02 15:04:05 UTC"), "close_at": nil, "locations": locs}
					if !p.deadline.IsZero() {
						o["close_at"] = p.deadline.UTC().Format("2006-01-02 15:04:05 UTC")
					}
					return p.opt(o, "department", "requirements")
				})}, true
			}},
		{ats: model.ATSRemotive, lookup: r40Num, pay: true, company: true,
			registry: func(u string) sources.Source { return &sources.Remotive{BaseURL: u} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				return r40obj{"jobs": r40Map(all, func(p *r40Post) r40obj {
					s := ""
					if p.max > 0 {
						s = fmt.Sprintf("TRY %d - %d per month", p.min, p.max)
					}
					return p.opt(r40obj{"id": r40Atoi(p.id), "url": p.url(r40Site), "title": p.title, "company_name": p.company, "category": "X", "job_type": "full_time",
						"publication_date": p.posted.UTC().Format("2006-01-02T15:04:05"), "candidate_required_location": p.towns[0], "salary": s, "description": p.html()}, "tags")
				})}, true
			}},
		{ats: model.ATSRemoteOK, lookup: r40Num, pay: true, company: true,
			registry: func(u string) sources.Source { return &sources.RemoteOK{BaseURL: u} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				return append([]r40obj{{"last_updated": 1, "legal": "x"}}, r40Map(all, func(p *r40Post) r40obj {
					o := r40obj{"id": p.id, "url": p.url(r40Site), "position": p.title, "company": p.company, "date": p.posted.UTC().Format("2006-01-02T15:04:05+00:00"), "location": p.towns[0],
						"description": p.html(), "salary_min": p.min, "salary_max": p.max}
					if p.n%2 == 0 {
						o["id"] = r40Atoi(p.id)
					}
					return p.opt(o, "tags")
				})...), true
			}},
		{ats: model.ATSHimalayas, lookup: func(n int) string { return "https://himalayas.app/companies/x/jobs/" + strconv.Itoa(n) }, pay: true, company: true, size: 20,
			registry: func(u string) sources.Source { return &sources.Himalayas{BaseURL: u, MaxPages: 3} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				pg := r40Atoi(r.URL.Query().Get("page"))
				return r40obj{"totalCount": len(all), "jobs": r40Map(r40Page(all, (pg-1)*20, 20), func(p *r40Post) r40obj {
					o := r40obj{"guid": p.id, "applicationLink": p.id, "title": p.title, "companyName": p.company, "employmentType": "Full Time", "minSalary": nil, "maxSalary": nil, "currency": nil, "salaryPeriod": "monthly",
						"description": p.html(), "pubDate": p.posted.Unix(), "locationRestrictions": []string{"Turkey"}}
					if p.max > 0 {
						o["minSalary"], o["maxSalary"], o["currency"] = p.min, p.max, "TRY"
					}
					return p.opt(o, "seniority", "categories", "parentCategories")
				})}, true
			}},
		{ats: model.ATSArbeitnow, lookup: func(n int) string { return "ilan-" + strconv.Itoa(n) }, company: true, towns: true, size: 300,
			registry: func(u string) sources.Source { return &sources.Arbeitnow{BaseURL: u, MaxPages: 2} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				pg := r40Atoi(r.URL.Query().Get("page"))
				return r40obj{"data": r40Map(r40Page(all, (pg-1)*300, 300), func(p *r40Post) r40obj {
					return p.opt(r40obj{"slug": p.id, "url": p.url(r40Site), "title": p.title, "company_name": p.company, "description": html.EscapeString(p.html()), "remote": p.remote == model.RemoteRemote,
						"job_types": []string{"full time"}, "location": strings.Join(p.towns, "; "), "created_at": p.posted.Unix()}, "tags")
				})}, true
			}},
		{ats: model.ATSWeWorkRemotely, lookup: func(n int) string { return "ilan-" + strconv.Itoa(n) }, company: true,
			registry: func(u string) sources.Source { return &sources.WeWorkRemotely{BaseURL: u} },
			serve: func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
				var sb strings.Builder
				sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>x</title>`)
				for _, p := range all {
					fmt.Fprintf(&sb, `<item><title>%s</title><region>Anywhere in the World</region><category>X</category><type>Full-Time</type><description>%s</description><pubDate>%s</pubDate><guid>%s</guid><link>%s</link></item>`,
						r40XML(p.company+": "+p.title), r40XML(p.html()), p.posted.UTC().Format(time.RFC1123Z), p.url(r40Site), p.url(r40Site))
				}
				return sb.String() + `</channel></rss>`, true
			}},
		r40JSONBoard(), r40RSSBoard("utf-8"), r40RSSBoard("windows-1254"),
	}
}

func r40XML(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func r40JSONBoard() *r40Board {
	b := &r40Board{ats: "x-own", lookup: r40Num, deadline: true, pay: true, towns: true, remote: true, company: true, size: 6}
	b.registry = func(u string) sources.Source {
		first := 0
		return &sources.Declarative{Def: &sources.Def{ID: "own", Name: "Own", Kind: "json", Items: "data.jobs",
			Request: sources.DefRequest{URL: u + "/jobs?page={page}", MaxPages: 10, FirstPage: &first, PageSize: b.size},
			Fields: sources.DefFields{ID: sources.Paths{"id"}, Title: sources.Paths{"title"}, URL: sources.Paths{"link"}, Company: sources.Paths{"company.name"}, Location: sources.Paths{"places.name"},
				Desc: sources.Paths{"body"}, Posted: sources.Paths{"published"}, Deadline: sources.Paths{"until"}, Remote: sources.Paths{"mode"}, Salary: sources.Paths{"pay"}, Employment: sources.Paths{"type"}}}}
	}
	b.serve = func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
		pg := r40Atoi(r.URL.Query().Get("page"))
		return r40obj{"data": r40obj{"jobs": r40Map(r40Page(all, pg*b.size, b.size), func(p *r40Post) r40obj {
			var places []r40obj
			for _, t := range p.towns {
				places = append(places, r40obj{"name": t})
			}
			o := r40obj{"id": r40Atoi(p.id), "title": p.title, "link": p.url(r40Site), "company": r40obj{"name": p.company}, "places": places, "body": p.html(), "type": "Full-Time", "mode": string(p.remote)}
			switch p.n % 5 {
			case 0:
				o["published"] = p.posted.Unix()
			case 1:
				o["published"] = p.posted.UnixMilli()
			case 2:
				o["published"] = p.posted.UTC().Format(time.RFC1123Z)
			case 3:
				o["published"] = p.posted.UTC().Format("2006-01-02 15:04:05")
			default:
				o["published"] = p.posted.UTC().Format("2006-01-02T15:04:05Z0700")
			}
			if !p.deadline.IsZero() {
				o["until"] = p.deadline.Format(time.RFC3339)
			}
			if p.max > 0 {
				o["pay"] = fmt.Sprintf("%d - %d TRY per month", p.min, p.max)
			}
			return p.opt(o)
		})}}, true
	}
	return b
}

func r40RSSBoard(cs string) *r40Board {
	b := &r40Board{ats: "x-own", lookup: r40Num, deadline: true, company: true}
	b.registry = func(u string) sources.Source {
		return &sources.Declarative{Def: &sources.Def{ID: "own", Name: "Own", Kind: "rss", Request: sources.DefRequest{URL: u + "/feed.xml"},
			Fields: sources.DefFields{ID: sources.Paths{"guid"}, Title: sources.Paths{"title"}, URL: sources.Paths{"link"}, Company: sources.Paths{"dc:creator"},
				Desc: sources.Paths{"content:encoded"}, Posted: sources.Paths{"pubDate"}, Deadline: sources.Paths{"expires"}}}}
	}
	b.serve = func(b *r40Board, w http.ResponseWriter, r *http.Request, all []*r40Post) (any, bool) {
		var sb strings.Builder
		fmt.Fprintf(&sb, `<?xml version="1.0" encoding="%s"?><rss version="2.0" xmlns:atom="a" xmlns:dc="d" xmlns:content="c"><channel>`, cs)
		for _, p := range all {
			until := ""
			if !p.deadline.IsZero() {
				until = p.deadline.UTC().Format(time.RFC1123Z)
			}
			fmt.Fprintf(&sb, `<item><title><![CDATA[%s]]></title><link>%s</link><atom:link href="%s/feed"/><guid>%s</guid><dc:creator>%s</dc:creator><content:encoded><![CDATA[%s]]></content:encoded><pubDate>%s</pubDate><expires>%s</expires></item>`,
				p.title, p.url(r40Site), p.url(r40Site), p.id, r40XML(p.company), p.html(), p.posted.UTC().Format(time.RFC1123Z), until)
		}
		sb.WriteString(`</channel></rss>`)
		if cs != "utf-8" {
			out, _ := charmap.Windows1254.NewEncoder().String(sb.String())
			return out, true
		}
		return sb.String(), true
	}
	return b
}

var r40Towns = []string{"İstanbul", "Muğla", "Ankara", "Iğdır", "Şırnak", "İzmir", "Aydın", "Isparta", "Çanakkale"}
var r40Known = []string{"İstanbul", "Ankara", "İzmir"}

func r40New(r *rand.Rand, b *r40Board, n int, now time.Time) *r40Post {
	titles := []string{"Garson", "Ar-Ge & Ür-Ge Uzmanı", "C++ Geliştirici", "Hemşire (Gece)", "مهندس برمجيات", "Şoför – İLETİŞİM", "Kaynakçı \"MIG/MAG\"", "Öğretmen; Fizik", "P&LT Uzmanı"}
	if b.ats == "x-own" || b.ats == model.ATSISKUR {
		titles = titles[:4]
	}
	p := &r40Post{n: n, id: b.lookup(n), title: titles[r.Intn(len(titles))], company: []string{"Kahve & Çay A.Ş.", "Işık Ltd.", "O'Neil"}[r.Intn(3)],
		posted: now.Add(-time.Duration(r.Intn(60*24*60)) * time.Minute).Truncate(time.Minute), extra: r.Intn(3) == 0}
	if r.Intn(2) == 0 { // the others share title and employer with a posting elsewhere
		p.title += " " + strconv.Itoa(n)
	}
	for _, i := range r.Perm(len(r40Towns))[:1+r.Intn(3)] {
		p.towns = append(p.towns, r40Towns[i])
	}
	p.remote = []model.Remote{model.RemoteOnsite, model.RemoteHybrid, model.RemoteRemote}[r.Intn(3)]
	if r.Intn(4) > 0 {
		// The edges of days and years, in Turkey.
		d := time.Date(2026, 12, 25+r.Intn(12), 23, 59, 0, 0, r40Trt)
		if !b.wholeDay && r.Intn(2) == 0 {
			d = time.Date(2027, 1, 1, r.Intn(3), 30, 0, 0, r40Trt)
		}
		p.deadline = d
	}
	if b.pay && r.Intn(2) == 0 {
		p.min = 1000 * (30 + r.Intn(40))
		p.max = p.min + 1000*(1+r.Intn(30))
	}
	words := []string{"Çalışma saatleri 09:00–18:00", "maaş < 50.000 & yol > yemek", "شروط العمل", "satır", "%50 indirim", "Ağır yük", "R&D", "\"tırnak\"", "it's"}
	if b.ats == "x-own" {
		words = words[3:7]
	}
	for i := range 3 + r.Intn(6) {
		l := fmt.Sprintf("%d. madde", i)
		for range 1 + r.Intn(6) {
			l += " " + words[r.Intn(len(words))]
		}
		p.lines = append(p.lines, l)
	}
	if r.Intn(8) == 0 {
		p.lines = append(p.lines, strings.TrimSpace(strings.Repeat("uzun metin ", 8000)))
	}
	p.lines = append(p.lines, "son satır "+strconv.Itoa(n)+strings.Repeat(" .", 200)) // more than the shortest text of Kariyer Kapısı
	return p
}

// key is what makes two postings one job.
func (p *r40Post) key() string { return p.title + "|" + p.company + "|" + p.place() }

func (p *r40Post) place() string {
	for _, t := range p.towns {
		if slices.Contains(r40Known, t) {
			return t
		}
	}
	return p.towns[0]
}

type r40Server struct {
	mu      sync.Mutex
	b       *r40Board
	r       *rand.Rand
	posts   []*r40Post
	n       int // requests in this run
	details int
	fault   string
	faultAt int
	change  func() // runs before request number at
	at      int
	log     []string
}

var r40Detail = regexp.MustCompile(`/job$|Detay|Preview|/firma/|/postings/`)

func (s *r40Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	moved := strings.HasPrefix(r.URL.Path, "/moved")
	r.URL.Path = strings.TrimPrefix(r.URL.Path, "/moved")
	if !moved {
		s.n++
	}
	if s.change != nil && s.n == s.at {
		s.change()
		s.change = nil
	}
	fault := ""
	if s.n == s.faultAt && !moved {
		fault = s.fault
	}
	body, ok := s.b.serve(s.b, w, r, s.posts)
	if r40Detail.MatchString(r.URL.Path) && !moved {
		s.details++
	}
	s.log = append(s.log, r.Method+" "+r.URL.String()+" "+fault)
	zip := s.r.Intn(2) == 0
	s.mu.Unlock()
	switch fault {
	case "500":
		w.WriteHeader(500)
		return
	case "429", "429 later":
		w.Header().Set("Retry-After", map[string]string{"429": "0", "429 later": "3600"}[fault])
		w.WriteHeader(429)
		return
	case "timeout":
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
		return
	case "redirect":
		if r.Method == "GET" {
			http.Redirect(w, r, "/moved"+r.URL.RequestURI(), http.StatusFound)
			return
		}
	case "{}", "null", "<html><body><p>Bakımdayız</p></body></html>":
		_, _ = io.WriteString(w, fault)
		return
	case "empty":
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	var out []byte
	if t, is := body.(string); is {
		out = []byte(t)
	} else {
		out, _ = json.Marshal(body)
	}
	switch fault {
	case "cut":
		w.Header().Set("Content-Length", strconv.Itoa(len(out)))
		_, _ = w.Write(out[:len(out)/2])
		return
	case "cut chunked":
		_, _ = w.Write(out[:len(out)/2])
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	tag := fmt.Sprintf(`"%x"`, crc32.ChecksumIEEE(out))
	w.Header().Set("ETag", tag)
	if r.Method == "GET" && r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if zip && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		z := gzip.NewWriter(w)
		_, _ = z.Write(out)
		z.Close()
		return
	}
	_, _ = w.Write(out)
}

type r40Row struct {
	id                                                                      int64
	title, company, city, country, loc, remote, posted, deadline, url, text string
	status                                                                  string
	min, max                                                                float64
	closed                                                                  bool
	ids                                                                     []string
}

// r40Read returns the stored jobs, the job of each posting that is online, and
// all of it as text.
func r40Read(t *testing.T, st *store.Store) ([]r40Row, map[string]r40Row, string) {
	t.Helper()
	rows, err := st.DB().Query(`SELECT j.id, title, company, city, country, location_text, remote, posted_at, deadline_at, j.url, description_text, match_status,
		COALESCE(salary_min, 0), COALESCE(salary_max, 0), closed, COALESCE((SELECT group_concat(source_id, ' ') FROM job_sources s WHERE s.job_id = j.id AND s.active = 1), '') FROM jobs j ORDER BY j.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var jobs []r40Row
	byID, snap := map[string]r40Row{}, ""
	for rows.Next() {
		var r r40Row
		var ids string
		if err := rows.Scan(&r.id, &r.title, &r.company, &r.city, &r.country, &r.loc, &r.remote, &r.posted, &r.deadline, &r.url, &r.text, &r.status, &r.min, &r.max, &r.closed, &ids); err != nil {
			t.Fatal(err)
		}
		r.ids = strings.Fields(ids)
		slices.Sort(r.ids)
		jobs = append(jobs, r)
		for _, id := range r.ids {
			byID[id] = r
		}
		snap += strings.ReplaceAll(fmt.Sprintf("%+v", r), "\n", "|") + "\n"
	}
	return jobs, byID, snap
}

func TestBughuntR40CBoards(t *testing.T) {
	runs := 2
	if v, err := strconv.Atoi(os.Getenv("R40C_RUNS")); err == nil {
		runs = v // more seeds by hand
	}
	for i, b := range r40Boards() {
		t.Run(fmt.Sprintf("%s%d", b.ats, i), func(t *testing.T) {
			t.Parallel()
			for seed := 1; seed <= runs && !t.Failed(); seed++ {
				r40Run(t, b, int64(seed))
			}
		})
	}
}

func r40Run(t *testing.T, b *r40Board, seed int64) {
	r := rand.New(rand.NewSource(seed))
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	site := &r40Server{b: b, r: rand.New(rand.NewSource(seed + 1000))}
	srv := httptest.NewServer(site)
	defer srv.Close()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "src", Name: "Kaynak", ATS: b.ats, Board: "b"}}); err != nil {
		t.Fatal(err)
	}
	// AllowNonPublic: this test fetches a loopback httptest server through the
	// collector's default client and relies on the bare client's behavior
	// (blind redirect following, 429 retry) — the SSRF guard and the per-hop
	// redirect policy would refuse loopback by design. See Options.AllowNonPublic.
	c := New(st, sources.Registry{b.ats: b.registry(srv.URL)}, Options{MinInterval: time.Nanosecond, HostInterval: map[string]time.Duration{}, Timeout: time.Second, AllowNonPublic: true, Now: func() time.Time { return now }})

	n := 0
	used := map[string]bool{}
	add := func() {
		for {
			n++
			p := r40New(r, b, n, now)
			if !b.company {
				p.company = "Kaynak"
			}
			if b.ats == model.ATSSmartRecruiters {
				p.towns = p.towns[:1] // it names one
			}
			k := p.key()
			if !slices.Contains([]model.ATS{model.ATSKariyer, model.ATSSecretCV, model.ATSSmartRecruiters, model.ATSAshby, model.ATSWorkable, model.ATSRecruitee}, b.ats) {
				k = p.title + "|" + p.company // no field for the town: an unknown one does not tell two openings apart
			}
			if used[k] && b.ats != model.ATSISKUR && b.ats != model.ATSKariyerKapisi {
				continue // one opening
			}
			used[k] = true
			site.posts = slices.Insert(slices.Clone(site.posts), 0, p) // newest first
			return
		}
	}
	remove := func() {
		if len(site.posts) > 1 { // SecretCV without any posting is an error
			i := r.Intn(len(site.posts))
			site.posts = slices.Delete(slices.Clone(site.posts), i, i+1)
		}
	}
	fetch := func() string {
		now = now.Add(5 * time.Minute)
		site.mu.Lock()
		site.n, site.details, site.log = 0, 0, nil
		site.mu.Unlock()
		p, err := c.FetchCompanies(ctx, "src")
		if err != nil {
			t.Fatal(err)
		}
		return p.LastError
	}
	fail := func(step int, f string, a ...any) {
		t.Helper()
		t.Errorf("seed %d step %d: %s\n%.600s", seed, step, fmt.Sprintf(f, a...), strings.Join(site.log, "\n"))
	}
	for range r.Intn(12) + 3 {
		add()
	}
	faults := []string{"500", "429", "429 later", "redirect", "{}", "null", "empty", "cut", "cut chunked", "<html><body><p>Bakımdayız</p></body></html>"}
	for step := 1; step <= 8; step++ {
		for range r.Intn(3) {
			add()
		}
		for range r.Intn(3) {
			remove()
		}
		_, before, was := r40Read(t, st)
		old := site.posts
		site.fault, site.faultAt, site.change = "", -1, nil
		quiet := false
		switch r.Intn(4) {
		case 0, 1:
			site.fault, site.faultAt = faults[r.Intn(len(faults))], 1+r.Intn(5)
			if r.Intn(20) == 0 {
				site.fault = "timeout"
			}
		case 2:
			site.at = 1 + r.Intn(5)
			site.change = func() {
				for range 1 + r.Intn(2) {
					add()
				}
				for range r.Intn(3) {
					remove()
				}
			}
		default:
			quiet = true
		}
		fault := site.fault
		msg := fetch()
		if site.details > 8 && !b.complete && (fault != "429" || site.details > 9) { // the client asks once more after a 429
			fail(step, "%d detail requests", site.details)
		}
		_, after, is := r40Read(t, st)
		if msg != "" {
			if was != is {
				fail(step, "a failed fetch (%s, %s) changed the jobs", fault, msg)
			}
			if quiet {
				fail(step, "fetch failed: %s", msg)
			}
			continue
		}
		for id := range before {
			a, ok := after[id]
			// Online before, during and after the fetch.
			if !ok && r40Find(old, id) != nil && r40Find(site.posts, id) != nil {
				fail(step, "posting %s was closed (%s)", id, fault)
			}
			if ok && len(a.text) < len(before[id].text) {
				fail(step, "posting %s lost its text (%s)", id, fault)
			}
		}
		if t.Failed() {
			return
		}
	}

	site.fault, site.faultAt, site.change = "", -1, nil
	for range 8 {
		if msg := fetch(); msg != "" {
			fail(9, "%s", msg)
			return
		}
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET match_status = 'ok'`); err != nil {
		t.Fatal(err)
	}
	jobs, byID, snap := r40Read(t, st)
	window := len(site.posts)
	if w, ok := map[model.ATS]int{model.ATSKariyer: 25, model.ATSISKUR: 15, model.ATSSecretCV: 20}[b.ats]; ok {
		window = min(window, w)
	}
	for _, p := range site.posts[:window] {
		j, ok := byID[p.id]
		if !ok {
			fail(10, "posting %s %q is missing", p.id, p.title)
			continue
		}
		bad := func(what string, got, want any) {
			fail(10, "posting %s (%q, %v): %s = %q, want %q", p.id, p.title, p.towns, what, fmt.Sprint(got), fmt.Sprint(want))
		}
		if len(j.ids) != 1 || j.closed {
			bad("postings of its job", j.ids, p.id)
		}
		if j.title != p.title {
			bad("title", j.title, p.title)
		}
		if b.company && j.company != p.company {
			bad("company", j.company, p.company)
		}
		if !strings.Contains(j.url, p.id) {
			bad("url", j.url, p.id)
		}
		if b.towns && slices.Contains(r40Known, p.place()) && j.city != p.place() || j.city != "" && !slices.Contains(p.towns, j.city) {
			bad("city", j.city, p.place())
		}
		for _, town := range p.towns {
			if b.towns && !strings.Contains(j.loc, town) {
				bad("places", j.loc, town)
			}
		}
		if b.remote && j.remote != string(p.remote) && (b.ats != model.ATSSmartRecruiters || p.remote != model.RemoteOnsite) {
			bad("remote", j.remote, p.remote)
		}
		if b.ats != model.ATSISKUR && model.ParseTime(j.posted).Format("2006-01-02") != p.posted.UTC().Format("2006-01-02") {
			bad("posted", j.posted, p.posted.UTC())
		}
		if d := model.ParseTime(j.deadline); b.deadline && (p.deadline.IsZero() != d.IsZero() || !d.IsZero() && d.In(r40Trt).Format("2006-01-02") != p.deadline.Format("2006-01-02")) {
			// A bare date is kept as the end of that day without a zone.
			if !b.wholeDay || d.Format("2006-01-02") != p.deadline.Format("2006-01-02") {
				bad("deadline", j.deadline, p.deadline)
			}
		}
		if b.pay && (int(j.min) != p.min || int(j.max) != p.max) {
			bad("pay", []float64{j.min, j.max}, []int{p.min, p.max})
		}
		rest := "\n" + j.text + "\n"
		for i, l := range p.lines {
			at := strings.Index(rest, "\n"+l+"\n")
			if at < 0 {
				bad(fmt.Sprintf("line %d", i), rest[:min(len(rest), 300)], l[:min(len(l), 200)])
				break
			}
			rest = rest[at+len(l)+1:]
		}
	}
	for _, j := range jobs {
		if b.complete && len(j.ids) == 1 && r40Find(site.posts, j.ids[0]) == nil && !j.closed {
			fail(10, "%v is still open", j.ids)
		}
	}
	if t.Failed() {
		return
	}
	if msg := fetch(); msg != "" {
		fail(11, "%s", msg)
	}
	if _, _, again := r40Read(t, st); again != snap {
		a, b := strings.Split(snap, "\n"), strings.Split(again, "\n")
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				fail(11, "the same fetch again changed\n%.400s\n%.400s", a[i], b[i])
				break
			}
		}
	}
}

// Cancel stops every adapter soon, stores nothing and is not the fault of the source.
func TestBughuntR40CCancel(t *testing.T) {
	for i, b := range r40Boards() {
		t.Run(fmt.Sprintf("%s%d", b.ats, i), func(t *testing.T) {
			t.Parallel()
			site := &r40Server{b: b, r: rand.New(rand.NewSource(1))}
			r := rand.New(rand.NewSource(7))
			for n := range 12 {
				site.posts = append(site.posts, r40New(r, b, n+1, time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)))
			}
			srv := httptest.NewServer(site)
			defer srv.Close()
			for _, at := range []int{1, 2, 4} {
				st, err := store.Open(":memory:")
				if err != nil {
					t.Fatal(err)
				}
				defer st.Close()
				_ = st.SyncCompanies(context.Background(), []model.Company{{Slug: "src", Name: "Kaynak", ATS: b.ats, Board: "b"}})
				c := New(st, sources.Registry{b.ats: b.registry(srv.URL)}, Options{MinInterval: time.Millisecond, HostInterval: map[string]time.Duration{}, AllowNonPublic: true})
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				site.mu.Lock()
				site.n, site.fault, site.faultAt, site.at = 0, "timeout", at, at
				site.change = func() { time.AfterFunc(50*time.Millisecond, cancel) }
				site.mu.Unlock()
				start := time.Now()
				_, _ = c.FetchAll(ctx)
				if ctx.Err() == nil {
					continue // the source needs fewer requests
				}
				if d := time.Since(start); d > 2*time.Second {
					t.Errorf("request %d: cancel took %v", at, d)
				}
				var msg string
				_ = st.DB().QueryRow(`SELECT last_error FROM companies`).Scan(&msg)
				if jobs, _, _ := r40Read(t, st); len(jobs) > 0 || msg != "" {
					t.Errorf("request %d: %d jobs, %q after cancel", at, len(jobs), msg)
				}
			}
		})
	}
}

// The detail page of SecretCV is read once. The town it named was missing in
// the next fetch: shops in two towns became one job and the analysis was lost.
func TestBughuntR40CSecretCVTownStays(t *testing.T) {
	var b *r40Board
	for _, x := range r40Boards() {
		if x.ats == model.ATSSecretCV {
			b = x
		}
	}
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	site := &r40Server{b: b, r: rand.New(rand.NewSource(1)), faultAt: -1}
	for i, town := range []string{"Muğla", "Aydın"} {
		site.posts = append(site.posts, &r40Post{n: i + 1, id: b.lookup(i + 1), title: "Garson", company: "Kahve", towns: []string{town, "Merkez"}, posted: now, lines: []string{"Servis"}})
	}
	srv := httptest.NewServer(site)
	defer srv.Close()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.SyncCompanies(ctx, []model.Company{{Slug: "src", Name: "Kaynak", ATS: b.ats, Board: "b"}}); err != nil {
		t.Fatal(err)
	}
	c := New(st, sources.Registry{b.ats: b.registry(srv.URL)}, Options{MinInterval: time.Nanosecond, HostInterval: map[string]time.Duration{}, AllowNonPublic: true, Now: func() time.Time { return now }})
	var first string
	for i := range 2 {
		if _, err := c.FetchAll(ctx); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			_, _ = st.DB().Exec(`UPDATE jobs SET match_status = 'ok'`)
		}
		jobs, byID, snap := r40Read(t, st)
		if len(jobs) != 2 || byID[b.lookup(1)].city != "Muğla" || byID[b.lookup(2)].city != "Aydın" {
			t.Fatalf("fetch %d:\n%s", i+1, snap)
		}
		if i == 0 {
			first = snap
		} else if snap != first {
			t.Errorf("the second fetch changed\n%s\nto\n%s", first, snap)
		}
	}
}
