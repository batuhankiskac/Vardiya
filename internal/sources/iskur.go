package sources

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// ISKUR reads the public "Açık İş İlanları" pages of Turkish Employment
// Agency (esube.iskur.gov.tr). Its robots.txt allows these paths. The search
// page is an ASP.NET WebForms form: a GET yields the hidden ViewState/Event
// Validation fields, then each query is submitted as a plain URL-encoded POST
// (no cookies, login or captcha are required for the listing). The result
// rows carry title, location, contract type, deadline and posting number;
// the public detail page carries the description.
//
// Employer names are hidden by İŞKUR until login, so postings are attributed
// to "İŞKUR" (the source URL keeps the posting). Only the first result page
// (15 postings) of each query is read, and detail pages are fetched only for
// keyword matches not already stored, capped per run.
type ISKUR struct {
	BaseURL     string
	SiteURL     string // origin used for canonical job URLs
	DetailLimit int
}

func (s *ISKUR) ATS() model.ATS { return model.ATSISKUR }

const (
	iskurSearchPath = "/Istihdam/AcikIsIlanAra.aspx"
	iskurDetailPath = "/Istihdam/AcikIsIlanDetay.aspx"
)

// iskurDefaultQueries is one empty search text: all open postings, newest
// order of the portal, for every profession. QueriesFromProfile narrows it.
var iskurDefaultQueries = []string{""}

var (
	reISKURDetail = regexp.MustCompile(`/Istihdam/AcikIsIlanDetay\.aspx\?uiID=[^'")\s]+`)
	reDigitsOnly  = regexp.MustCompile(`^\d+$`)
)

func (s *ISKUR) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	base := strings.TrimRight(contract.FirstNonEmpty(s.BaseURL, s.SiteURL, "https://esube.iskur.gov.tr"), "/")
	site := strings.TrimRight(contract.FirstNonEmpty(s.SiteURL, s.BaseURL, "https://esube.iskur.gov.tr"), "/")
	limit := s.DetailLimit
	if limit <= 0 {
		limit = 10
	}
	searchURL := base + iskurSearchPath
	formDoc, err := getBytes(ctx, c, searchURL, "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	if err != nil {
		return Result{}, err
	}
	baseForm, ok := parseISKURForm(string(formDoc))
	if !ok {
		return Result{}, i18n.NewError("sources.iskur.noForm")
	}
	var res Result
	seen := map[string]bool{}
	var fresh, retry []int
	for _, q := range queriesOr(req.Company, iskurDefaultQueries...) {
		q = strings.TrimSpace(q) // empty = the portal's unfiltered listing
		vals := cloneFormValues(baseForm)
		vals.Set("ctl04$ctlArananMetin2", q)
		vals.Set("__EVENTTARGET", "ctl04$ctlAcikIsPageCommand$CommandItem_Search")
		vals.Set("__EVENTARGUMENT", "")
		body, err := iskurPostForm(ctx, c, searchURL, vals)
		if err != nil {
			return Result{}, err
		}
		rows := parseISKURSearch(string(body))
		if _, ok := parseISKURForm(string(body)); !ok && len(rows) == 0 {
			return Result{}, errNoList
		}
		for _, row := range rows {
			if seen[row.ID] {
				continue
			}
			seen[row.ID] = true
			loc, city := iskurLocation(row.Location)
			rj := RawJob{
				SourceID:       row.ID,
				URL:            site + row.Path,
				ApplyURL:       site + row.Path,
				Title:          row.Title,
				Company:        "İŞKUR",
				LocationText:   loc,
				CityHint:       city,
				CountryHint:    "TR",
				EmploymentHint: turkishEmploymentHint(row.WorkType),
				DeadlineAt:     parseDotDateTRT(row.Deadline),
			}
			known := req.Known[rj.SourceID]
			matches := MatchKeywords(req.Company.Keywords, rj.Title) // as the collector does
			if !known && matches {
				if len(fresh) >= limit {
					// Leave beyond-cap new postings unknown until a later run:
					// storing them detail-less would make them Known and starve
					// them of detail forever.
					continue
				}
				fresh = append(fresh, len(res.Jobs))
			} else if matches && req.Thin[rj.SourceID] {
				retry = append(retry, len(res.Jobs))
			}
			res.Jobs = append(res.Jobs, rj)
		}
	}
	for n, i := range withRetries(fresh, retry, limit) {
		if n >= limit {
			break
		}
		u, err := url.Parse(res.Jobs[i].URL)
		if err != nil || u.Path == "" {
			continue
		}
		// The posting token lives in the query string (?uiID=...), so fetch
		// path+query rather than only the path.
		body, err := getBytes(ctx, c, base+u.RequestURI(), "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
		if err != nil {
			continue // a failed detail must not discard the listing row
		}
		if desc := parseISKURDetail(string(body)); desc != "" {
			res.Jobs[i].DescriptionHTML = desc
		}
	}
	return res, nil
}

func cloneFormValues(in url.Values) url.Values {
	out := make(url.Values, len(in))
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}

func iskurPostForm(ctx context.Context, c Doer, rawURL string, vals url.Values) ([]byte, error) {
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(vals.Encode()))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	hr.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	resp, err := c.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, &HTTPError{Status: resp.StatusCode, URL: rawURL}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &HTTPError{Status: resp.StatusCode, URL: rawURL}
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBody))
}

// parseISKURForm collects the default value of every submitted input/select
// of the search form (form1). Buttons and unchecked boxes are skipped, the
// same as a browser submitting the form.
func parseISKURForm(doc string) (url.Values, bool) {
	root := parseHTML(doc)
	if root == nil {
		return nil, false
	}
	var form *xhtml.Node
	walkHTML(root, func(n *xhtml.Node) bool {
		if n.Type == xhtml.ElementNode && n.Data == "form" {
			id, _ := htmlAttr(n, "id")
			if id == "form1" {
				form = n
				return false
			}
			if form == nil {
				form = n
			}
		}
		return true
	})
	if form == nil {
		return nil, false
	}
	vals := url.Values{}
	walkHTML(form, func(n *xhtml.Node) bool {
		if n.Type != xhtml.ElementNode {
			return true
		}
		name, _ := htmlAttr(n, "name")
		if name == "" {
			return true
		}
		switch n.Data {
		case "input":
			typ, _ := htmlAttr(n, "type")
			switch strings.ToLower(strings.TrimSpace(typ)) {
			case "submit", "button", "image", "reset", "file":
				return true
			case "checkbox", "radio":
				if !htmlHasAttr(n, "checked") {
					return true
				}
			}
			v, _ := htmlAttr(n, "value")
			vals.Add(name, v)
		case "select":
			chosen, has := "", false
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type != xhtml.ElementNode || c.Data != "option" {
					continue
				}
				if !has || htmlHasAttr(c, "selected") {
					v, ok := htmlAttr(c, "value")
					if !ok {
						v = htmlText(c)
					}
					chosen, has = v, true
				}
			}
			if has {
				vals.Add(name, chosen)
			}
		case "textarea":
			vals.Add(name, htmlText(n))
		}
		return true
	})
	return vals, true
}

type iskurRow struct {
	ID, Path, Title string
	Location        string
	Deadline        string
	WorkType        string
	Meslek          string
	EmployerType    string
}

func parseISKURSearch(doc string) []iskurRow {
	root := parseHTML(doc)
	if root == nil {
		return nil
	}
	var out []iskurRow
	seen := map[string]bool{}
	walkHTML(root, func(n *xhtml.Node) bool {
		if n.Type != xhtml.ElementNode || n.Data != "a" {
			return true
		}
		onclick, _ := htmlAttr(n, "onclick")
		if !strings.Contains(onclick, "AcikIsIlanDetay.aspx?uiID=") {
			return true
		}
		title := htmlText(n)
		if title == "" || reDigitsOnly.MatchString(title) {
			return true
		}
		path := reISKURDetail.FindString(onclick)
		if path == "" {
			return true
		}
		tr := htmlAncestor(n, func(x *xhtml.Node) bool {
			return x.Type == xhtml.ElementNode && x.Data == "tr"
		})
		if tr == nil {
			return true
		}
		row := iskurRow{Path: path, Title: title}
		walkHTML(tr, func(x *xhtml.Node) bool {
			if x.Type != xhtml.ElementNode {
				return true
			}
			if _, ok := htmlAttr(x, "data-ilanno"); ok {
				row.ID, _ = htmlAttr(x, "data-ilanno")
				row.Location, _ = htmlAttr(x, "data-il")
				row.Deadline, _ = htmlAttr(x, "data-sontarih")
				row.WorkType, _ = htmlAttr(x, "data-calismasekli")
				row.Meslek, _ = htmlAttr(x, "data-meslekler")
				row.EmployerType, _ = htmlAttr(x, "data-isverentur")
				return false
			}
			return true
		})
		if row.ID == "" {
			if i := strings.Index(path, "uiID="); i >= 0 {
				row.ID = path[i+len("uiID="):]
			}
		}
		if row.ID == "" || seen[row.ID] {
			return true
		}
		seen[row.ID] = true
		out = append(out, row)
		return true
	})
	return out
}

// iskurLocation turns "İl Geneli Başvuru (TRABZON / ORTAHİSAR)" into a
// location text and a city hint. Country-wide postings get no city.
func iskurLocation(raw string) (location, city string) {
	s := strings.TrimSpace(raw)
	if i := strings.Index(s, "("); i >= 0 {
		if j := strings.LastIndex(s, ")"); j > i {
			s = s[i+1 : j]
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", ""
	}
	parts := strings.Split(s, "/")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	clean := parts[:0]
	for _, p := range parts {
		if p != "" {
			clean = append(clean, p)
		}
	}
	location = strings.Join(clean, " / ")
	if len(clean) > 0 {
		city = clean[0]
		f := textnorm.Fold(city)
		if f == "turkiye" || f == "yurt geneli" || f == "yurtdisi" || strings.Contains(f, "geneli") || strings.HasSuffix(f, "basvuru") { // the words of the form
			city = ""
		}
	}
	return location, city
}

func parseISKURDetail(doc string) string {
	root := parseHTML(doc)
	if root == nil {
		return ""
	}
	var parts []string
	walkHTML(root, func(n *xhtml.Node) bool {
		if n.Type == xhtml.ElementNode && n.Data == "span" {
			id, _ := htmlAttr(n, "id")
			if strings.HasSuffix(id, "ctlGenelSartlar") || strings.HasSuffix(id, "ctlOzelSartlarText") {
				if h := strings.TrimSpace(htmlInner(n)); h != "" {
					parts = append(parts, h)
				}
			}
		}
		return true
	})
	return strings.Join(parts, "<br>")
}

// parseDotDateTRT parses İŞKUR's "15.01.2027" deadline as end of that day in
// Turkey time.
func parseDotDateTRT(s string) string {
	f := strings.Split(strings.TrimSpace(s), ".")
	if len(f) != 3 {
		return ""
	}
	d, err1 := strconv.Atoi(f[0])
	m, err2 := strconv.Atoi(f[1])
	y, err3 := strconv.Atoi(f[2])
	if err1 != nil || err2 != nil || err3 != nil || d < 1 || d > 31 || m < 1 || m > 12 || y < 1900 {
		return ""
	}
	return model.FormatTime(time.Date(y, time.Month(m), d, 23, 59, 0, 0, trt))
}
