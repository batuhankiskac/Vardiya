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
	"slices"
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
	DeadlineAt  string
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

// maxDeadline: a date further off ("2099-12-31") only says that there is none.
const maxDeadline = 180 * 24 * time.Hour

// StillOpen: the posting names a deadline that has not passed, so its age says nothing.
func StillOpen(deadline string, now time.Time) bool {
	d := model.ParseTime(deadline)
	return !d.IsZero() && !model.DeadlineEnd(d, now.Location()).Before(now) && d.Sub(now) < maxDeadline
}

func stale(j Job, now time.Time) (Flag, bool) {
	if p := model.ParseTime(j.PostedAt); !p.IsZero() && now.Sub(p) > StaleAfter && !StillOpen(j.DeadlineAt, now) {
		days := int(now.Sub(p).Hours() / 24)
		return Flag{Code: CodeStale, Detail: i18n.L("quality.stale.age", days)}, true
	}
	if !j.Closed && j.CompanyLastSuccess != "" {
		seen, ok := model.ParseTime(j.LastSeenAt), model.ParseTime(j.CompanyLastSuccess)
		if !seen.IsZero() && !ok.IsZero() && seen.Add(notSeenGrace).Before(ok) {
			return Flag{Code: CodeStale, Detail: i18n.L("quality.stale.unseen")}, true
		}
	}
	// A source that is removed, off or failing never says that a posting is gone.
	if seen := model.ParseTime(j.LastSeenAt); !j.Closed && j.PostedAt == "" && j.Source != "" && model.ATS(j.Source) != model.ATSManual &&
		!seen.IsZero() && now.Sub(seen) > StaleAfter && !StillOpen(j.DeadlineAt, now) {
		return Flag{Code: CodeStale, Detail: i18n.L("quality.stale.lost", int(now.Sub(seen).Hours()/24))}, true
	}
	return Flag{}, false
}

type rule struct {
	re     *regexp.Regexp
	reason string // i18n key "quality.sus.*"
	// words: a text without any of them cannot match re. The patterns are too
	// large for Go's fast matchers (about 1 ms per posting), a search is not.
	words []string
}

func containsAny(s string, words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(s, w) })
}

// suspiciousRules run on folded text (textnorm.Fold: ASCII, lower case), so
// patterns are ASCII ("ucret", "egitim").
var suspiciousRules = []rule{
	{regexp.MustCompile(`\b(ucret karsiligi egitim|ucretli egitim (alman|almaniz|sart)|egitim (ucreti|bedeli|masrafi)( ve)? (oden|odeme|yatir)\w*|egitim ucreti|egitim bedeli)\b`), "quality.sus.paidTraining",
		[]string{"ucret karsiligi egitim", "ucretli egitim", "egitim ucreti", "egitim bedeli", "egitim masrafi"}},
	{regexp.MustCompile(`\b(kayit (ucreti|bedeli|masrafi)|basvuru (ucreti|bedeli)|dosya masrafi|depozito|on odeme|teminat (yatir|bedeli|ucreti)|kargo ucreti sizden)\b`), "quality.sus.prepay",
		[]string{"kayit ucreti", "kayit bedeli", "kayit masrafi", "basvuru ucreti", "basvuru bedeli", "dosya masrafi", "depozito", "on odeme", "teminat yatir", "teminat bedeli", "teminat ucreti", "kargo ucreti"}},
	{regexp.MustCompile(`\b(para yatir\w*|odeme yapmaniz|banka hesabina yatir\w*|iban.{0,40}yatir\w*|kit satin al\w*|baslangic paketi (satin|al)\w*)\b`), "quality.sus.deposit",
		[]string{"yatir", "odeme yapmaniz", "kit satin al", "baslangic paketi"}},
	{regexp.MustCompile(`\b(registration fee|training fee|application fee|processing fee|admin fee|security deposit|(buy|buying|purchase|pay for|order|(pay|deposit|fee) (\S+ ){0,2}for) (a |the |your |our )?(\S+ )?starter kit|starter kit (fee|cost|deposit|is required|required)|pay for (your )?(own )?training|pay a (small )?fee|upfront (payment|fee|cost)|investment required|send us money|buy (your |your own )(equipment|laptop|kit))\b`), "quality.sus.upfront",
		[]string{"registration fee", "training fee", "application fee", "processing fee", "admin fee", "security deposit", "starter kit", "pay for ", "pay a ", "upfront ", "investment required", "send us money", "buy "}},
	// The words alone are a trade or a perk ("a holiday gift card").
	{regexp.MustCompile(`\b(send|sending|buy|buying|purchase|forward|deposit)\b[^.!?,;\n]{0,60}\b(bitcoin|gift cards?|wire transfer|western union|moneygram)\b|\b(pay|paid|payment)\b[^.!?,;\n]{0,40}\b(by|in|with|via|through|using|as) (an? )?(\S+ )?(bitcoin|gift cards?|wire transfer|western union|moneygram)\b|\b(bitcoin|gift cards?|wire transfer|western union|moneygram)\b[^.!?\n]{0,60}\b(send|forward|codes)\b|\b(western union|moneygram) (ile|uzerinden)\b[^.!?\n]{0,40}\b(gonderin|gondermeniz|yatir\w*|odeyin|odemeniz)\b`), "quality.sus.upfront",
		[]string{"bitcoin", "gift card", "wire transfer", "western union", "moneygram"}},
	// An hourly or yearly wage beside "no experience needed" is an ordinary job.
	{regexp.MustCompile(`\b(evden (para|gelir) kazan\w*|pasif gelir|gunluk (\d[\d.,]* ?(tl|₺|lira|dolar|usd|euro|eur)|[₺$€£] ?\d[\d.,]*).{0,20}kazan(in|iniz|mak|ma\w*|abil\w*|acak\w*|ir\w*)?|(evden( calis\w*)?|telefon(un|unuz)?dan( \w+){0,2}|telefon(un|unuz)?la|telefonuyla|telefonunu(zu)? kullanarak|telefonla evden( \w+)?)[ ,]+gunluk (\d[\d.,]* ?(tl|₺|lira|dolar|usd|euro|eur)|[₺$€£] ?\d[\d.,]*).{0,20}kazan(c|dir)\w*|gunluk (\d[\d.,]* ?(tl|₺|lira|dolar|usd|euro|eur)|[₺$€£] ?\d[\d.,]*).{0,20}kazan(c|dir)\w*[^.!?\n]{0,40}(evden calis\w*|telefon(un|unuz)?dan)|hemen zengin|ag pazarlama|piramit (sistem|satis)\w*|network marketing|multi.?level marketing|\bmlm\b|earn (up to )?[$£€]?\d[\d.,]*.{0,25}(per|a|each) ((day|week) online|(day|hour|week)( at home|.{0,30}from (the comfort of )?(your (own )?)?home|.{0,30}(work|working|jobs?) online))|work from home and earn|no experience (needed|required).{0,40}(earn|\$).{0,30}(\d( daily| weekly| (per|a|each) (day|week)| ?/ ?(day|week))|from home))\b`), "quality.sus.getRich",
		[]string{"evden para", "evden gelir", "pasif gelir", "gunluk ", "hemen zengin", "ag pazarlama", "piramit ", "network marketing", "level marketing", "mlm", "work from home and earn", "no experience ", "earn $", "earn £", "earn €", "earn up to", "earn 0", "earn 1", "earn 2", "earn 3", "earn 4", "earn 5", "earn 6", "earn 7", "earn 8", "earn 9"}},
	{regexp.MustCompile(`\bget rich( ((with|by|in|from|at|this|working|trading|selling|investing|doing|using|through|while|without) |like (me|us|them)\b|and (be|become|retire|quit|live) |(quick|easy|easily|now|today|overnight)\b|(online|fast)( (with|no|from|by|using|in|working|and)\b| ?[,!.;:]|\s*$)|[-–—] )| ?[,!.;:]|\s*$)`), "quality.sus.getRich",
		[]string{"get rich"}},
}

const statePays = `\b(iskur|devlet|bakanlik|belediye|universite|vakif)\w* tarafindan( \S+){0,2} (karsilanan|odenen)\b`

// A fee that is mentioned but not asked for: the employer pays it, or the
// posting says that there is none. Each pattern is tied to the fee itself.
var (
	feeEmployer = regexp.MustCompile(`^[^,;]*?(ucreti|bedeli|masrafi) (destegi|yardimi|katkisi|indirimi?\b)|\b(sirketimiz|firmamiz|kurumumuz|isveren|sirket|firma|kurum|sirketimizce|firmamizca|tarafimizca|tarafimizdan)\b[^,;]{0,40}\b(karsila|oden|odiyor|oder)|\b(firma|sirket|isveren|kurum|tarafimiz)\w*\s+aittir|\b(covered|paid|reimbursed|sponsored) by (the |our )?(company|employer|us|hospital|school|trust)\b|\b(iskur|devlet|bakanlik|belediye|universite|vakif)\w* tarafindan( \S+){0,2} (karsilan|oden)(ir|iyor|mis|ecek|acak|mekte|makta)`)
	// feeWePay, matched up to the name of the fee: "we pay for your ...", "we
	// cover travel, uniform and ...". What else the employer pays says nothing.
	feeWePay = regexp.MustCompile(`\b(we|company|employer)( will|'ll)?( also)? ((covers?|reimburses?)|pays?( for)? (the|your|all|any))( the (full )?costs? of)?( [^\s;,]+(,| and))*( [^\s;,]+){0,4}$`)
	// feeWeCover, matched from the fee on: "the training fee, which we cover".
	feeWeCover = regexp.MustCompile(`\bwe( will|'ll)?( also)? (cover|reimburse)\b`)
	// duty, matched from the money word on: handling it is the work.
	duty = regexp.MustCompile(`^(para yatirma\W+(ve |veya )?(para )?cekme|para yatirma (islemleri|talepleri)|depozito\w*( (ve|veya) \w+)? (islem|takib|iade(si|ler)|tahsil))`)
	// dutyBefore, matched on the words before it: the second half of such a duty,
	// money of the employer's customers, a budget, or the pay that is transferred.
	dutyBefore = regexp.MustCompile(`para cekme\W+(ve |veya )?$|\b(musteriler\w*|kiraci\w*|tedarikci\w*|customers|clients|users|tenants|residents)\b|\b(budget|allowance|stipend) (to|for)\s+$`)
	payPaid    = regexp.MustCompile(`\b(maas|prim|hakedis)\w*\b|^\s*((stajyer|personel|calisan)\s+)?ucret(ler|iniz)|\b(salary|salaries|wages|employees|contractors|we)\b`)
	// dutyAfter: a fee that is entered, followed up or accounted for is the work;
	// so is one that a line of duties tells the employee to collect.
	dutyAfter = regexp.MustCompile(`^([a-z]+\s+){1,5}(taki[bp]\w*|islemlerini|bilgi verm\w*|tahsilat\w*|tahsili|muhasebe\w*|hesaplama\w*)\b`)
	dutyVerb  = regexp.MustCompile(`(^\s*|:\s*|\b(will|to|for|and|include|includes|including) )(collect|explain|review|process|calculat|handl|track|reconcil|manag|record)(e|ing)?\b(\s[^\s:]+){0,4}\s*$`)
	// dutyLine, matched on the rest of the sentence: a line of duties ends in the
	// infinitive of what is done ("ön ödeme koşullarını müzakere etmek"). Paying
	// (dutyPay), an amount, or a fee before one starts, may be asked of the candidate.
	dutyLine = regexp.MustCompile(`\s([a-z]+m[ae]k)\s*$`)
	dutyPay  = regexp.MustCompile(`\d|\b(ode([ynrd]|mek)|yatir|gonder|karsila|birak|havale|satin al(mak|arak|ip)|(ver|yap)(erek|arak|ip)|baslamak)|\bodeme(si|sini)? yapmak\s*$|\b(ucret|bedel|masraf|depozito|teminat|odeme)\w* vermek\s*$`)
	// rePaid: money that goes to the employee, when payPaid stands before or in it.
	rePaid  = regexp.MustCompile(`yatiril|^paid|^send you\b`)
	youWill = regexp.MustCompile(`\byou('ll| will)\b`)
	// feeAsked: the clause speaks to the candidate.
	feeAsked = regexp.MustCompile(`\b(aday\w*|basvur\w*|sizden|sizin|you|your|applicants?|candidates?|we|our)\b|(meniz|maniz)\b|\b(gerekir|gerekiyor|gerekli\w*|gerekmektedir|zorunlu\w*|sart\w*|is|are|required?s?|must)\b`)
	// feeState: "eğitim ücreti devlet tarafından karşılanan", and the same words
	// right before the fee; elsewhere they are about another payment.
	feeState       = regexp.MustCompile(statePays)
	feeStateBefore = regexp.MustCompile(statePays + `\s+(\S+\s+)?$`)
	feeDenied      = regexp.MustCompile(`\b((talep|kabul) (edilmez|edilmemekte\w*|edilmeyecek\w*|etmez|etmeyiz|etmiyoruz|etmemekte\w*)|istenmez|istenmemekte\w*|istemez|istemeyiz|istemiyoruz|alinmaz|alinmamakta\w*|almiyoruz|almayiz|yoktur|yok|gerekmez|gerekmemekte\w*|(gerekli|zorunlu)\w* degil\w*|(is|are) (not|never) (required|charged|asked|needed|requested))\b`)
	feeNegated     = regexp.MustCompile(`\b(never|not|no|without|don't|won't|doesn't)\b[^,;]{0,45}$`)
)

var (
	// notPyramid: "network marketing işi değildir".
	notPyramid = regexp.MustCompile(`^(ag pazarlama|piramit|network marketing|multi.?level marketing|mlm)[^.!?,;\n]{0,40}\bdegil(dir|iz)?\b`)
	notNeeded  = regexp.MustCompile(`\b(deneyim|tecrube|bilgi|sart|gerekli|zorunlu|onemli)`) // "network marketing deneyimi şart değil"
	// richNoun: "get rich, varied experience in patient care".
	richNoun = regexp.MustCompile(`^get rich, ((hands-on|practical|varied|diverse|in-depth|meaningful|relevant|professional|personal|cultural|clinical|experience|training|support|learning|insights?|feedback|content)\b|[a-z-]+ (experience|training|support|learning|insights?|feedback|content|development|environment|exposure)\b)`)
	// homeward, matched behind a lure: "driving patients from home to hospital".
	homeward    = regexp.MustCompile(`^ (town|city|visits?|care|address(es)?|to (the )?(hospitals?|schools?|clinics?|appointments?|town|city|home|vets?|labs?|laborator(y|ies)|day cent(re|er)s?|surger(y|ies)))\b`)
	richNothing = regexp.MustCompile(`^get rich, (no|zero|without) `)
	// homeJourney: "driving patients from home to dialysis" is the work, "from home
	// to support your family" the lure.
	homeJourney = regexp.MustCompile(`\b(driv|tak|transport|escort|accompan|bring|collect|deliver|mov)[a-z]* ([^\s.!?]+ ){0,4}(patients?|residents?|clients?|child|children|kids|pupils?|students?|passengers?|people|person|adults?|customers?|users?|guests?|visitors?|staff|workers?|carers?|elderly|them)\b[^.!?]*from home$`)
	// feeBack: the employer pays the fee back. "Refunded" alone is what a lure says
	// too, except for the fee of a professional register.
	feeBack     = regexp.MustCompile(`^(registration|training|application|processing) fees? (will be |is |are )?(fully )?reimbursed\b`)
	feeRegister = regexp.MustCompile(`\b(nmc|pin|hcpc|gmc|gphc|sra|professional|nursing) registration fees? (will be |is |are )?(fully )?refunded\b`)
	// feeFraud, matched on the sentence from the fee on: a warning against others.
	feeFraud = regexp.MustCompile(`\b((is|are|be) (a |an )?(scams?|fraud\w*)|itibar etme\w*|dolandirici\w*)\b`)
	// The same warning beside a demand is part of the lure.
	feeOrder = regexp.MustCompile(`\b(yatirin(iz)?|odeyin(iz)?|gonderin(iz)?|havale edin(iz)?|(yatirmaniz|odemeniz|gondermeniz) (gerekir|gerekiyor|gerekmektedir|gerekli\w*|zorunlu\w*|sart\w*))\b`)
	// feeQuoted, matched behind it: "kayıt ücreti yatırın" diyen kişiler.
	feeQuoted = regexp.MustCompile(`^[\s.!]*(["'”’»]|(diyen|diye|diyerek|deyip|diyor|denil\w*|denen|seklinde)\b)`)
	// feeOthers: "anyone who asks you to send money, pay a registration fee".
	feeOthers = regexp.MustCompile(`\b(anyone|anybody|someone|somebody|those|people|who|if|never|not|don't)\b.*\b((ask|tell|request|demand)(s|ing)?|wants? (you|your|money|payment))\b`)
	feePayUp  = regexp.MustCompile(`^\s*((please|you (must|have to|need to|should)|to (start|apply),?) )?(pay|send|transfer|deposit)\b`)
	// feeAskNone: "adaylardan kayıt ücreti, kimlik fotokopisi ve banka bilgisi istemez".
	feeAskFrom = regexp.MustCompile(`\b(adaylardan|adaydan|basvuranlardan|kimseden|sizden)\b`)
	feeAskNone = regexp.MustCompile(`\b(ve|veya|ya da)\b[^,;]*\b(istemez|istemeyiz|istemiyoruz|istenmez|talep etmez|talep etmeyiz|talep edilmez)\s*$`)
	// feeCovered: "Visa application fee covered", "registration fee paid for nurses".
	feeCovered = regexp.MustCompile(`^\S+ fees? (is |are |will be )?(fully )?(covered\s*$|paid for (you|all|our|international|overseas|nurses|staff|employees)\b)`)
	feeTeacher = regexp.MustCompile(`\b(egitmen|ogretmen|antrenor)(e|lere|lerimize) (odenir|odenecek\w*|odenmektedir)\b`)
	feeUpfront = regexp.MustCompile(`\b(once|aday\w*|basla(mak|madan)\w*)\b`) // the candidate pays the teacher
	richFund   = regexp.MustCompile(`^pasif gelir (fon|urun|portfoy)\w*`)
	// feePerk: "avans ve ön ödeme imkanı vardır".
	feePerk = regexp.MustCompile(`^on odeme (imkan|olanag|kolaylig|destegi)`)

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
	feeToThem = regexp.MustCompile(`hesab(i|ina|imiza)\b|\b(odenmeli|odemeli|odemeniz|odenmesi)|\byou( must| will)? pay (it|for|the|this|a|an|your|\W?\d+)\b`)
	// feeList starts the next item of a list of fees, or its verb.
	feeList = regexp.MustCompile(`^,\s*((\S+\s+){0,3}(ucret|bedel|masraf|depozito|odeme|teminat)|(sirket|firma|kurum|isveren|tarafi))`)
)

// sentenceEnd finds the sign that ends a sentence, not one before a closing quote:
// "kayıt ücreti yatırın!" diyen kişiler.
var sentenceEnd = regexp.MustCompile(`^(?:[^.!?\n]|[.!?]+["'”’»] ?\p{L})*([.!?\n]|$)`)

// ordersFee: the sentence tells the reader to pay, and does not quote who does.
func ordersFee(line string) bool {
	for _, m := range feeOrder.FindAllStringIndex(line, -1) {
		if !feeQuoted.MatchString(line[m[1]:]) {
			return true
		}
	}
	return false
}

// asks reports whether text matches re in a clause that really asks for it.
func asks(re *regexp.Regexp, text string) bool {
	for _, loc := range re.FindAllStringIndex(text, -1) {
		start := strings.LastIndexAny(text[:loc[0]], ".!?\n") + 1
		end := loc[1]
		for items := 0; ; items++ {
			i := strings.IndexAny(text[end:], ".!?,;\n")
			if i < 0 {
				end = len(text)
				break
			}
			end += i
			// "kayıt ücreti, eğitim ücreti talep edilmez" is one clause; "kayıt
			// ücreti 500 TL, eğitim ücreti yok" is not.
			if items == 20 || // no honest list is longer, and the time grows with it
				!feeList.MatchString(text[end:]) || strings.ContainsAny(text[loc[0]:end], "0123456789") || feeVerb.MatchString(text[loc[0]:end]) ||
				feePaid.MatchString(text[loc[0]:end]) && feeNext.MatchString(text[end:]) &&
					(feeCandidate.MatchString(text[loc[0]:end]) || feeNextDenied.MatchString(text[end:]) && !feeOther.MatchString(text[loc[0]:end])) {
				break
			}
			end++
		}
		before, clause := text[start:loc[0]], text[loc[0]:end]
		own := before[strings.LastIndexAny(before, ",;")+1:]
		denied := notPyramid.FindString(text[loc[0]:])
		if denied != "" && !notNeeded.MatchString(denied) || isRichNoun(text[loc[0]:]) ||
			strings.HasPrefix(text[loc[0]:], "earn ") && strings.HasSuffix(text[:loc[1]], "home") && (homeward.MatchString(text[loc[1]:]) || homeJourney.MatchString(text[loc[0]:loc[1]])) || feeBack.MatchString(clause) || feeRegister.MatchString(own+clause) || feePerk.MatchString(clause) ||
			feeCovered.MatchString(clause) || feeTeacher.MatchString(clause) && !feeUpfront.MatchString(clause) || richFund.MatchString(text[loc[0]:]) ||
			strings.HasPrefix(text[loc[0]:], "gunluk ") && strings.Contains(text[loc[0]:loc[1]], "bahsis") {
			continue
		}
		refused := false
		if m := feeRefused.FindAllStringIndex(before, -1); m != nil {
			refused = !feeBut.MatchString(before[m[len(m)-1][1]:])
		}
		employer := !feeToThem.MatchString(own+clause) && (feeEmployer.MatchString(clause) || feeEmployer.MatchString(before+clause) ||
			feeWePay.MatchString(text[start:loc[1]]) && !feeBut.MatchString(before) || feeWeCover.MatchString(clause) ||
			feeState.MatchString(clause) || feeStateBefore.MatchString(before))
		line := text[loc[0]:]
		if m := sentenceEnd.FindStringSubmatchIndex(line); m != nil {
			line = line[:m[2]]
		}
		if feeFraud.MatchString(line) && !ordersFee(line) && !(feePayUp.MatchString(own) && !feeOthers.MatchString(before)) || feeAskFrom.MatchString(before) && feeAskNone.MatchString(line) && !feeVerb.MatchString(line) && !dutyPay.MatchString(line) {
			continue
		}
		if duty.MatchString(line) || dutyBefore.MatchString(own) || rePaid.MatchString(text[loc[0]:loc[1]]) && payPaid.MatchString(own+text[loc[0]:loc[1]]) {
			continue
		}
		if (dutyAfter.MatchString(clause) || dutyLine.MatchString(line) && !dutyPay.MatchString(own+line) && !feeAsked.MatchString(line) && !feeVerb.MatchString(line) || strings.HasSuffix(text[loc[0]:loc[1]], "yatirmak")) && !feeAsked.MatchString(own+clause) ||
			dutyVerb.MatchString(own) && !feeAsked.MatchString(youWill.ReplaceAllString(own, "will ")+clause) {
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
		if containsAny(text, r.words) && asks(r.re, text) {
			if why := i18n.L(r.reason); !slices.Contains(reasons, why) {
				reasons = append(reasons, why)
			}
		}
	}
	if (j.ApplyURL == "" || j.ApplyURL == j.URL) && strings.Contains(text, "@") {
		if m := freeMail.FindString(text); m != "" {
			reasons = append(reasons, i18n.L("quality.sus.personalMail", m))
		}
	}
	if len(reasons) == 0 {
		return Flag{}, false
	}
	return Flag{Code: CodeSuspicious, Detail: i18n.L("quality.sus.prefix", strings.Join(reasons, "; "))}, true
}

func isRichNoun(clause string) bool {
	return richNoun.MatchString(clause) && !richNothing.MatchString(clause)
}
