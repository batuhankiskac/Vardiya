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
	{regexp.MustCompile(`\b(registration fee|training fee|application fee|processing fee|admin fee|security deposit|starter kit|pay for (your )?(own )?training|pay a (small )?fee|upfront (payment|fee|cost)|investment required|western union|moneygram|send us money|buy (your own )?(equipment|laptop|kit))\b`), "quality.sus.upfront"},
	// The words alone are a trade or a perk ("a holiday gift card").
	{regexp.MustCompile(`\b(send|sending|buy|buying|purchase|pay|paid|payment|forward|deposit)\b[^.!?\n]{0,60}\b(bitcoin|gift cards?|wire transfer)\b|\b(bitcoin|gift cards?|wire transfer)\b[^.!?\n]{0,60}\b(send|forward|codes)\b`), "quality.sus.upfront"},
	{regexp.MustCompile(`\b(evden (para|gelir) kazan\w*|pasif gelir|gunluk \d+ ?(tl|dolar|usd).{0,20}kazan\w*|hemen zengin|ag pazarlama|piramit (sistem|satis)\w*|network marketing|multi.?level marketing|\bmlm\b|earn \$?\d+.{0,25}(per|a|each) (day|hour|week).{0,30}(home|online)|work from home and earn|get rich|no experience (needed|required).{0,40}(earn|\$))\b`), "quality.sus.getRich"},
}

const statePays = `\b(iskur|devlet|bakanlik|belediye|universite|vakif)\w* tarafindan( \S+){0,2} (karsilanan|odenen)\b`

// A fee that is mentioned but not asked for: the employer pays it, or the
// posting says that there is none. Each pattern is tied to the fee itself.
var (
	feeEmployer = regexp.MustCompile(`^[^,;]*?(ucreti|bedeli|masrafi) (destegi|yardimi|katkisi)|\b(sirketimiz|firmamiz|kurumumuz|isveren|sirket|firma|kurum|sirketimizce|firmamizca|tarafimizca|tarafimizdan)\b[^,;]{0,40}\b(karsila|oden|odiyor|oder)|\b(covered|paid|reimbursed|sponsored) by (the |our )?(company|employer|us)\b|\b(iskur|devlet|bakanlik|belediye|universite|vakif)\w* tarafindan( \S+){0,2} (karsilan|oden)(ir|iyor|mis|ecek|acak|mekte|makta)`)
	// duty, matched from the money word on: handling it is the work.
	duty = regexp.MustCompile(`^(para yatirma\W+(ve |veya )?(para )?cekme|para yatirma (islemleri|talepleri)|depozito\w*( (ve|veya) \w+)? (islem|takib|iade(si|ler)|tahsil))`)
	// dutyBefore, matched on the words before it: the second half of such a duty,
	// money of the employer's customers, a budget, or the pay that is transferred.
	dutyBefore = regexp.MustCompile(`para cekme\W+(ve |veya )?$|\b(musteriler\w*|kiraci\w*|tedarikci\w*|customers|clients|users|tenants|residents)\b|\b(budget|allowance|stipend) (to|for)\s+$`)
	payPaid    = regexp.MustCompile(`\b(maas|prim|hakedis)\w*\b|^\s*((stajyer|personel|calisan)\s+)?ucret(ler|iniz)`)
	// feeState: "eğitim ücreti devlet tarafından karşılanan", and the same words
	// right before the fee; elsewhere they are about another payment.
	feeState       = regexp.MustCompile(statePays)
	feeStateBefore = regexp.MustCompile(statePays + `\s+(\S+\s+)?$`)
	feeDenied      = regexp.MustCompile(`\b((talep|kabul) (edilmez|edilmemekte\w*|edilmeyecek\w*|etmez|etmeyiz|etmiyoruz|etmemekte\w*)|istenmez|istenmemekte\w*|istemez|istemeyiz|istemiyoruz|alinmaz|alinmamakta\w*|almiyoruz|almayiz|yoktur|yok|gerekmez|gerekmemekte\w*|(gerekli|zorunlu)\w* degil\w*|(is|are) (not|never) (required|charged|asked|needed|requested))\b`)
	feeNegated     = regexp.MustCompile(`\b(never|not|no|without|don't|won't|doesn't)\b[^,;]{0,45}$`)
)

var (
	// feeRefused: "we never ask for ..." covers the whole list after it.
	feeRefused = regexp.MustCompile(`\b(never|not|don't|won't|doesn't)( ever)? (ask|charge|request|demand|collect)\b`)
	feeBut     = regexp.MustCompile(`\b(but|only|just|except)\b`)
	// feeVerb: the clause has said what happens with the fee.
	feeVerb = regexp.MustCompile(`\b(alinir|alinacak\w*|alinmaktadir|gerekli\w*|gerekir|gerekmektedir|odenecek\w*|talep edilir|istenir|zorunlu\w*|required)\b`)
	// feePaid ends the clause before another fee when the candidate is who pays.
	feeCandidate = regexp.MustCompile(`\baday\w*|\b(sizin|tarafinizdan|tarafinizca)\b`)
	feePaid      = regexp.MustCompile(`\bodenir\b`)
	feeNext      = regexp.MustCompile(`^,\s*(\S+\s+){0,3}(ucret|bedel|masraf|depozito|teminat)`)
	// feeNextDenied: the denial belongs to the next fee ("..., eğitim ücreti alınmaz").
	feeNextDenied = regexp.MustCompile(`^,[^.!?,;\n]*\b(alinmaz|alinmamakta\w*|yoktur|yok|talep edilmez|istenmez|gerekmez)\b`)
	// feeOther: someone other than the candidate pays, or the candidate gets it.
	feeOther = regexp.MustCompile(`\b(calisan(a|lara)|personele|kursiyer(e|lere)|aday(a|lara)|(iskur|devlet|bakanlik|belediye|universite|vakif)\w* tarafindan)\b`)
	// feeToThem: the company is who gets the money.
	feeToThem = regexp.MustCompile(`hesab(i|ina|imiza)\b|\b(odenmeli|odemeli|odemeniz|odenmesi)`)
	// feeList starts the next item of a list of fees, or its verb.
	feeList = regexp.MustCompile(`^,\s*((\S+\s+){0,3}(ucret|bedel|masraf|depozito|odeme|teminat)|(sirket|firma|kurum|isveren|tarafi))`)
)

// asks reports whether text matches re in a clause that really asks for it.
func asks(re *regexp.Regexp, text string) bool {
	for _, loc := range re.FindAllStringIndex(text, -1) {
		start := strings.LastIndexAny(text[:loc[0]], ".!?\n") + 1
		end := loc[1]
		for {
			i := strings.IndexAny(text[end:], ".!?,;\n")
			if i < 0 {
				end = len(text)
				break
			}
			end += i
			// "kayıt ücreti, eğitim ücreti talep edilmez" is one clause; "kayıt
			// ücreti 500 TL, eğitim ücreti yok" is not.
			if !feeList.MatchString(text[end:]) || strings.ContainsAny(text[loc[0]:end], "0123456789") || feeVerb.MatchString(text[loc[0]:end]) ||
				feePaid.MatchString(text[loc[0]:end]) && feeNext.MatchString(text[end:]) &&
					(feeCandidate.MatchString(text[loc[0]:end]) || feeNextDenied.MatchString(text[end:]) && !feeOther.MatchString(text[loc[0]:end])) {
				break
			}
			end++
		}
		before, clause := text[start:loc[0]], text[loc[0]:end]
		own := before[strings.LastIndexAny(before, ",;")+1:]
		refused := false
		if m := feeRefused.FindAllStringIndex(before, -1); m != nil {
			refused = !feeBut.MatchString(before[m[len(m)-1][1]:])
		}
		employer := !feeToThem.MatchString(own+clause) && (feeEmployer.MatchString(clause) || feeEmployer.MatchString(before+clause) ||
			feeState.MatchString(clause) || feeStateBefore.MatchString(before))
		if duty.MatchString(text[loc[0]:]) || dutyBefore.MatchString(own) || strings.Contains(text[loc[0]:loc[1]], "yatiril") && payPaid.MatchString(own) {
			continue
		}
		if !employer && !feeDenied.MatchString(clause) && !feeNegated.MatchString(before) && !refused {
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
