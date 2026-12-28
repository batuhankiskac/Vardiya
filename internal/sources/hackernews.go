package sources

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// HackerNews turns the newest monthly "Ask HN: Who is hiring?" thread into
// jobs: one search request finds the thread, one items request returns the
// whole comment tree (Algolia HN API, no auth). Each top-level comment whose
// first line looks like "Company | Role | Location | ..." becomes one job
// whose URL is the comment on news.ycombinator.com.
//
// The parsing is heuristic: comments without "|" separators are skipped
// rather than guessed. Only the latest thread is read; older threads expire
// through the collector's stale-posting rule.
type HackerNews struct {
	BaseURL string
}

func (h *HackerNews) ATS() model.ATS { return model.ATSHackerNews }

type hnSearch struct {
	Hits []struct {
		ObjectID  string `json:"objectID"`
		Title     string `json:"title"`
		CreatedAt string `json:"created_at"`
	} `json:"hits"`
}

type hnItem struct {
	ID        int64    `json:"id"`
	Author    string   `json:"author"`
	Text      string   `json:"text"`
	CreatedAt string   `json:"created_at"`
	Children  []hnItem `json:"children"`
}

func (h *HackerNews) Fetch(ctx context.Context, c Doer, req Request) (Result, error) {
	q := url.Values{"query": {`"Who is hiring"`}, "tags": {"story,author_whoishiring"}, "hitsPerPage": {"10"}}
	var hits hnSearch
	if _, _, _, err := getJSON(ctx, c, "GET", h.BaseURL+"/api/v1/search_by_date?"+q.Encode(), nil, nil, &hits); err != nil {
		return Result{}, err
	}
	threadID := ""
	for _, hit := range hits.Hits { // newest first
		if strings.HasPrefix(strings.ToLower(hit.Title), "ask hn: who is hiring") {
			threadID = hit.ObjectID
			break
		}
	}
	if threadID == "" {
		return Result{}, fmt.Errorf("no \"Who is hiring\" thread found")
	}
	var thread hnItem
	if _, _, _, err := getJSON(ctx, c, "GET", h.BaseURL+"/api/v1/items/"+threadID, nil, nil, &thread); err != nil {
		return Result{}, err
	}
	var res Result
	for _, cm := range thread.Children {
		if j, ok := ParseHNComment(cm); ok {
			res.Jobs = append(res.Jobs, j)
		}
	}
	return res, nil
}

var (
	reHNRole = regexp.MustCompile(`\b(engineer|engineers|developer|developers|programmer|intern|internship|interns|scientist|researcher|designer|manager|architect|devops|sre|analyst|lead|director|founder|cto|swe|full[- ]?stack|front[- ]?end|back[- ]?end|staff|principal|head of|qa|sdet|administrator)\b`)
	reHNLink = regexp.MustCompile(`\(?\s*https?://[^\s)]+\s*\)?`)
	// reHNDays: some days at home are hybrid work, "remote" alone is an offer.
	reHNDays     = regexp.MustCompile(`\b\d(?:\s*-\s*\d)? days?(?: (?:a|per|each) week)?(?: of)? remote\b|\bremote \d(?:\s*-\s*\d)? days?\b`)
	reHNRemote   = regexp.MustCompile(`\bremote\b`)
	reHNOnsite   = regexp.MustCompile(`\bon[- ]?site\b`)
	reHNHybrid   = regexp.MustCompile(`\bhybrid\b`)
	reHNNoIntern = regexp.MustCompile(`\b(no|not|cannot|can't|don't|aren't|unable)\b([^.!?;|,]{0,40}?)\b(interns?|internships?)\b( welcome)?`)
	// reHNOther: the negation before it is about something else.
	reHNOther    = regexp.MustCompile(`\b(but|remote|wait|only|just|needed|requires?|degree)\b`)
	reHNPart     = regexp.MustCompile(`:| [-–—] `)
	reHNIntern   = regexp.MustCompile(`\b(intern|interns|internship|internships|summer analyst|co-op)\b`)
	reHNTags     = regexp.MustCompile(`(?s)<[^>]*>`)
	reHNParaSplt = regexp.MustCompile(`(?i)<p>`)
	reHNJobWord  = regexp.MustCompile(`(?i)\b(full[- ]?time|part[- ]?time|contract|visa|salary)\b`)
)

var (
	// reHNSide is what stands beside a role in its part: type of work, workplace.
	reHNSide = regexp.MustCompile(`\b(?:full[- ]?time|part[- ]?time|contract(?:or)?|remote|hybrid|on[- ]?site|visa)\b|\([^)]*\)`)
	// reHNJob: a role outside technology, as the end of a short piece ("Senior
	// Account Executive"). A sentence about the product is none.
	reHNJob   = regexp.MustCompile(`^(?:[\w&/'’.+-]+ ){0,4}(?:specialist|executive|nurse|writer|bookkeeper|recruiter|accountant|assistant|associate|coordinator|representative|consultant|technician|teacher|marketer|editor|operator|officer|advis[eo]r|buyer|clerk|cook|chef|driver|lawyer|counsel|attorney|paralegal|physician|doctor|therapist|pharmacist|mechanic|electrician|planner|producer|strategist|instructor|trainer|supervisor|receptionist|salesperson|controller|sdr|bdr|csm|cfo|coo|cmo|vp|president|generalist|evangelist|advocate|copywriter|translator|economist|biologist|chemist|geologist|machinist|welder|assembler)s?$`)
	reHNProse = regexp.MustCompile(`\b(?:for|that|the|your|our|we|with|by|is|are)\b`)
	// reHNNoTitle: pay, funding stage or web address.
	reHNAmount = regexp.MustCompile(`^(?:up to )?(?:[$£€]\s?\d|\d[\d.,]*k\b)`)
	// reHNPay are the words of pay written in another way ("120-150k EUR").
	reHNPay       = regexp.MustCompile(`[$£€]\s?\d[\d.,]*\s?[km]?\b|\b\d[\d.,]*k?\b|\b(?:usd|eur|gbp|cad|aud|chf|base|equity|ote|salary|per|year|yr|annum|and|up to)\b`)
	reHNPayNumber = regexp.MustCompile(`\d\dk?\b`)
	reHNLetters   = regexp.MustCompile(`[a-z]`)
	reHNProduct   = regexp.MustCompile(`\b(?:ai|open[- ]source|apps?|cod(?:e|ing))\b.*\b(?:assistant|editor|writer|operator|producer|planner|trainer|instructor|controller|assembler|translator|advocate)s?$`) // software, no person
	reHNNoTitle   = regexp.MustCompile(`^(?:pre-?)?seed\b|^series [a-h]\b|^(?:yc|y combinator)\b|^bootstrapped$|^(?:www\.)?[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}(?:/\S*)?$`)
)

// noHNTitle: pay, a funding stage or a web address.
func noHNTitle(folded string) bool {
	return reHNAmount.MatchString(folded) || reHNPayNumber.MatchString(folded) && !reHNLetters.MatchString(reHNPay.ReplaceAllString(folded, " ")) ||
		reHNNoTitle.MatchString(folded) && !strings.HasSuffix(folded, ".js") && !strings.HasSuffix(folded, ".net")
}

// isHNJob reports whether a part names a role outside technology, maybe with its
// place or type of work.
func isHNJob(folded string) bool {
	for _, p := range strings.FieldsFunc(reHNSide.ReplaceAllString(folded, " "), func(r rune) bool { return r == ',' || r == ';' }) {
		if p = strings.Join(strings.Fields(p), " "); reHNJob.MatchString(p) && !reHNProse.MatchString(p) && !reHNProduct.MatchString(p) {
			return true
		}
	}
	return false
}

// dropNoInterns removes "we do not hire interns" from folded text.
func dropNoInterns(s string) string {
	return reHNNoIntern.ReplaceAllStringFunc(s, func(m string) string {
		if cut := reHNPart.FindAllStringIndex(m, -1); cut != nil {
			i := cut[len(cut)-1][1] // "no recruiters - no interns"
			return m[:i] + dropNoInterns(m[i:])
		}
		if reHNOther.MatchString(m) || strings.HasSuffix(m, " welcome") {
			return m
		}
		return " "
	})
}

// ParseHNComment extracts a job from one top-level comment of a hiring
// thread. It returns false for comments that do not follow the
// "Company | Role | Location | ..." convention.
func ParseHNComment(cm hnItem) (RawJob, bool) {
	if cm.ID == 0 || strings.TrimSpace(cm.Text) == "" {
		return RawJob{}, false
	}
	head := reHNParaSplt.Split(cm.Text, 2)[0]
	line := strings.TrimSpace(html.UnescapeString(reHNTags.ReplaceAllString(head, " ")))
	line = strings.Join(strings.Fields(line), " ")
	parts := strings.Split(strings.ReplaceAll(line, "｜", "|"), "|")
	if len(parts) < 2 {
		return RawJob{}, false
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	company := strings.TrimSpace(reHNLink.ReplaceAllString(parts[0], " "))
	if company == "" {
		company = parts[0]
	}
	if company == "" || len(company) > 80 {
		return RawJob{}, false
	}
	rest := parts[1:]
	foldedLine := textnorm.Fold(line)

	var roles, places, others []string
	for _, p := range rest {
		fp := textnorm.Fold(p)
		switch {
		case len(p) <= 120 && isHNJob(fp):
			roles = append(roles, p)
		case p == "" || strings.HasPrefix(fp, "http") || reHNJobWord.MatchString(p) && !reHNRole.MatchString(fp):
		case reHNRole.MatchString(fp) && len(p) <= 120:
			roles = append(roles, p)
		case reHNRemote.MatchString(fp) || reHNOnsite.MatchString(fp) || reHNHybrid.MatchString(fp) || looksLikePlace(p):
			places = append(places, p)
		case len(p) <= 80 && !reHNJobWord.MatchString(p) && !noHNTitle(fp):
			others = append(others, p)
		}
	}
	title := strings.Join(roles, " / ")
	if title == "" {
		// No recognisable role part: the first unclassified part is usually
		// the product or the role; keep it so the job is still findable.
		title = "Open roles"
		if len(others) > 0 {
			title = others[0]
		}
	}
	if r := []rune(title); len(r) > 160 {
		title = strings.TrimSpace(string(r[:160])) + "…"
	}
	plain := strings.Join(strings.Fields(html.UnescapeString(reHNTags.ReplaceAllString(cm.Text, " "))), " ")
	rj := RawJob{
		SourceID:        strconv.FormatInt(cm.ID, 10),
		URL:             "https://news.ycombinator.com/item?id=" + strconv.FormatInt(cm.ID, 10),
		Title:           title,
		Company:         company,
		LocationText:    strings.Join(places, " · "),
		FilterText:      firstRunes(plain, 600),
		DescriptionHTML: cm.Text,
		PostedAt:        timeFrom(cm.CreatedAt),
	}
	switch {
	case reHNRemote.MatchString(reHNDays.ReplaceAllString(textnorm.StripNotRemote(foldedLine), " ")):
		rj.RemoteHint = model.RemoteRemote
	case reHNHybrid.MatchString(foldedLine) || reHNDays.MatchString(foldedLine):
		rj.RemoteHint = model.RemoteHybrid
	case reHNOnsite.MatchString(foldedLine):
		rj.RemoteHint = model.RemoteOnsite
	}
	if reHNIntern.MatchString(dropNoInterns(textnorm.Fold(firstRunes(plain, 500)))) {
		rj.EmploymentHint = model.EmploymentInternship
	}
	return rj, true
}

// rePlace recognises the countries, regions and cities that dominate hiring
// threads; a part matching none of them stays out of LocationText.
var rePlace = regexp.MustCompile(`\b(usa|uk|canada|germany|france|spain|italy|netherlands|europe|emea|turkey|istanbul|` +
	`london|berlin|paris|amsterdam|new york|nyc|sf|san francisco|seattle|boston|austin|toronto|vancouver|worldwide|global|` +
	`india|australia|singapore|israel|ireland|portugal|poland|switzerland|sweden|denmark|norway|finland|japan|brazil|mexico|` +
	`chicago|los angeles|denver|munich|zurich|dublin)\b`)

// reCityState matches "Berkeley, CA" style places (case-sensitive state code).
var reCityState = regexp.MustCompile(`^[A-Z][A-Za-z. ]+, [A-Z]{2}\b`)

// reUSEU: in lower case "us" is a pronoun ("Join us!").
var reUSEU = regexp.MustCompile(`\b(US|EU)\b`)

func looksLikePlace(s string) bool {
	return len(s) <= 80 && (reUSEU.MatchString(s) || rePlace.MatchString(textnorm.Fold(s)) || reCityState.MatchString(s))
}

func firstRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
