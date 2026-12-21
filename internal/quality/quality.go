// Package quality computes job quality flags: stale, likely duplicate,
// suspicious and missing apply link. It is pure Go (no store, no network) so
// the rules are unit-testable; the store persists the result in job_flags.
//
// The flags are hints, never verdicts: they show a badge with an explanation
// and the user decides. Detail strings are Turkish because they are shown
// verbatim in the UI.
package quality

import (
	"regexp"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Flag codes (stored in job_flags.code, matched by the UI).
const (
	CodeStale      = "stale"
	CodeDuplicate  = "duplicate"
	CodeSuspicious = "suspicious"
	CodeNoLink     = "no_apply_link"
)

// StaleAfter is the posting age after which a job is flagged.
const StaleAfter = 60 * 24 * time.Hour

// notSeenGrace separates "seen in the last successful fetch" from clock
// skew between the fetch start and the recorded success time.
const notSeenGrace = 15 * time.Minute

// Flag is one finding about a job. Ref is the duplicate group id (lowest
// job id of the group) for CodeDuplicate, 0 otherwise.
type Flag = model.JobFlag

// Job is the subset of a job the rules look at.
type Job struct {
	ID          int64
	Source      string
	Title       string
	Company     string
	CompanySlug string
	City        string
	URL         string
	ApplyURL    string
	Description string // plain text
	PostedAt    string // model.TimeFormat or ""
	LastSeenAt  string
	Closed      bool
	// CompanyLastSuccess is the time of the last successful fetch of the
	// job's board ("" for jobs that have no board: manual, e-mail).
	CompanyLastSuccess string
}

// Assess returns the per-job flags (stale, suspicious, no link). Duplicate
// flags need the whole pool: see FindDuplicates.
func Assess(j Job, now time.Time) []Flag {
	var out []Flag
	if f, ok := stale(j, now); ok {
		out = append(out, f)
	}
	if f, ok := suspicious(j); ok {
		out = append(out, f)
	}
	if !hasHTTP(j.URL) && !hasHTTP(j.ApplyURL) {
		out = append(out, Flag{Code: CodeNoLink, Detail: i18n.L("quality.noLink")})
	}
	return out
}

func hasHTTP(u string) bool {
	u = strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

func stale(j Job, now time.Time) (Flag, bool) {
	if p := model.ParseTime(j.PostedAt); !p.IsZero() && now.Sub(p) > StaleAfter {
		days := int(now.Sub(p).Hours() / 24)
		return Flag{Code: CodeStale, Detail: i18n.L("quality.stale.age", days)}, true
	}
	if !j.Closed && j.CompanyLastSuccess != "" {
		seen, ok := model.ParseTime(j.LastSeenAt), model.ParseTime(j.CompanyLastSuccess)
		if !seen.IsZero() && !ok.IsZero() && seen.Add(notSeenGrace).Before(ok) {
			return Flag{Code: CodeStale, Detail: i18n.L("quality.stale.unseen")}, true
		}
	}
	return Flag{}, false
}

type rule struct {
	re     *regexp.Regexp
	reason string // i18n key "quality.sus.*"
}

// suspiciousRules run on folded text (textnorm.Fold: ASCII, lower case), so
// patterns are ASCII ("ucret", "egitim").
var suspiciousRules = []rule{
	{regexp.MustCompile(`\b(ucret karsiligi egitim|ucretli egitim (alman|almaniz|sart)|egitim (ucreti|bedeli|masrafi)( ve)? (oden|odeme|yatir)\w*|egitim ucreti|egitim bedeli)\b`), "quality.sus.paidTraining"},
	{regexp.MustCompile(`\b(kayit (ucreti|bedeli|masrafi)|basvuru (ucreti|bedeli)|dosya masrafi|depozito|on odeme|teminat (yatir|bedeli|ucreti)|kargo ucreti sizden)\b`), "quality.sus.prepay"},
	{regexp.MustCompile(`\b(para yatir\w*|odeme yapmaniz|banka hesabina yatir\w*|iban.{0,40}yatir\w*|kit satin al\w*|baslangic paketi (satin|al)\w*)\b`), "quality.sus.deposit"},
	{regexp.MustCompile(`\b(registration fee|training fee|application fee|processing fee|admin fee|security deposit|starter kit|pay for (your )?(own )?training|pay a (small )?fee|upfront (payment|fee|cost)|investment required|western union|moneygram|wire transfer|gift cards?|bitcoin|send us money|buy (your own )?(equipment|laptop|kit))\b`), "quality.sus.upfront"},
	{regexp.MustCompile(`\b(evden (para|gelir) kazan\w*|pasif gelir|gunluk \d+ ?(tl|dolar|usd).{0,20}kazan\w*|hemen zengin|ag pazarlama|piramit|network marketing|multi.?level marketing|\bmlm\b|earn \$?\d+.{0,25}(per|a|each) (day|hour|week).{0,30}(home|online)|work from home and earn|get rich|no experience (needed|required).{0,40}(earn|\$))\b`), "quality.sus.getRich"},
}

// benignFee matches a sentence that says the employer pays, or that no money is
// asked for: benefits and fraud warnings, not a request.
var benignFee = regexp.MustCompile(`(sirket|firma|tarafimiz|isveren|kurum|biz)\w*.{0,40}(karsila|oden)\w*|(ucreti|bedeli|masrafi) (destegi|yardimi|katkisi)|(talep|kabul) (edilme|etme)\w*|iste(n)?me(z|mekte|yiz)\w*|alin?ma(z|mak)\w*|\b(never|not|don't|won't|doesn't) (ever )?(ask|charge|require|request|collect|demand)\b|\bno (registration|training|application|processing|admin) fees?\b`)

// asks reports whether a sentence of text matches re without being benign.
func asks(re *regexp.Regexp, text string) bool {
	for _, loc := range re.FindAllStringIndex(text, -1) {
		start := strings.LastIndexAny(text[:loc[0]], ".!?\n") + 1
		end := len(text)
		if i := strings.IndexAny(text[loc[1]:], ".!?\n"); i >= 0 {
			end = loc[1] + i
		}
		if !benignFee.MatchString(text[start:end]) {
			return true
		}
	}
	return false
}

var freeMail = regexp.MustCompile(`[a-z0-9._%+\-]+@(gmail|googlemail|hotmail|outlook|live|yahoo|yandex|icloud|me|proton|protonmail|mynet|ymail|msn)\.[a-z.]{2,}`)

func suspicious(j Job) (Flag, bool) {
	var reasons []string
	if strings.TrimSpace(j.Company) == "" {
		reasons = append(reasons, i18n.L("quality.sus.noCompany"))
	}
	text := textnorm.Fold(j.Title + "\n" + j.Description)
	for _, r := range suspiciousRules {
		if asks(r.re, text) {
			reasons = append(reasons, i18n.L(r.reason))
		}
	}
	if m := freeMail.FindString(text); m != "" && (j.ApplyURL == "" || j.ApplyURL == j.URL) {
		reasons = append(reasons, i18n.L("quality.sus.personalMail", m))
	}
	if len(reasons) == 0 {
		return Flag{}, false
	}
	return Flag{Code: CodeSuspicious, Detail: i18n.L("quality.sus.prefix", strings.Join(reasons, "; "))}, true
}
