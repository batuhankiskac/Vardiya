package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"

	"golang.org/x/net/html/charset"
)

// Declarative is the adapter of one YAML-defined source. One instance exists
// per definition and is registered under Def.ATSID().
type Declarative struct {
	Def *Def
}

func (a *Declarative) ATS() model.ATS { return a.Def.ATSID() }

// Fetch reads every page of every query and maps the items to RawJobs.
// Any failing request fails the whole fetch (adapter contract: never return a
// partial listing without an error).
func (a *Declarative) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	d := a.Def
	queries := []string{""}
	if strings.Contains(d.Request.URL, "{query}") {
		qs := req.Company.Queries
		if len(qs) == 0 {
			qs = d.Queries
		}
		if len(qs) > 0 {
			queries = qs
		}
		if len(queries) > DeclMaxQueries {
			queries = queries[:DeclMaxQueries]
		}
	}
	first := 1
	if d.Request.FirstPage != nil {
		first = *d.Request.FirstPage
	}
	var res Result
	seen := map[string]bool{}
	rawItems := 0
	for _, q := range queries {
		page := map[string]bool{} // postings of this query, to notice repeated pages
		for i := 0; i < max(d.Request.MaxPages, 1); i++ {
			target := expandURL(d.Request.URL, first+i, q)
			body, err := a.get(ctx, c, target)
			if errors.Is(err, ErrBoardNotFound) && len(page) > 0 {
				break // past the last page
			}
			if err != nil {
				return Result{}, err
			}
			items, err := a.items(body)
			if errors.As(err, new(nullItems)) && len(page) > 0 {
				break
			}
			if err != nil {
				return Result{}, fmt.Errorf(i18n.L("sources.decl.targetErr"), target, err)
			}
			rawItems += len(items)
			added := 0
			for _, it := range items {
				rj, ok := a.mapItem(it, target)
				if !ok {
					continue
				}
				if !page[rj.SourceID] {
					page[rj.SourceID] = true
					added++
				}
				if seen[rj.SourceID] {
					continue
				}
				seen[rj.SourceID] = true
				res.Jobs = append(res.Jobs, rj)
				if len(res.Jobs) >= DeclMaxItems {
					return res, nil
				}
			}
			// Stop on an empty page, a short page, or a server that ignores the
			// page parameter and keeps returning the same postings.
			if len(items) == 0 || added == 0 || (d.Request.PageSize > 0 && len(items) < d.Request.PageSize) {
				break
			}
		}
	}
	if rawItems > 0 && len(res.Jobs) == 0 {
		return Result{}, i18n.Errorf("sources.decl.noUsableItems")
	}
	return res, nil
}

// get performs the GET with the definition's headers. Redirects stay inside
// http(s) because net/http only follows those.
func (a *Declarative) get(ctx context.Context, c Doer, target string) ([]byte, error) {
	if err := checkHTTPURL(target); err != nil {
		return nil, fmt.Errorf(i18n.L("sources.decl.targetErr"), target, err)
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	accept := "application/json"
	if a.Def.Kind == "rss" {
		accept = "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.8"
	}
	hr.Header.Set("Accept", accept)
	for k, v := range a.Def.Request.Headers {
		hr.Header.Set(k, v)
	}
	resp, err := c.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%w: %s", ErrBoardNotFound, target)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return nil, &HTTPError{Status: resp.StatusCode, URL: target}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, DeclMaxBody+1))
	if err != nil {
		return nil, err
	}
	if len(b) > DeclMaxBody {
		return nil, i18n.Errorf("sources.decl.responseTooLarge", target, DeclMaxBody>>20)
	}
	return b, nil
}

// declItem is one posting before mapping; text() reads field paths from it.
type declItem interface {
	text(p Paths) string
}

func (a *Declarative) items(body []byte) ([]declItem, error) {
	if a.Def.Kind == "rss" {
		return rssItems(body)
	}
	return jsonItems(body, a.Def.Items)
}

// mapItem converts one item into a RawJob; ok is false for postings without
// a title or a valid http(s) URL.
func (a *Declarative) mapItem(it declItem, requestURL string) (RawJob, bool) {
	d := a.Def
	f := d.Fields
	title := strings.TrimSpace(it.text(f.Title))
	link := resolveURL(requestURL, firstText(it, f.URL))
	if title == "" || link == "" {
		return RawJob{}, false
	}
	id := strings.TrimSpace(it.text(f.ID))
	if id == "" {
		id = link
	}
	company := strings.TrimSpace(it.text(f.Company))
	if company == "" {
		company = d.Defaults.Company
	}
	if company == "" {
		company = d.Name
	}
	remote := remoteFromText(it.text(f.Remote))
	if strings.TrimSpace(it.text(f.Remote)) == "" {
		remote = remoteFromText(d.Defaults.Remote)
	}
	empl := employmentFromLabel(it.text(f.Employment))
	if strings.TrimSpace(it.text(f.Employment)) == "" {
		empl = employmentFromLabel(d.Defaults.Employment)
	}
	loc := strings.TrimSpace(it.text(f.Location))
	if remote == model.RemoteRemote {
		loc = joinNonEmpty(" · ", "Remote", loc)
	}
	return RawJob{
		SourceID:        id,
		URL:             link,
		Title:           title,
		Company:         company,
		Department:      strings.TrimSpace(it.text(f.Department)),
		LocationText:    loc,
		RemoteHint:      remote,
		EmploymentHint:  empl,
		FilterText:      it.text(f.Tags),
		DescriptionHTML: it.text(f.Desc),
		PostedAt:        declTime(it.text(f.Posted), f.PostedFormat),
		DeadlineAt:      declTime(wholeDay(it.text(f.Deadline)), f.PostedFormat),
		SalaryText:      payText(it, f.Salary),
	}, true
}

var (
	rePlainAmount = regexp.MustCompile(`(?i)^[$€£₺]?\s*(\d{1,3}([.,]\d{3})+|\d+)([.,]\d+)?\s*([$€£₺]|TL|TRY|USD|EUR|GBP)?$`)
	reZeroAmount  = regexp.MustCompile(`(?i)^[$€£₺]?\s*0+([.,]0+)?\s*([$€£₺]|[a-z]{2,3})?$`)
)

// payText joins "salary: [min, max]" as a range: a comma would leave two amounts.
// Many boards write 0 for an end they do not know.
func payText(it declItem, p Paths) string {
	for i := 0; i+1 < len(p); i++ {
		lo, hi := strings.TrimSpace(it.text(p[i:i+1])), strings.TrimSpace(it.text(p[i+1:i+2]))
		if !rePlainAmount.MatchString(lo) || !rePlainAmount.MatchString(hi) {
			continue
		}
		pay := lo + " - " + hi
		switch noLo, noHi := reZeroAmount.MatchString(lo), reZeroAmount.MatchString(hi); {
		case noLo && noHi:
			// "min: 0, max: 0, text: 30.000 TL net"; a currency alone is no pay.
			if rest := strings.Join(strings.Fields(it.text(p[:i])+" "+it.text(p[i+2:])), " "); strings.ContainsAny(rest, "123456789") {
				return rest
			}
			return ""
		case noLo:
			pay = hi
		case noHi:
			pay = lo
		}
		return strings.Join(strings.Fields(pay+" "+it.text(p[:i])+" "+it.text(p[i+2:])), " ")
	}
	return strings.TrimSpace(it.text(p))
}

// firstText is the text of the first path with one. An RSS item may hold a
// <link> and an <atom:link>, which text would join.
func firstText(it declItem, p Paths) string {
	for _, path := range p {
		if r, ok := it.(rssItem); ok {
			if v := r.values(path); len(v) > 0 {
				return v[0]
			}
		} else if s := it.text(Paths{path}); s != "" {
			return s
		}
	}
	return ""
}

// resolveURL resolves raw against the request URL and returns "" unless the
// result is an http(s) URL.
func resolveURL(base, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil {
		return ""
	}
	u, err := b.Parse(raw)
	if err != nil || checkHTTPURL(u.String()) != nil {
		return ""
	}
	return u.String()
}

var reNoOffice = regexp.MustCompile(`\bno office\b`)

// remoteFromText maps free text or a boolean to a work-place mode; anything
// unclear (including "false") is unknown.
func remoteFromText(s string) model.Remote {
	k := strings.TrimSpace(reNoOffice.ReplaceAllString(textnorm.StripNotRemote(textnorm.Fold(s)), ""))
	switch {
	case k == "" || k == "false" || k == "no" || k == "0":
		return model.RemoteUnknown
	case strings.Contains(k, "hybrid") || strings.Contains(k, "hibrit"):
		return model.RemoteHybrid
	case strings.Contains(k, "home office") || strings.Contains(k, "home-office") || strings.Contains(k, "home ofis"): // not the office below
		return model.RemoteRemote
	case strings.Contains(k, "onsite") || strings.Contains(k, "on-site") || strings.Contains(k, "on site") || strings.Contains(k, "office") || strings.Contains(k, "ofis"):
		return model.RemoteOnsite
	case k == "true" || k == "yes" || k == "1" || strings.Contains(k, "remote") || strings.Contains(k, "uzaktan") || strings.Contains(k, "anywhere"):
		return model.RemoteRemote
	}
	return model.RemoteUnknown
}

// declTime parses a date string, epoch seconds/milliseconds, or the optional
// custom layout; "" when it cannot be read.
func declTime(s, layout string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if layout != "" {
		if t, err := time.Parse(layout, s); err == nil {
			return model.FormatTime(t)
		}
	}
	if t, err := time.Parse("20060102", s); err == nil {
		return model.FormatTime(t)
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		if n >= 1e11 {
			return timeFromMillis(n)
		}
		return timeFromEpoch(n)
	}
	if v := timeFrom(s); v != "" {
		return v
	}
	for _, l := range []string{time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", "2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02T15:04:05Z0700", "02.01.2006"} {
		if t, err := time.Parse(l, s); err == nil {
			return model.FormatTime(t)
		}
	}
	return ""
}

// ---- json ----

type jsonItem struct{ v any }

// nullItems is the error for a list that is null: some servers send it past the
// last page.
type nullItems struct{ error }

func jsonItems(body []byte, path string) ([]declItem, error) {
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))))
	dec.UseNumber() // keeps large numeric ids exact
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf(i18n.L("sources.decl.decodeJson"), err)
	}
	node := root
	if p := strings.TrimSpace(path); p != "" {
		vals := jsonPath(root, strings.Split(p, "."))
		if len(vals) != 1 {
			return nil, i18n.Errorf("sources.decl.itemsPathMissing", p)
		}
		node = vals[0]
	}
	if node == nil {
		return nil, nullItems{i18n.Errorf("sources.decl.itemsPathNotArray", path)}
	}
	arr, ok := node.([]any)
	if !ok {
		return nil, i18n.Errorf("sources.decl.itemsPathNotArray", path)
	}
	out := make([]declItem, 0, len(arr))
	for _, e := range arr {
		if _, ok := e.(map[string]any); ok {
			out = append(out, jsonItem{e})
		}
	}
	return out, nil
}

// jsonPath follows dot segments. A numeric segment indexes an array; any
// other segment applied to an array maps over its elements.
func jsonPath(v any, segs []string) []any {
	if len(segs) == 0 {
		return []any{v}
	}
	switch t := v.(type) {
	case map[string]any:
		if next, ok := t[segs[0]]; ok {
			return jsonPath(next, segs[1:])
		}
	case []any:
		if i, err := strconv.Atoi(segs[0]); err == nil {
			if i >= 0 && i < len(t) {
				return jsonPath(t[i], segs[1:])
			}
			return nil
		}
		var out []any
		for _, e := range t {
			out = append(out, jsonPath(e, segs)...)
		}
		return out
	}
	return nil
}

// scalarText flattens scalars and arrays of scalars into a list of strings.
func scalarText(v any, out *[]string) {
	switch t := v.(type) {
	case string:
		*out = append(*out, t)
	case json.Number:
		*out = append(*out, t.String())
	case bool:
		*out = append(*out, strconv.FormatBool(t))
	case []any:
		for _, e := range t {
			scalarText(e, out)
		}
	}
}

func (j jsonItem) text(p Paths) string {
	var parts []string
	for _, path := range p {
		var vals []string
		for _, v := range jsonPath(j.v, strings.Split(strings.TrimSpace(path), ".")) {
			scalarText(v, &vals)
		}
		parts = append(parts, strings.Join(vals, ", "))
	}
	return joinNonEmpty(", ", parts...)
}

// ---- rss / atom ----

type xmlNode struct {
	name  string
	attrs map[string]string
	text  strings.Builder
	kids  []*xmlNode
}

type rssItem struct{ n *xmlNode }

// reBadCharRef: a reference to a control character that XML forbids.
var reBadCharRef = regexp.MustCompile(`&#(?:0*(?:[0-8]|1[124-9]|2\d|3[01])|[xX]0*(?:[0-8bBcCeEfF]|1[0-9a-fA-F]));`)

// xmlChars takes out the control characters XML forbids (a line pasted from Word):
// one of them would cost the whole feed.
func xmlChars(body []byte) []byte {
	if bytes.IndexByte(body, 0) >= 0 {
		return body // UTF-16
	}
	out := bytes.Clone(body) // byte by byte: the feed may be in another encoding
	for i, c := range out {
		if c < 0x20 && c != '\t' && c != '\n' && c != '\r' && c != 0x1b { // ESC switches the letters of ISO-2022-JP
			out[i] = ' '
		}
	}
	return reBadCharRef.ReplaceAll(out, []byte(" "))
}

// rssItems parses RSS 2.0 (<item>) and Atom (<entry>) into items.
func rssItems(body []byte) ([]declItem, error) {
	body = xmlChars(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false
	dec.CharsetReader = charset.NewReaderLabel
	if t := bytes.TrimSpace(body); len(t) == 0 || t[0] != '<' {
		return nil, i18n.Errorf("sources.decl.notXml")
	}
	var stack []*xmlNode
	var markup *xmlNode // the open element of type "xhtml": its children are its text
	var items []declItem
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf(i18n.L("sources.decl.decodeXml"), err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xmlNode{name: t.Name.Local, attrs: map[string]string{}}
			for _, at := range t.Attr {
				n.attrs[at.Name.Local] = at.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, n)
			} else if strings.EqualFold(n.name, "html") {
				return nil, i18n.Errorf("sources.decl.notXml") // an error or maintenance page
			}
			stack = append(stack, n)
			if markup != nil {
				markup.text.WriteString(openTag(n))
			} else if n.attrs["type"] == "xhtml" {
				markup = n
			}
		case xml.CharData:
			if markup != nil {
				markup.text.WriteString(html.EscapeString(string(t)))
			} else if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if n == markup {
				markup = nil
				if n.name == "title" {
					t := html.UnescapeString(reAnyTag.ReplaceAllString(n.text.String(), " "))
					n.text.Reset()
					n.text.WriteString(strings.Join(strings.Fields(t), " "))
				}
			} else if markup != nil {
				markup.text.WriteString("</" + n.name + ">")
			}
			if (n.name == "item" || n.name == "entry") && !insideItem(stack) {
				items = append(items, rssItem{n})
			}
		}
	}
	return items, nil
}

var reAnyTag = regexp.MustCompile(`<[^>]*>`)

func openTag(n *xmlNode) string {
	if h := n.attrs["href"]; h != "" {
		return "<" + n.name + ` href="` + html.EscapeString(h) + `">`
	}
	return "<" + n.name + ">"
}

func insideItem(stack []*xmlNode) bool {
	for _, n := range stack {
		if n.name == "item" || n.name == "entry" {
			return true
		}
	}
	return false
}

// text reads child elements by name: "title", "category" (all matches
// joined), "a.b" for nesting, "link@href" for an attribute. A prefix such as
// "content:encoded" is ignored. An Atom <link href="..."/> without text
// yields its href.
func (r rssItem) text(p Paths) string {
	var parts []string
	for _, path := range p {
		parts = append(parts, strings.Join(r.values(path), ", "))
	}
	return joinNonEmpty(", ", parts...)
}

func (r rssItem) values(path string) []string {
	segs := strings.Split(strings.TrimSpace(path), ".")
	attr := ""
	if last := len(segs) - 1; last >= 0 {
		if i := strings.Index(segs[last], "@"); i >= 0 {
			attr = segs[last][i+1:]
			segs[last] = segs[last][:i]
		}
	}
	for i, s := range segs {
		if j := strings.LastIndex(s, ":"); j >= 0 {
			segs[i] = s[j+1:]
		}
	}
	nodes := []*xmlNode{r.n}
	for _, s := range segs {
		var next []*xmlNode
		for _, n := range nodes {
			for _, k := range n.kids {
				if k.name == s {
					next = append(next, k)
				}
			}
		}
		nodes = next
	}
	var vals []string
	for _, n := range nodes {
		switch {
		case attr != "":
			vals = append(vals, n.attrs[attr])
		case strings.TrimSpace(n.text.String()) != "":
			vals = append(vals, strings.TrimSpace(n.text.String()))
		case n.attrs["href"] != "" && (n.attrs["rel"] == "" || n.attrs["rel"] == "alternate"):
			vals = append(vals, n.attrs["href"])
		}
	}
	return vals
}
