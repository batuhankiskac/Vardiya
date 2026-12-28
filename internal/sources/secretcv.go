package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"net/url"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// SecretCV reads the public HTML listings of secretcv.com. Its robots.txt
// allows the category and job detail pages but disallows the search path
// (/is-ilanlari/ara), pagination and other query-string views, so the adapter
// only fetches clean /is-ilanlari/... category paths and individual job pages.
// The listing card gives title, employer and location; the detail page's
// schema.org JobPosting JSON-LD gives description, dates and contract hint.
//
// Queries are category paths relative to the site (is-ilanlari/staj-is-ilanlari,
// ...); each is fetched once without query strings. Detail requests are only
// made for keyword matches not already known, capped per run.
type SecretCV struct {
	BaseURL     string
	SiteURL     string // origin used for canonical job URLs
	DetailLimit int
}

func (s *SecretCV) ATS() model.ATS { return model.ATSSecretCV }

// secretCVDefaultQueries is the site's general listing (every profession and
// city). City pages are derived from the profile by SecretCVPathsFromCities.
var secretCVDefaultQueries = []string{"is-ilanlari"}

// secretCVListPath validates a configured category path. Only clean
// /is-ilanlari paths are accepted: no query strings, no percent escapes and
// never the robots-disallowed search prefix.
func secretCVListPath(q string) (string, bool) {
	q = strings.Trim(strings.TrimSpace(q), "/")
	if q == "" || q == "is-ilanlari" {
		return q, q == "is-ilanlari"
	}
	if !strings.HasPrefix(q, "is-ilanlari/") || strings.HasPrefix(q, "is-ilanlari/ara") {
		return "", false
	}
	if strings.Contains(q, "..") || strings.Contains(q, "//") {
		return "", false
	}
	for _, r := range q {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '/' || r == '_' {
			continue
		}
		return "", false
	}
	return q, true
}

var reSecretCVJobID = regexp.MustCompile(`-(\d+)$`)

func secretCVJobPath(href string) (path, id string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", "", false
	}
	p := strings.TrimRight(u.Path, "/")
	if p != "" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if strings.Count(p, "/") < 2 {
		return "", "", false
	}
	m := reSecretCVJobID.FindStringSubmatch(p)
	if len(m) != 2 {
		return "", "", false
	}
	return p, m[1], true
}

type secretCVCard struct {
	ID, Path, Title, Company, Location string
}

func parseSecretCVList(doc string) []secretCVCard {
	root := parseHTML(doc)
	if root == nil {
		return nil
	}
	var out []secretCVCard
	seen := map[string]bool{}
	walkHTML(root, func(n *xhtml.Node) bool {
		if n.Type != xhtml.ElementNode || n.Data != "a" || !htmlHasAttr(n, "data-job-detail-link") {
			return true
		}
		href, _ := htmlAttr(n, "href")
		path, id, ok := secretCVJobPath(href)
		if !ok || seen[id] {
			return true
		}
		title := htmlText(n)
		if title == "" {
			if t, _ := htmlAttr(n, "title"); t != "" {
				title = strings.TrimSpace(strings.TrimSuffix(t, "İş İlanı Detayı"))
			}
		}
		if title == "" {
			return true
		}
		card := htmlAncestor(n, func(x *xhtml.Node) bool {
			return x.Type == xhtml.ElementNode && htmlClassHas(x, "cv-job-box")
		})
		if card == nil {
			// Sponsored carousel tiles use a different layout and often repeat
			// jobs; skip them rather than guess their fields.
			return true
		}
		company := ""
		if a := htmlDescendant(card, func(x *xhtml.Node) bool {
			return x.Type == xhtml.ElementNode && x.Data == "a" && htmlClassHas(x, "company")
		}); a != nil {
			company = htmlText(a)
		}
		if company == "" {
			if a := htmlDescendant(card, func(x *xhtml.Node) bool {
				return x.Type == xhtml.ElementNode && x.Data == "a" && htmlHasAttr(x, "data-company-link")
			}); a != nil {
				company = htmlText(a)
				if t, _ := htmlAttr(a, "title"); company == "" && t != "" {
					company = strings.TrimSpace(strings.TrimSuffix(t, " İş İlanları"))
				}
			}
		}
		seen[id] = true
		out = append(out, secretCVCard{
			ID:       id,
			Path:     path,
			Title:    title,
			Company:  company,
			Location: secretCVLocation(card),
		})
		return true
	})
	return out
}

func secretCVLocation(card *xhtml.Node) string {
	city := htmlDescendant(card, func(n *xhtml.Node) bool {
		return n.Type == xhtml.ElementNode && htmlClassHas(n, "city")
	})
	if city == nil {
		return ""
	}
	var parts []string
	for c := city.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != xhtml.ElementNode || c.Data != "span" {
			continue
		}
		if t := htmlText(c); t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, " / ")
	}
	t := htmlText(city)
	if i := strings.Index(t, "İlan Tarihi"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	return t
}

type secretCVDetail struct {
	Title          string
	Description    string
	DatePosted     string
	ValidThrough   string
	EmploymentType string
	Company        string
	Locality       string
	Region         string
	Country        string
}

func parseSecretCVDetail(doc string) (secretCVDetail, bool) {
	root := parseHTML(doc)
	if root == nil {
		return secretCVDetail{}, false
	}
	var out secretCVDetail
	found := false
	walkHTML(root, func(n *xhtml.Node) bool {
		if found || n.Type != xhtml.ElementNode || n.Data != "script" {
			return true
		}
		typ, _ := htmlAttr(n, "type")
		if !strings.EqualFold(strings.TrimSpace(typ), "application/ld+json") || n.FirstChild == nil {
			return true
		}
		var sb strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == xhtml.TextNode {
				sb.WriteString(c.Data)
			}
		}
		raw := strings.TrimSpace(sb.String())
		if raw == "" {
			return true
		}
		var v any
		if json.Unmarshal([]byte(raw), &v) != nil && json.Unmarshal([]byte(escapeBreaks(raw)), &v) != nil {
			return true
		}
		for _, m := range secretCVJSONMaps(v) {
			if !secretCVJSONTypeIs(m, "JobPosting") {
				continue
			}
			out.Title = jsonString(m["title"])
			out.Description = jsonString(m["description"])
			out.DatePosted = jsonString(m["datePosted"])
			out.ValidThrough = jsonString(m["validThrough"])
			out.EmploymentType = jsonStringsJoined(m["employmentType"], ", ")
			if org := jsonMap(m["hiringOrganization"]); org != nil {
				out.Company = jsonString(org["name"])
			} else {
				out.Company = jsonString(m["hiringOrganization"])
			}
			loc := jsonMap(m["jobLocation"])
			if loc == nil {
				if arr, ok := m["jobLocation"].([]any); ok && len(arr) > 0 {
					loc = jsonMap(arr[0])
				}
			}
			if loc != nil {
				addr := jsonMap(loc["address"])
				if addr == nil {
					addr = loc
				}
				out.Locality = jsonString(addr["addressLocality"])
				out.Region = jsonString(addr["addressRegion"])
				out.Country = jsonString(addr["addressCountry"])
			}
			found = out.Title != "" || out.Description != ""
			return false
		}
		return true
	})
	return out, found
}

// escapeBreaks repairs JSON with line breaks and tabs inside its strings, which
// many pages have. Outside of strings they stay as they are.
func escapeBreaks(s string) string {
	var b strings.Builder
	inString, escaped := false, false
	for _, r := range s {
		switch {
		case inString && r < ' ':
			fmt.Fprintf(&b, `\u%04x`, r)
			escaped = false
			continue
		case escaped:
			escaped = false
		case r == '\\':
			escaped = inString
		case r == '"':
			inString = !inString
		}
		b.WriteRune(r)
	}
	return b.String()
}

func secretCVJSONMaps(v any) []map[string]any {
	switch x := v.(type) {
	case []any:
		var out []map[string]any
		for _, e := range x {
			out = append(out, secretCVJSONMaps(e)...)
		}
		return out
	case map[string]any:
		out := []map[string]any{x}
		if g, ok := x["@graph"]; ok {
			out = append(out, secretCVJSONMaps(g)...)
		}
		return out
	}
	return nil
}

func secretCVJSONTypeIs(m map[string]any, want string) bool {
	switch t := m["@type"].(type) {
	case string:
		return t == want
	case []any:
		for _, e := range t {
			if s, _ := e.(string); s == want {
				return true
			}
		}
	}
	return false
}

func jsonString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case map[string]any:
		for _, k := range []string{"name", "value", "url"} {
			if s := jsonString(x[k]); s != "" {
				return s
			}
		}
	}
	return ""
}

func jsonStringsJoined(v any, sep string) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		var parts []string
		for _, e := range x {
			if s := jsonString(e); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, sep)
	}
	return ""
}

func jsonMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func (s *SecretCV) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	base := strings.TrimRight(contract.FirstNonEmpty(s.BaseURL, s.SiteURL, "https://www.secretcv.com"), "/")
	site := strings.TrimRight(contract.FirstNonEmpty(s.SiteURL, s.BaseURL, "https://www.secretcv.com"), "/")
	limit := s.DetailLimit
	if limit <= 0 {
		limit = 10
	}
	var res Result
	seen := map[string]bool{}
	var fresh, retry []int
	queries := queriesOr(req.Company, secretCVDefaultQueries...)
	read, missing := 0, error(nil)
	for _, q := range queries {
		if u, err := url.Parse(strings.TrimSpace(q)); err == nil && strings.TrimPrefix(u.Hostname(), "www.") == "secretcv.com" && u.RawQuery == "" {
			q = u.EscapedPath() // the pasted address of a page
		}
		path, ok := secretCVListPath(q)
		if !ok {
			continue
		}
		body, err := getBytes(ctx, c, base+"/"+path, "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
		if errors.Is(err, ErrBoardNotFound) && len(queries) > 1 {
			// A profile-derived city page may not exist on the site: skip it
			// instead of failing the whole source.
			missing = err
			continue
		}
		if err != nil {
			return Result{}, err
		}
		read++
		cards := parseSecretCVList(string(body))
		if len(cards) == 0 && path == secretCVDefaultQueries[0] {
			return Result{}, errNoList // the general listing is never empty
		}
		for _, card := range cards {
			if seen[card.ID] {
				continue
			}
			seen[card.ID] = true
			rj := RawJob{
				SourceID:     card.ID,
				URL:          site + card.Path,
				ApplyURL:     site + card.Path,
				Title:        card.Title,
				Company:      card.Company,
				LocationText: card.Location,
			}
			// The town of the card, not of the detail page, which is read only
			// once: the job must keep its place in later fetches.
			rj.CityHint, _, _ = strings.Cut(card.Location, " / ")
			known := req.Known[rj.SourceID]
			matches := MatchKeywords(req.Company.Keywords, rj.Title) // as the collector does
			if !known && matches {
				if len(fresh) >= limit {
					// Keep beyond-cap new postings out of the listing: if they
					// were stored without their detail they would be "known"
					// next run and never get a description.
					continue
				}
				fresh = append(fresh, len(res.Jobs))
			} else if matches && req.Thin[rj.SourceID] {
				retry = append(retry, len(res.Jobs))
			}
			res.Jobs = append(res.Jobs, rj)
		}
	}
	if read == 0 && missing != nil {
		return Result{}, missing // no page at all: the site changed
	}
	if read == 0 {
		return Result{}, i18n.NewError("sources.secretcv.badPages")
	}
	for n, i := range withRetries(fresh, retry, limit) {
		if n >= limit {
			break
		}
		u, err := url.Parse(res.Jobs[i].URL)
		if err != nil || u.Path == "" {
			continue
		}
		body, err := getBytes(ctx, c, base+u.Path, "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
		if err != nil {
			continue // a failed detail must not discard the listing card
		}
		d, ok := parseSecretCVDetail(string(body))
		if !ok {
			continue
		}
		j := &res.Jobs[i]
		if d.Description != "" {
			j.DescriptionHTML = secretCVDescriptionHTML(d.Description)
		}
		if t := timeFrom(d.DatePosted); t != "" {
			j.PostedAt = t
			addStructured(j, "posted_at")
		}
		if t := timeFrom(wholeDay(d.ValidThrough)); t != "" {
			j.DeadlineAt = t
			addStructured(j, "deadline")
		}
		if d.EmploymentType != "" {
			hint := turkishEmploymentHint(d.EmploymentType)
			j.EmploymentHint = hint
			if hint != model.EmploymentUnknown {
				addStructured(j, "employment_type")
			}
		}
		if j.Company == "" {
			j.Company = d.Company
		}
		if j.LocationText == "" {
			j.LocationText = joinNonEmpty(" / ", d.Locality, d.Region)
		}
		if d.Locality != "" || d.Region != "" {
			j.CityHint = contract.FirstNonEmpty(j.CityHint, d.Locality, d.Region)
			addStructured(j, "city")
		}
		if j.CountryHint == "" && d.Country != "" {
			j.CountryHint = d.Country
			addStructured(j, "country")
		}
	}
	return res, nil
}

func addStructured(j *RawJob, key string) {
	for _, existing := range j.Structured {
		if existing == key {
			return
		}
	}
	j.Structured = append(j.Structured, key)
}

func secretCVDescriptionHTML(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, "<") {
		return s
	}
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			b.WriteString("<p>" + htmlEscape(line) + "</p>")
		}
	}
	if b.Len() == 0 {
		return "<p>" + htmlEscape(s) + "</p>"
	}
	return b.String()
}

// turkishEmploymentHint extends employmentFromLabel with the Turkish labels
// the boards publish ("Tam Zamanlı", "Yarı Zamanlı", "Sözleşmeli", "Stajyer").
func turkishEmploymentHint(s string) model.EmploymentType {
	k := strings.TrimSpace(notIntern.Replace(textnorm.Fold(s)))
	switch {
	case k == "":
		return model.EmploymentUnknown
	case strings.Contains(k, "staj") || strings.Contains(k, "intern") || strings.Contains(k, "trainee"):
		return model.EmploymentInternship
	case strings.Contains(k, "tam zamanli") || strings.Contains(k, "tam sureli") || strings.Contains(k, "full time") || strings.Contains(k, "fulltime"):
		return model.EmploymentFullTime
	case strings.Contains(k, "yari zamanli") || strings.Contains(k, "kismi zamanli") || strings.Contains(k, "kismi sureli") || strings.Contains(k, "part time") || strings.Contains(k, "parttime"):
		return model.EmploymentPartTime
	case strings.Contains(k, "sozlesmeli") || strings.Contains(k, "contract") || strings.Contains(k, "temporary") || strings.Contains(k, "gecici"):
		return model.EmploymentContract
	}
	return employmentFromLabel(s)
}
