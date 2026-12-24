package emailimport

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
)

// Candidate is one job found in an alert e-mail, before the user decides to
// add it. Everything except URL/Site is best effort and may be empty.
type Candidate struct {
	Key      string `json:"key"`    // site:id, unique within a preview
	Site     Site   `json:"site"`   // linkedin | indeed | ...
	Source   string `json:"source"` // jobs.source value, "email:linkedin"
	URL      string `json:"url"`    // canonical job URL
	Title    string `json:"title"`
	Company  string `json:"company"`
	Location string `json:"location"`
	Snippet  string `json:"snippet"`  // e-mail text around the link, the description fallback
	PostedAt string `json:"postedAt"` // e-mail date (upper bound of the posting date)
	Subject  string `json:"subject"`
	From     string `json:"from"`
	// FetchPage tells the UI whether adding will download the job page.
	FetchPage bool `json:"fetchPage"`
	// Exists is filled by the service: the job is already in the pool.
	Exists bool `json:"exists"`
	// Count is how many times the link appeared (alerts repeat jobs).
	Count int `json:"count"`

	weak bool // seen only through an image-only anchor: details are empty
}

// item is one element of the linearized e-mail body: a text run, a link or
// a hard boundary (blank line in plain text).
type item struct {
	kind byte // 't' text, 'l' link, 'b' boundary
	text string
	href string
	rest []string // a link around a whole job card: its lines after the first
}

// Extract returns the deduplicated job candidates of the messages, in the
// order of appearance. Links to unknown sites are ignored.
func Extract(msgs []Message) []Candidate {
	var out []Candidate
	byKey := map[string]int{}
	for _, m := range msgs {
		var found []Candidate
		if m.HTML != "" {
			found = fromItems(m, htmlItems(m.HTML), false)
		}
		if len(found) == 0 && m.Text != "" {
			found = fromItems(m, textItems(m.Text), true)
		}
		for _, c := range found {
			if i, ok := byKey[c.Key]; ok {
				out[i] = merge(out[i], c)
				continue
			}
			byKey[c.Key] = len(out)
			out = append(out, c)
		}
	}
	return out
}

// merge keeps the richer of two sightings of the same job.
func merge(a, b Candidate) Candidate {
	a.Count += b.Count
	if a.weak && !b.weak {
		b.Count = a.Count
		return b
	}
	if a.Title == "" {
		a.Title = b.Title
	}
	if a.Company == "" {
		a.Company = b.Company
	}
	if a.Location == "" {
		a.Location = b.Location
	}
	if len(b.Snippet) > len(a.Snippet) {
		a.Snippet = b.Snippet
	}
	return a
}

var noiseText = regexp.MustCompile(`(?i)^(easy apply|be an early applicant|actively recruiting|actively hiring|new|view job|view jobs|see all jobs|see more jobs|apply now|apply|view all|unsubscribe|promoted|reposted|sponsored|(hızlı |hemen |ilana )?başvur\w*|ilana git|ilanı görüntüle|ilanı gör\w*|detayları gör\w*|tüm ilanlar\w*|yeni|şimdi başvur\w*|daha fazla göster|view details|learn more|save|kaydet|see job|see details|view on \w+|ilanı incele|incele|devamı|read more|\d+ (applicants?|başvuru\w*|connections?|school alumni work here).*|be among the first \d+ applicants|responses managed off linkedin|\d+ (days?|hours?|weeks?|gün|saat|hafta)\w* (ago|önce)|\d+[+]? (new )?jobs?.*)$`)

var genericLinkText = regexp.MustCompile(`(?i)^(view job|view jobs?|apply( now)?|see job|view details|ilana git|ilanı görüntüle|ilanı gör\w*|başvur\w*|detayları gör\w*|incele|ilanı incele|show job|job details|click here|here|buraya tıkla\w*|learn more|see details)[\s:>»→.]*$`)

// reNoWords: a separator between two elements, or the rating of the employer.
var reNoWords = regexp.MustCompile(`^([^\pL\d]+|\d([.,]\d)?( ?/ ?5)?[^\pL\d]*)$`)

func isNoise(s string) bool {
	if reNoWords.MatchString(s) {
		return true
	}
	// (?i) knows no Turkish "İ" and "I": "İlana Git", "HIZLI BAŞVUR".
	return slices.ContainsFunc([]string{s, strings.ToLowerSpecial(unicode.TurkishCase, s)}, func(s string) bool {
		return noiseText.MatchString(s) || genericLinkText.MatchString(s)
	})
}

func clean(s string) string {
	s = html.UnescapeString(s)
	s = strings.NewReplacer("\u00a0", " ", "\u200b", "", "\u200c", "", "\u2009", " ", "\ufeff", "", "\u034f", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

var skipEl = map[string]bool{"script": true, "style": true, "head": true, "title": true, "noscript": true}

// htmlItems flattens an HTML e-mail into text and link items. An anchor
// becomes one link item carrying its visible text; anchors with an image
// only (thumbnails) have empty text and are merged by canonical URL later.
func htmlItems(src string) []item {
	doc, err := xhtml.Parse(strings.NewReader(src))
	if err != nil {
		return nil
	}
	var items []item
	// textOf writes the text of a link, block elements on lines of their own.
	var textOf func(n *xhtml.Node, sb *strings.Builder)
	textOf = func(n *xhtml.Node, sb *strings.Builder) {
		if n.Type == xhtml.TextNode {
			sb.WriteString(n.Data)
			sb.WriteByte(' ')
			return
		}
		if n.Type == xhtml.ElementNode && skipEl[n.Data] {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			textOf(c, sb)
		}
		if n.Type == xhtml.ElementNode && lineEl[n.Data] {
			sb.WriteByte('\n')
		}
	}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		switch n.Type {
		case xhtml.TextNode:
			if t := clean(n.Data); t != "" {
				items = append(items, item{kind: 't', text: t})
			}
			return
		case xhtml.ElementNode:
			if skipEl[n.Data] {
				return
			}
			if n.Data == "a" {
				href := ""
				for _, a := range n.Attr {
					if a.Key == "href" {
						href = strings.TrimSpace(a.Val)
					}
				}
				if href != "" {
					var sb strings.Builder
					textOf(n, &sb)
					lines := cardLines(sb.String())
					items = append(items, item{kind: 'l', text: lines[0], rest: lines[1:], href: href})
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return items
}

var lineEl = map[string]bool{"p": true, "div": true, "br": true, "td": true, "th": true, "li": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}

// reStars is the rating behind an employer's name ("Acme 4.1 ★").
var reStars = regexp.MustCompile(`\s+\d([.,]\d)?\s*★$`)

// reTitleGoesOn: a line break inside a title ("Nurse<br>(m/f/d)", "Nurse -<br>Night Shift").
var reTitleGoesOn = regexp.MustCompile(`^[^\n]*(?:[-–&/]\n|\n\()`)

// reIntro: a greeting or a sentence above the first posting. "Satış Müdür Yrd."
// and "Nurses needed!" are titles.
var reIntro = regexp.MustCompile(`(?i)[:,]$|^(?:hi|hello|dear|good morning|here are|merhaba|selam|günaydın|[iİ]yi günler)\b.*[.!]$|\b(?:you|your|jobs|matches|vacancies|size|sizin)\b.*[.!]$|(?:[iİ]lanlar|yeni ilan).*[.!]$`)

// cardLines returns the text of a link: one line, or title, company, place and
// so on when the link holds a whole job card. A card that starts with the
// employer has the rating next to its name.
func cardLines(s string) []string {
	var all, lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = clean(l); l != "" {
			all = append(all, l)
		}
	}
	if len(all) > 1 && reTitleGoesOn.MatchString(all[0]+"\n"+all[1]) && !reNoWords.MatchString(all[1]) && !isNoise(all[0]) {
		all = append([]string{all[0] + " " + all[1]}, all[2:]...)
	}
	for _, l := range all {
		if !isNoise(l) {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return []string{clean(s)}
	}
	if len(lines) > 1 && lines[0] == all[0] && (reStars.MatchString(all[0]) || reNoWords.MatchString(all[1]) && strings.ContainsAny(all[1], "0123456789★")) {
		lines[0], lines[1] = lines[1], reStars.ReplaceAllString(lines[0], "")
	}
	return lines
}

var reURL = regexp.MustCompile(`https?://[^\s<>"'\]\[)]+`)

// textItems linearizes a plain-text e-mail: one item per line, URLs become
// link items, blank lines become boundaries.
func textItems(src string) []item {
	var items []item
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r", ""), "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "> \t")) // quoted by a reply or a forward
		if line == "" {
			items = append(items, item{kind: 'b'})
			continue
		}
		if locs := reURL.FindAllStringIndex(line, -1); len(locs) > 0 {
			// Text next to the URL ("View job:") carries no data, but Outlook
			// writes a link as "Nurse<https://...>".
			for i, loc := range locs {
				text, ok := strings.CutSuffix(line[:loc[0]], "<")
				text = strings.Trim(clean(text), "* ")
				if i > 0 || !ok || strings.HasSuffix(text, ":") || strings.HasSuffix(text, "]") {
					text = ""
				}
				items = append(items, item{kind: 'l', href: strings.TrimRight(line[loc[0]:loc[1]], ".,;>"), text: text})
			}
			continue
		}
		if strings.Trim(line, "-=_*#~ ") == "" {
			items = append(items, item{kind: 'b'})
			continue
		}
		items = append(items, item{kind: 't', text: clean(line)})
	}
	return items
}

const (
	maxFieldLen   = 160
	maxSnippetLen = 900
	maxBlock      = 6 // lines of one posting in a plain-text e-mail
)

func fromItems(m Message, items []item, plain bool) []Candidate {
	var out []Candidate
	idx := map[string]int{}
	for i, it := range items {
		if it.kind != 'l' {
			continue
		}
		l, ok := Classify(it.href)
		if !ok {
			continue
		}
		c := Candidate{
			Key: string(l.Site) + ":" + l.ID, Site: l.Site, Source: SourceFor(l.Site), URL: l.URL,
			PostedAt: m.DateString(), Subject: m.Subject, From: m.From, FetchPage: l.Site.MayFetchPage(), Count: 1,
		}
		title := it.text
		if plain && title != "" && len(previousTexts(items, i, 1)) > 0 {
			title = "" // the last line of a posting: "To the job<https://...>"
		}
		var around []string
		if title == "" && !plain {
			// Image-only anchor (logo thumbnail): the text anchor of the
			// same job, if any, supplies the details through merge.
			c.weak = true
		} else if title == "" || isNoise(title) || reURL.MatchString(title) {
			title = ""
			// Plain-text layout (and image-only anchors): the lines before
			// the link are title, company and location, nearest last.
			prev := previousTexts(items, i, 3)
			if block := previousTexts(items, i, maxBlock+1); plain && len(block) <= maxBlock {
				// More lines may follow the place ("This company is actively
				// hiring"): the posting starts after the blank line.
				for len(block) > 3 && reIntro.MatchString(block[0]) {
					block = block[1:] // "New jobs for you:", "Hi Sam,"
				}
				prev = block
			}
			switch len(prev) {
			case 0:
			case 1:
				c.Title = prev[0]
			case 2:
				c.Title, c.Company = prev[0], prev[1]
			default:
				c.Title, c.Company, c.Location = prev[0], prev[1], prev[2]
			}
			around = prev
		} else {
			c.Title = title
			next := append(slices.Clone(it.rest), nextTexts(items, i, 4)...)
			next = next[:min(len(next), max(4, len(it.rest)))]
			if len(next) > 0 {
				c.Company = next[0]
			}
			if len(next) > 1 {
				c.Location = next[1]
			}
			around = append([]string{title}, next...)
		}
		c.Company, c.Location = splitCompanyLocation(c.Company, c.Location)
		c.Title, c.Company, c.Location = limit(c.Title), limit(c.Company), limit(c.Location)
		c.Snippet = snippet(around)
		if j, dup := idx[c.Key]; dup {
			out[j] = merge(out[j], c)
			continue
		}
		idx[c.Key] = len(out)
		out = append(out, c)
	}
	return out
}

func limit(s string) string {
	if utf8.RuneCountInString(s) > maxFieldLen {
		r := []rune(s)
		return string(r[:maxFieldLen])
	}
	return s
}

// previousTexts returns up to n meaningful text items before items[i],
// oldest first, stopping at a link or a boundary.
func previousTexts(items []item, i, n int) []string {
	var rev []string
	for j := i - 1; j >= 0 && len(rev) < n; j-- {
		switch items[j].kind {
		case 'l', 'b':
			j = -1
			continue
		}
		if t := items[j].text; !isNoise(t) && utf8.RuneCountInString(t) <= maxFieldLen {
			rev = append(rev, t)
		}
	}
	for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
		rev[l], rev[r] = rev[r], rev[l]
	}
	return rev
}

// nextTexts returns up to n meaningful text items after items[i], stopping
// at the next link (any link: the next job or a footer).
func nextTexts(items []item, i, n int) []string {
	var out []string
	for j := i + 1; j < len(items) && len(out) < n; j++ {
		if items[j].kind == 'l' || items[j].kind == 'b' {
			if items[j].kind == 'l' && items[j].text == "" {
				continue // image-only anchor: layout noise, keep scanning
			}
			break
		}
		if t := items[j].text; !isNoise(t) && utf8.RuneCountInString(t) <= maxFieldLen {
			out = append(out, t)
		}
	}
	return out
}

var (
	reSplitCL = regexp.MustCompile(`\s+(?:·|•|\||-|–|—)\s+`)
	reDot     = regexp.MustCompile(`\s[·•]\s`)
	rePay     = regexp.MustCompile(`[$€£₺]\s?\d|\d\s?(?:[$€£₺]|TL\b|TRY\b|EUR\b|USD\b)`)
)

// splitCompanyLocation handles "Acme · Istanbul" in one text run. location is
// the run after it, which then is a note or the pay.
func splitCompanyLocation(company, location string) (string, string) {
	const seps = " ·•|-–—"
	company, location = strings.Trim(reStars.ReplaceAllString(company, ""), seps), strings.Trim(location, seps)
	if company != "" && (location == "" || reDot.MatchString(company) || rePay.MatchString(location)) {
		if parts := reSplitCL.Split(company, 2); len(parts) == 2 && parts[0] != "" && parts[1] != "" {
			return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		}
	}
	return company, location
}

func snippet(lines []string) string {
	var kept []string
	n := 0
	for _, l := range lines {
		if l == "" {
			continue
		}
		n += len(l)
		if n > maxSnippetLen {
			break
		}
		kept = append(kept, l)
	}
	return strings.Join(kept, "\n")
}

// Description renders the e-mail derived description text of a candidate:
// what the alert said plus a provenance line. It is what gets stored for
// sites whose page must not be fetched.
func (c Candidate) Description() string {
	var sb strings.Builder
	if c.Snippet != "" {
		sb.WriteString(c.Snippet)
		sb.WriteString("\n\n")
	} else {
		sb.WriteString(strings.Join(nonEmpty(c.Title, c.Company, c.Location), "\n"))
		sb.WriteString("\n\n")
	}
	fmt.Fprintf(&sb, "Bu ilan bir iş alarmı e-postasından eklendi")
	if c.Subject != "" {
		fmt.Fprintf(&sb, " (%s)", c.Subject)
	}
	sb.WriteString(". İlanın tam metni için bağlantıyı aç.")
	return sb.String()
}

func nonEmpty(s ...string) []string {
	var out []string
	for _, v := range s {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
