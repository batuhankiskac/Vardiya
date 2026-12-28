// Package salary parses free-form pay statements ("35.000 - 45.000 TL",
// "45 bin TL net", "€50k–60k/yr", "asgari ücret", "$25/hr") into numbers. It
// is pure (no I/O) and conservative: text it cannot read with confidence
// ("Maaş + prim", "Rekabetçi", "up to $90k") yields ok=false, never a guess.
package salary

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Currencies the parser emits.
const (
	TRY = "TRY"
	EUR = "EUR"
	USD = "USD"
	GBP = "GBP"
)

// Periods the parser emits.
const (
	Month = "month"
	Year  = "year"
	Hour  = "hour"
	Day   = "day"
	Week  = "week"
)

// Minimum wage in Turkey (monthly, TRY). UPDATE EVERY JANUARY: the value
// and the year. "asgari ücret" in a posting resolves to the NET figure
// (that is what the phrase means to candidates).
const (
	MinimumWageYear       = 2026
	MinimumWageNetMonthly = 28075.50
)

// Conversion assumptions used by Monthly (documented in the Maaşlar tab).
const (
	// HoursPerMonth: 45 h/week * 52 / 12 (the Turkish statutory week).
	HoursPerMonth = 195.0
	// DaysPerMonth: working days a daily rate is multiplied by.
	DaysPerMonth = 22.0
	// NetToGross is a rough net→gross factor for TRY. Real tax is
	// progressive (minimum wage ≈ 1.18, high pay ≈ 1.4); 1.25 is a middle
	// value so net-stated and gross-stated postings are comparable.
	NetToGross = 1.25
)

// Result is one parsed pay statement. Min == Max for a single figure.
type Result struct {
	Min, Max float64
	Currency string // TRY | EUR | USD | GBP
	Period   string // month | year | hour | day | week
	// Net is nil when the text does not say, true for net, false for gross.
	Net *bool
	// MinimumWage marks values resolved from "asgari ücret".
	MinimumWage bool
}

// Monthly converts the range to monthly amounts (same currency; net values
// are NOT converted here). Hourly and daily rates use HoursPerMonth and
// DaysPerMonth, yearly rates are divided by 12.
func (r Result) Monthly() (lo, hi float64) {
	return ToMonthly(r.Min, r.Period), ToMonthly(r.Max, r.Period)
}

// ToMonthly converts one amount of the given period to a monthly amount.
func ToMonthly(v float64, period string) float64 {
	switch period {
	case Year:
		return v / 12
	case Hour:
		return v * HoursPerMonth
	case Day:
		return v * DaysPerMonth
	case Week:
		return v * 52 / 12
	}
	return v
}

var (
	// Thousands in German: "45-55 T€", "50 Tsd. bis 60 Tsd. Euro".
	reTEuro      = regexp.MustCompile(`(\d)\s*t\s?€`)
	reThousandDE = regexp.MustCompile(`(\d)\s*(?:tsd\b\.?|tausend\b)`)

	reNum = regexp.MustCompile(`(\d[\d.,]*\d|\d)(?:\s*(k|bin|milyon|million|mn|m)\b)?`)

	reSpaceNum = regexp.MustCompile(`\b\d{1,3}([ \x{00a0}\x{202f}]\d{3})+\b`)

	reTRY = regexp.MustCompile(`₺|\btl\b|\btry\b|\blira\b|turk lirasi`)
	reEUR = regexp.MustCompile(`€|\beur\b|\beuro\b`)
	reUSD = regexp.MustCompile(`\$|\busd\b|\bdolar\b|\bdollars?\b`)
	reGBP = regexp.MustCompile(`£|\bgbp\b|\bsterlin\b|\bpounds?\b`)

	// reOther: currencies we cannot place (CAD, PLN, "CA$" ...): such text is
	// rejected rather than read as dollars.
	reOther = regexp.MustCompile(`\b(` + otherCodes + `)\b|\b(ca|c|au|a|nz|mx|hk|nt|s|r)\$|\d\s*(zl|zł|kc|kč)([^a-z]|$)`)
	// reForeign, on the unfolded text: any other currency sign, or the code of
	// any other currency beside a number ("15000 SAR"). Without it the amount
	// would be read as lira.
	reForeign = regexp.MustCompile(`[^\P{Sc}$€£₺]|\d ?[kK]?\s?(` + isoOther + `)\b|\b(` + isoOther + `)\s?\d`)

	// reGlued and reGluedBefore: a currency code without a space ("35.000USD",
	// "40binTL", "EUR3500") is a word of its own.
	reGlued       = regexp.MustCompile(`(\d(?: ?(?:bin|k))?)((?:tl|try|lira|eur|euro|usd|dolar|gbp|sterlin|` + otherCodes + `)\b)`)
	reGluedBefore = regexp.MustCompile(`\b(tl|try|eur|euro|usd|gbp|` + otherCodes + `)(\d[\d.,]*\d\d|\d\d)`)

	reNet   = regexp.MustCompile(`\bnet\b|\bnetto\b`)
	reGross = regexp.MustCompile(`\bbrut\b|\bgross\b`)

	reHour  = regexp.MustCompile(`saatlik|\bsaat(i|lik)? ucreti|\bsaat basi(na)?\b|\bsaatine\b|/\s*ders saati\b|\bsaati\s+(net\s+)?\d[\d.,-]*\s*(tl|₺|lira)|/\s*(hr|h|hour|saat)\b|per hour|an hour|hourly|\bph\b`)
	reDay   = regexp.MustCompile(`gunluk|/\s*(day|gun)\b|per day|\ba day\b|\bday rate|daily|yevmiye|\bp/?d\b|\bgun basi(na)?\b|\bgunlugu\b|\bgunde\s+(net\s+)?\d[\d.,]*\s*(tl|₺|lira)`)
	reYear  = regexp.MustCompile(`yillik|/\s*(yr|year|yil)\b|per year|\ba year\b|annual|annum|yearly|yilda|\bp\.?a\.?\b`)
	reWeek  = regexp.MustCompile(`haftalik|/\s*(week|wk|w|hafta)\b|per week|a week|weekly|\bp/?w\b`)
	reMonth = regexp.MustCompile(`aylik|/\s*(mo|month|ay)\b|per month|monthly|a month`)

	// A weekly rhythm is the pay period only next to the amount: postings also
	// state weekly hours ("haftalık 45 saat", "40 hours per week").
	reWeekBefore = regexp.MustCompile(`^\s*((maas|ucret|odeme|kazanc|pay|salary|wage|stipend|burs|rate|range|net|brut|gross|tl|try|eur|usd|gbp|₺|\$|€|£)[a-z]*[\s:=]*)*$`)
	reHoursPer   = regexp.MustCompile(`(hours?|hrs?|h|days?|times|saat|sa|gun)\s*$`)
	// reCountPer: "8 hours a day", "14 salaries per year".
	reCountPer  = regexp.MustCompile(`\b(hours?|hrs?|days?|times|once|twice|salaries|payments)\s*$`)
	reHoursNext = regexp.MustCompile(`^\s*\d+\s*(saat|hours)\b`) // "günlük 8 saat"
	rePerWord   = regexp.MustCompile(`^(per|a|/)`)
	reWeekHours = regexp.MustCompile(`^\s*(\d+|hours?|saat|calisma|mesai|izin|tatil|working|off)\b`)

	// reOtherPeriod: yearly or daily things that are not the pay period.
	reOtherPeriod = regexp.MustCompile(`(yillik|yilda|gunluk|aylik)\s+(ucretli\s+)?(\d[\d.,]*\s*(tl|₺|try|lira|eur|euro|€|usd|\$|(is )?gunu?)?\s*)?(izin|izni|ikramiye|prim|bonus|yemek|yol|ticket|servis|harcirah)|(annual|yearly|daily|monthly)\s+(paid\s+)?(performance\s+)?(leave|bonus|meal|lunch|holiday|vacation)`)

	reCurAfter  = regexp.MustCompile(`^\s*(net|netto|brut|gross)?\s*(₺|\$|€|£|(tl|try|lira|turk lirasi|eur|euro|usd|dolar|dollars?|gbp|sterlin|pounds?)\b)`)
	reCurNext   = regexp.MustCompile(`^\s+[$€£]\d`) // "Band 5 £28,407"
	reCurBefore = regexp.MustCompile(`(₺|\$|€|£|\b(tl|try|eur|euro|usd|gbp))\s*$`)

	// rePayRhythm: how often pay is transferred, not the period of the amount.
	rePayRhythm = regexp.MustCompile(`(paid|payable|payment)\s+(monthly|weekly|daily|yearly|annually|hourly)|(monthly|daily)\s+(payments?|instal\w*|paychecks?)|aylik\s+(olarak\s+)?(ode\w*|taksit\w*)`)
	// reAmountNext: the word leads a further amount ("(aylık 100.000 TL)",
	// "saat başı mesai ücreti 250 TL").
	reAmountNext = regexp.MustCompile(`^\s*(((fazla|ek)\s+)?mesai\w*\s*(ucret\w*)?|overtime)\s*[:=~]?\s*\d{3}|^\s*(((fazla|ek)\s+)?mesai\w*\s*(ucret\w*)?|overtime)?\s*(net|brut|gross)?\s*[:=~]?\s*((₺|\$|€|£)?\s*\d+[.,]?\d{3}|([a-z]+\s+){0,2}(₺|\$|€|£)\s*\d|\d+\s*(₺|\$|€|£|(tl|try|eur|usd|gbp)\b))`)
	reAllowance  = regexp.MustCompile(`^\s*(₺|\$|€|£|(tl|try|lira|eur|euro|usd|gbp)\b)?\s*(net|brut)?\s*(gunluk|aylik|yillik|daily|monthly)?\s*(performans\s+|performance\s+)?(yemek|sign(-?\s?on|ing)|yol|ticket|prim(i|ler)?\b|servis|harcirah|multinet|sodexo|meal|lunch|bonus|transport)`)

	reSignOnNext = regexp.MustCompile(`^\D{0,8}sign(-?\s?on|ing)(\s+(bonus|ikramiye)\w*)?[\s:=~₺$€£]*\d`)
	// reSignOnBefore: the label stands before its amount.
	reSignOnBefore = regexp.MustCompile(`sign(-?\s?on|ing)(\s+(bonus|ikramiye)\w*)?\s*([:=]|of\b)?\s*(up to\s*)?[₺$€£]?\s*$`)
	// rePerkBefore: "Yemek kartı 6.000 TL, maaş 50.000 TL".
	rePerkBefore = regexp.MustCompile(`\b(yemek|yol|ticket|servis|harcirah|multinet|sodexo|meal|lunch|transport)(\s+(karti|ucreti|parasi|yardimi|destegi|card|allowance|budget))?\s*[:=]?\s*[₺$€£]?\s*$`)
	reIncluded   = regexp.MustCompile(`^[^,;+\d]{0,25}(dahil|haric|included|eligible)`)
	// reDirect: only a currency or net/gross stands between amount and word.
	reDirect = regexp.MustCompile(`^\s*((₺|\$|€|£|tl|try|lira|eur|euro|usd|gbp|net|brut|gross)\s*)*$`)

	// rePieceAfter, rePieceBefore: pay per piece ("paket başı 60 TL", "$0.65 per
	// mile") says nothing about a month or an hour.
	rePieceAfter  = regexp.MustCompile(`^\s*(₺|\$|€|£|(tl|try|lira|eur|euro|usd|gbp)\b)?\s*(((per|an?|each)\s+|/\s*)(mile|visit|session|article|word|piece|delivery|drop|lesson|class|shift|unit|parcel)\b|/?\s*(paket|parca|teslimat|sefer|seans|siparis|kargo|nobet|vardiya|ders|etut|hasta|muayene) bas)`)
	rePieceBefore = regexp.MustCompile(`\b(paket|parca|teslimat|sefer|seans|siparis|kargo|nobet|vardiya|ders|etut|hasta|muayene) basi(na)?\s*(ucret\w*|kazanc\w*)?\s*[:=]?\s*(net\s+)?₺?\s*$`)
	// reBinRest: "47 bin 500 TL" is one number.
	reBinRest = regexp.MustCompile(`\b(\d{1,3}) ?bin (\d{3})\b`)
	// reTwoWeeks: a period we do not know.
	reTwoWeeks = regexp.MustCompile(`\b(bi|semi)-?\s?(week|month)ly|\bone-time$|\bfortnight|every (two|2|other) weeks?`)

	reAsgari = regexp.MustCompile(`asgari`)
	// reAbove: "asgari ücretin %20 fazlası"; reWages: "2 asgari ücret".
	reAbove   = regexp.MustCompile(`asgari ucret\w*\s+(?:yuzde\s+|%\s?)(\d{1,2})\s*(?:fazla|ust|uzeri)`)
	reWages   = regexp.MustCompile(`(?:^|\s)(\d(?:[.,]5)?)\s+(?:net\s+)?asgari ucret`)
	reKat     = regexp.MustCompile(`(\d+(?:[.,]\d+)?)\s*(?:kat\w*|x\b)`)
	reCapPre  = regexp.MustCompile(`(up to|en fazla|maksimum|max\.?|maximum)\W{0,3}$`)
	reCapPost = regexp.MustCompile(`^\W{0,6}(tl|₺|try|usd|eur|\$|€)?\W{0,3}(ye|ya|e|a)?\W{0,2}(kadar|varan)\b`)
	// rePayBefore and rePayAfter: the amount is called the salary.
	rePayBefore = regexp.MustCompile(`\b(maas(i|imiz)?|salary|base( pay)?)(\s+(range|araligi|miktari|is|of|from|net|brut|gross|aylik|yillik))*\s*[:=(]?\s*[₺$€£]?\s*$`)
	rePayAfter  = regexp.MustCompile(`^\s*(₺|\$|€|£|(tl|try|eur|usd|gbp)\b)?\s*base\b`)
	// reBudget: "$500 home office budget".
	reBudget = regexp.MustCompile(`^\s*(₺|\$|€|£|(tl|try|lira|eur|euro|usd|gbp)\b)?\s*(([a-z]+\s+){0,3})(budget|credit|reimbursement|(car|housing|travel|relocation) allowance|bonus\w*|butcesi|destegi|yardimi|ikramiye(si)?)\b`)
	// reBudgetBefore: "a home office budget of $500", "Bayram ikramiyesi 5.000 TL".
	reBudgetBefore = regexp.MustCompile(`\b(budget|credit|reimbursement|(car|housing|travel|relocation) allowance|bonus\w*|butcesi|destegi|yardimi|ikramiye(si)?)\s*(of\b|[:=(])?\s*[₺$€£]?\s*$`)
	// rePayWord between amount and budget: the amount is the pay ("$120,000
	// salary plus learning budget").
	rePayWord = regexp.MustCompile(`\b(maas\w*|ucret\w*|salary|base|pay|per|a|an|net|brut|gross|ve|and|with|plus|arti|to|or|ile)\b`)
	// reApart: what stands behind it is a further statement.
	reApart   = regexp.MustCompile(`[,;.+\d]|\b(ve|and|with|plus|arti)\b`)
	reBillion = regexp.MustCompile(`^\s*(b|bn|billion|milyar)\b`)
	// reCountAfter marks a number that counts something else ("14 maaş",
	// "2 yıl", "12 ay"), not money.
	reCountAfter = regexp.MustCompile(`^\s*(maas|ay|yil|sene|hafta|kisi|adet|saat|gun)\b`)
)

const otherCodes = `cad|aud|nzd|pln|inr|ngn|cop|brl|chf|sek|nok|dkk|jpy|cny|mxn|zar|sgd|aed|czk|huf|ars|php|idr|krw|ron|bgn|uah|ils|egp`

const isoOther = `AED|AFN|AMD|AZN|BAM|BDT|BHD|BOB|BYN|CLP|CRC|DOP|DZD|ETB|GEL|GHS|GTQ|HKD|IQD|IRR|ISK|JOD|KES|KGS|KWD|KZT|LBP|LKR|LYD|MAD|MDL|MKD|MMK|MYR|NPR|OMR|PAB|PEN|PKR|PYG|QAR|RSD|RUB|SAR|SYP|THB|TJS|TMT|TND|TWD|TZS|UGX|UYU|UZS|VND|XAF|XOF`

var (
	// rePart: "asgari ücretin %30'u", "yarısı", "1/3'ü"; reOfThat: "yarım asgari ücret".
	rePart   = regexp.MustCompile(`asgari ucret\w*\s+(?:(?:net|brut|en az|en fazla|yaklasik)\s+)?(?:(?:yuzde\s+|%\s?)(\d{1,3}(?:[.,]\d+)?)\s?['’]?\s?s?[iu](?:n\w*)?\b|(\d)\s?/\s?(\d)|(yarisi)|\w+t[ea]\s+(?:bir|iki|uc|dor)\w*)`)
	reOfThat = regexp.MustCompile(`(?:(?:^|\s)(\d)\s?/\s?(\d)|\b(yarim|yari))\s+(?:net\s+)?asgari ucret`)
	reMore   = regexp.MustCompile(`^\W*(?:kadar\s+|oraninda\s+)?(?:fazla|ust|uzeri|zam|art)`)
	// "%10'u kadar prim" is no pay.
	reShareOf = regexp.MustCompile(`^\s*(?:(?:kadar|tutarinda)\s+(?:yemek|yol|harcirah|ek )|(?:kadar\s+|tutarinda\s+)?(?:prim|ikramiye|bonus|harcirah|(?:yemek|yol|ek) (?:yardim|ucret|para|odeme|gelir|destek)))`)
	// "%30'u yemek ücreti dahil": the allowance only stands beside the pay. After a "+" either may
	// be meant, so that stays unread.
	reBeside = regexp.MustCompile(`^\s*(?:(?:yemek|yol|ek) \w+|harcirah)\s*(?:(?:dahil|haric)|ayrica\s*(?:veril|oden|sagla|karsilan|[.,;)]|$))`)
)

// partOf reads a share of the minimum wage. 0 is one it cannot read; partly is false when
// the text names none.
func partOf(f string) (factor float64, partly bool) {
	num, over, half := "", "", ""
	if m := rePart.FindStringSubmatchIndex(f); m != nil && !reMore.MatchString(f[m[1]:]) {
		at := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return f[m[2*i]:m[2*i+1]]
		}
		if rest := f[m[1]:]; reShareOf.MatchString(rest) && !reBeside.MatchString(rest) {
			return 0, true
		}
		if pct := at(1); pct != "" {
			v, _ := parseNum(pct)
			return v / 100, true
		}
		num, over, half = at(2), at(3), at(4)
	} else if m := reOfThat.FindStringSubmatch(f); m != nil {
		num, over, half = m[1], m[2], m[3]
	} else {
		return 1, false
	}
	if half != "" {
		return .5, true
	}
	a, _ := parseNum(num)
	b, _ := parseNum(over)
	if b == 0 || a > b {
		return 0, true
	}
	return a / b, true
}

// maxText bounds what Parse reads: its cost grows with the square of the length.
const maxText = 2000

// Parse reads one pay statement. ok is false when no amount can be read.
func Parse(text string) (Result, bool) {
	text = strings.TrimSpace(text)
	if len(text) > maxText {
		text = strings.ToValidUTF8(text[:maxText], "")
	}
	f := textnorm.Fold(text)
	if f == "" {
		return Result{}, false
	}
	f = strings.NewReplacer("us$", "$", "brutto", "brut", "netto", "net").Replace(f)
	if reEUR.MatchString(f) {
		f = reThousandDE.ReplaceAllString(reTEuro.ReplaceAllString(f, "$1 k €"), "$1 k ")
	}
	f = reGluedBefore.ReplaceAllString(reGlued.ReplaceAllString(f, "$1 $2"), "$1 $2")
	if reOther.MatchString(f) {
		return Result{}, false
	}
	net := netFlag(f)

	cur, hasCur := currency(f)
	if !hasCur && reForeign.MatchString(text) {
		return Result{}, false
	}
	if hasCur { // "52 500 €": a space between the thousands
		f = reSpaceNum.ReplaceAllStringFunc(f, func(s string) string { return strings.Join(strings.Fields(s), "") })
	}

	f = reBinRest.ReplaceAllString(f, "$1$2")

	// "asgari ücret" (minimum wage), optionally "2 kat". Only when the text
	// carries no explicit currency amount of its own.
	extra, plus := asgariPlus(f)
	if reAsgari.MatchString(f) && (!hasCur || plus && cur == TRY) {
		factor, partly := partOf(f)
		if partly && factor == 0 {
			return Result{}, false
		}
		if partly {
			// "%30'u": a share of it, as for interns
		} else if m := reKat.FindStringSubmatch(f); m != nil {
			if v, ok := parseNum(m[1]); ok && v > 0 && v <= 10 {
				factor = v
			}
		} else if m := reAbove.FindStringSubmatch(f); m != nil {
			if v, ok := parseNum(m[1]); ok {
				factor = 1 + v/100
			}
		} else if m := reWages.FindStringSubmatch(f); m != nil {
			if v, ok := parseNum(m[1]); ok && v > 0 {
				factor = v
			}
		}
		yes := true
		v := round2(MinimumWageNetMonthly*factor + extra)
		return Result{Min: v, Max: v, Currency: TRY, Period: Month, Net: &yes, MinimumWage: true}, true
	}

	toks := numberTokens(f, cur)
	if len(toks) == 0 {
		return Result{}, false
	}
	at := payToken(f, toks, hasCur)
	if at < 0 {
		return Result{}, false // only perks: "$2,000 referral bonus"
	}
	first := toks[at]
	if reCapPre.MatchString(f[:first.start]) || reCapPost.MatchString(f[first.end:]) {
		return Result{}, false // only an upper bound: not a usable figure
	}

	lo, hi := first.value, first.value
	end, suffix := first.end, first.suffix
	if at+1 < len(toks) && isRange(f, first, toks[at+1]) {
		second := toks[at+1]
		end, suffix = second.end, cmp.Or(second.suffix, suffix)
		lo = lowEnd(first, second)
		hi = second.value
		if lo > hi {
			lo, hi = hi, lo
		}
	}
	if lo <= 0 {
		return Result{}, false
	}

	if c := currencyAt(f, first.start, end); c != "" {
		cur = c // "Yemek 3.000 TL, maaş 1.500 €"
	}

	// Without a currency the amount must look like Turkish pay: "bin"
	// ("45 bin") or a plain number of at least 3000.
	if !hasCur {
		if !(first.suffix == "bin" || hi >= 3000) || suffix == "k" || suffix == "m" {
			return Result{}, false
		}
		cur = TRY
	}

	if (cur == TRY || (lo+hi)/2 < 15000) && (rePartMonth.MatchString(f[end:]) || rePartMonthBefore.MatchString(f[:first.start]) && !reOwnPeriod.MatchString(f[end:])) {
		return Result{}, false
	}
	period := periodOf(f, first.start, end, cur, (lo+hi)/2)
	if period == "" && (cur == TRY || (lo+hi)/2 < 15000) {
		// "€400 paid monthly": the rhythm is all there is.
		period = nearestPeriod(f, first.start, end, cur, (lo+hi)/2)
		if period == Week && cur != TRY && (lo+hi)/2 < 100 {
			period = "" // "$25 paid weekly" is an hourly rate
		}
	}
	if period == "" {
		period = guessPeriod(cur, (lo+hi)/2)
		if period == Month && cur != TRY && reTwoWeeks.MatchString(f) {
			return Result{}, false // "$2,885 bi-weekly"
		}
	}
	return Result{Min: round2(lo), Max: round2(hi), Currency: cur, Period: period, Net: netAt(f, first.start, end, net)}, true
}

var reSignEnd = regexp.MustCompile(`[$£€₺]\s*$`)

// "Band 5 - 15.50 GBP" is a grade and its wage; "Salary band: 18-25" and "Pay
// scale 15 - 20" are ranges.
var (
	reGradeBefore = regexp.MustCompile(`\b(band|grade|level|kademe|derece)\s*$`)
	rePayBand     = regexp.MustCompile(`\b((salary|pay|wages?|ucret|maas|compensation|hourly|rate) \S+|(entry|junior|mid|senior|experience|this)[ -]level)\s*$`)
)

// rePartMonth: "2500 USD semi-monthly" is a period we do not know.
// A larger amount is a year's, paid in that rhythm.
var (
	rePartMonth       = regexp.MustCompile(`^\s*([a-z]{2,4}|[$€£₺])?\s*[/,(]?\s*(per\s+)?(semi|bi)-?\s?month(ly)?\b`)
	rePartMonthBefore = regexp.MustCompile(`\b(semi|bi)-?\s?month(ly)?\s*(pay|salary|wages?|rate)?\s*[:=]?\s*[$€£₺]?\s*$`)
)

// reOwnPeriod: in "Semi-monthly pay: $28.50 per hour" the rhythm is only when it is paid.
var reOwnPeriod = regexp.MustCompile(`^\s*([a-z]{3}\b|[$€£₺]|tl\b)?\s*(((/|per|an?\b|each)\s*(hours?|hrs?|h|day|week|wk|year|yr|annum))\b|(hourly|daily|weekly|yearly|annually)\b)`)

var reNamedLevel = regexp.MustCompile(`\b(entry|junior|mid|senior|experience|this)[ -]level\s*$`)

var reRankBefore = regexp.MustCompile(`\b(band|grade|level|scale|kademe|derece|yas)\s*:?\s*$`)

// lowEnd is the lower end of a range that ends with b: in "45-60 bin" and
// "45-60.000" the thousands of the second figure count for both.
func lowEnd(a, b numTok) float64 {
	switch {
	case a.mult == 1 && b.mult > 1 && a.raw < b.raw:
		return a.raw * b.mult
	case a.mult == 1 && b.mult == 1 && a.raw >= 1 && a.raw < 1000 && a.raw == math.Trunc(a.raw) && math.Mod(b.value, 1000) == 0 &&
		a.raw < b.value/1000 && a.raw*1000 >= b.value/4:
		return a.raw * 1000
	}
	return a.value
}

// reAsgariPlus: "asgari ücret + 5.000 TL", with what the amount is for.
var (
	reAsgariPlus = regexp.MustCompile(`asgari ucret\w*\s*(?:net\s*)?(?:\+|\barti\b)\s*(₺)?\s*(\d[\d.,]*)\s*(bin\b)?\s*(₺|(?:tl|try|lira)\b)?`)
	rePlusApart  = regexp.MustCompile(`^\s*\(\s*(?:[^\s()]+\s+){1,4}(?:haric|excluded|not included)`) // "(yemek hariç)": the amount is pay
	rePlusOther  = regexp.MustCompile(`^\s*\(?\s*(?:[-–/]|gunluk|gunde|saat|haftalik|ila\b|ile\b)|^\s*\(?\s*(?:[a-z]+\s+){0,2}(?:prim|bonus|yemek|yol|ikramiye|mesai|komisyon)`)
)

var reAfterPay = regexp.MustCompile(`^\s*(?:[,;.+(]|(?:net|brut|aylik)\b)`)

// asgariPlus returns what is paid each month on top of the minimum wage; a bonus,
// a meal card, a cap, a range or pay per piece counts for nothing.
func asgariPlus(f string) (extra float64, ok bool) {
	m := reAsgariPlus.FindStringSubmatchIndex(f)
	if m == nil {
		return 0, false
	}
	num := strings.TrimRight(f[m[4]:m[5]], ".,")
	v, ok := parseNum(num)
	after := f[m[4]+len(num):m[5]] + f[m[1]:] // the comma of "5.000, yemek" parts two things
	bare := m[2] < 0 && m[8] < 0              // no currency: "+ 45 saat mesai" is no money
	other := ""
	if !rePlusApart.MatchString(after) {
		other = rePlusOther.FindString(after)
	}
	if !ok || bare && strings.TrimSpace(after) != "" && !(v >= 1000 && reAfterPay.MatchString(after)) || other != "" && !reApart.MatchString(other) ||
		reAllowance.MatchString(after) || isBudget(after) || reCapPost.MatchString(after) || rePieceAfter.MatchString(after) {
		return 0, true
	}
	if m[6] >= 0 {
		v *= 1000
	}
	return v, true
}

// netAt is net for the amount f[start:end] of a text that says both ("Net
// 42.000 TL (Brüt 55.000 TL)"): the word beside it.
func netAt(f string, start, end int, net *bool) *bool {
	if net != nil || !reNet.MatchString(f) || !reGross.MatchString(f) {
		return net
	}
	word := basisBefore.FindString(f[:start])
	if word == "" {
		if m := basisAfter.FindStringIndex(f[end:]); m != nil && !basisOfNext.MatchString(f[end+m[1]:]) {
			word = f[end:][:m[1]]
		}
	}
	if word == "" {
		return nil
	}
	isNet := reNet.MatchString(word)
	return &isNet
}

// isRange reports whether a and the next number b are the two ends of a range.
func isRange(f string, a, b numTok) bool {
	between := f[a.end:b.start]
	if x, y := currencyAt(f, a.start, a.end), currencyAt(f, b.start, b.end); x != "" && y != "" && x != y {
		return false // "45.000 TL / 1.500 USD" is one pay, said twice
	}
	after := ""
	if m := basisAfter.FindStringIndex(f[b.end:]); m != nil && !basisOfNext.MatchString(f[b.end+m[1]:]) {
		after = f[b.end:][:m[1]]
	}
	if m := reBasis.FindAllString(basisBefore.FindString(f[:a.start])+" "+between+" "+after, -1); slices.Contains(m, "net") && (slices.Contains(m, "brut") || slices.Contains(m, "gross")) {
		return false // "Net 42.000 TL / Brüt 55.000 TL" is one pay, said twice
	}
	plain := isRangeJoin(between)
	if !plain && !joinsWithPeriods(between, f[b.end:]) {
		return false
	}
	lo := lowEnd(a, b)
	// "Salary band: 45-55k" is a range; a sign at the second number only is not.
	// "Entry level 2 - 12.08 GBP": too little for a wage.
	levelNo := a.value < 8 && a.value == math.Trunc(a.value) && (b.value > 4*a.value || b.value > 1.9*a.value && b.value != math.Trunc(b.value)) && reNamedLevel.MatchString(f[:a.start])
	if grade := a.raw < 100 && b.mult == 1 && (a.value*20 < b.value || (b.value > 1.9*a.value || a.value <= 13 && a.value == math.Trunc(a.value) && b.value != math.Trunc(b.value)) && reGradeBefore.MatchString(f[:a.start]) && (!rePayBand.MatchString(f[:a.start]) || levelNo)) || a.raw < 1000 && reSignEnd.MatchString(between); a.mult == 1 && grade && reRankBefore.MatchString(f[:a.start]) {
		return false // "Grade 12 - $45,000", "Band 5 - £15.50 per hour"
	}
	if a.mult == 1 && a.raw <= 20 && lo == a.value && b.value >= 1000 {
		return false // "Band 6 - £37,338"
	}
	if !reAnd.MatchString(between) && plain {
		return true
	}
	if reAllowance.MatchString(f[b.end:]) {
		return false
	}
	// "$120,000 per year and $500 monthly" are two amounts.
	return b.value >= lo && b.value <= 4*lo
}

// currencyAt returns the currency written at the amount f[start:end].
func currencyAt(f string, start, end int) string {
	c := ""
	if m := reCurAfter.FindString(f[end:]); m != "" && !reCurNext.MatchString(f[end:]) {
		c, _ = currency(m)
	}
	if m := reCurBefore.FindString(f[:start]); m != "" && (c == "" || !strings.HasSuffix(m, " ")) {
		c, _ = currency(m)
	}
	if c == "" { // "45.000 TL - 55.000"
		c, _ = currency(f[start:end])
	}
	return c
}

func netFlag(f string) *bool {
	t, fl := true, false
	switch {
	case reNet.MatchString(f) && !reGross.MatchString(f):
		return &t
	case reGross.MatchString(f) && !reNet.MatchString(f):
		return &fl
	}
	return nil
}

// currency picks the currency named earliest in the text.
func currency(f string) (string, bool) {
	best, pos := "", len(f)+1
	for _, c := range []struct {
		code string
		re   *regexp.Regexp
	}{{TRY, reTRY}, {EUR, reEUR}, {USD, reUSD}, {GBP, reGBP}} {
		if loc := c.re.FindStringIndex(f); loc != nil && loc[0] < pos {
			best, pos = c.code, loc[0]
		}
	}
	return best, best != ""
}

// periodOf returns the period word nearest to the amount at f[start:end]:
// "Aylık 45.000 TL, yıllık 2 ikramiye" is monthly pay.
func periodOf(f string, start, end int, cur string, v float64) string {
	f = rePayRhythm.ReplaceAllStringFunc(f, func(s string) string { return strings.Repeat(" ", len(s)) })
	return nearestPeriod(f, start, end, cur, v)
}

// unlikely reports a period that an amount of this size does not have.
func unlikely(cur, period string, v float64) bool {
	try := cur == TRY
	switch period {
	case Hour:
		return try && v >= 2000 || !try && v >= 300
	case Day:
		return try && (v < 300 || v >= 10000) || !try && (v < 40 || v >= 2000)
	case Month:
		return !try && v >= 15000
	case Year:
		return try && v < 200000 || !try && v < 10000
	}
	return false
}

// nearestPeriod skips a word of another statement when its period does not fit
// the amount: "45.000 TL maaş, yıllık performans primi", "$120,000, $100 monthly
// stipend".
func nearestPeriod(f string, start, end int, cur string, v float64) string {
	for _, m := range reOtherPeriod.FindAllStringIndex(f, -1) {
		if !(m[0] <= start && end <= m[1]) && !reIncluded.MatchString(f[m[1]:]) { // "aylık 45.000 TL yemek dahil" is the pay
			f = f[:m[0]] + strings.Repeat(" ", m[1]-m[0]) + f[m[1]:]
		}
	}
	best, dist := "", len(f)+1
	for _, p := range []struct {
		re     *regexp.Regexp
		period string
	}{{reHour, Hour}, {reDay, Day}, {reYear, Year}, {reMonth, Month}} {
		for _, loc := range p.re.FindAllStringIndex(f, -1) {
			gap := ""
			if loc[0] >= end {
				gap = f[end:loc[0]]
			} else if loc[1] <= start {
				gap = f[loc[1]:start]
			}
			switch direct := reDirect.MatchString(strings.NewReplacer(",", " ", ".", " ").Replace(gap)); {
			case loc[0] >= end && !reDirect.MatchString(gap) && reAmountNext.MatchString(f[loc[1]:]): // leads another amount
			case (!direct && reApart.MatchString(gap) || f[loc[0]:loc[1]] == "yilda" || reHoursNext.MatchString(f[loc[1]:])) && unlikely(cur, p.period, v):
			case p.period != Hour && rePerWord.MatchString(f[loc[0]:]) && reCountPer.MatchString(f[:loc[0]]):
			default:
				if d := max(start-loc[1], loc[0]-end, 0); d < dist {
					best, dist = p.period, d
				}
			}
		}
	}
	for _, loc := range reWeek.FindAllStringIndex(f, -1) {
		if loc[0] >= end && reDirect.MatchString(strings.NewReplacer("(", " ", "paid", " ").Replace(f[end:loc[0]])) && !reWeekHours.MatchString(f[loc[1]:]) ||
			loc[1] <= start && !reHoursPer.MatchString(f[:loc[0]]) && reWeekBefore.MatchString(f[loc[1]:start]) {
			if d := max(start-loc[1], loc[0]-end); d < dist {
				best, dist = Week, d
			}
		}
	}
	return best
}

// payToken picks the number that is the pay: the one called the salary, else
// the first one written next to a currency, else (no currency) the first that
// is large enough. Other numbers are years of experience, ages, hours or dates.
func payToken(f string, toks []numTok, hasCur bool) int {
	large := func(t numTok) bool {
		return t.suffix == "bin" || t.value >= 3000 && !(t.raw >= 1990 && t.raw < 2100)
	}
	near := func(t numTok) bool {
		return reCurAfter.MatchString(f[t.end:]) && !reCurNext.MatchString(f[t.end:]) || reCurBefore.MatchString(f[:t.start])
	}
	// "Maaş: 40.000 + 3.000 TL yemek kartı": an allowance is not the pay, unless
	// nothing else in the text can be.
	// A perk with "included" ("45.000 TL yemek dahil") comes second.
	var all, pay, incl []int
	var other, budget []int // other: everything but a sign-on bonus
	bonus := -1
	hasPay, hasIncl := false, false
	for i, t := range toks {
		all = append(all, i)
		m := reAllowance.FindStringIndex(f[t.end:])
		if m != nil && reSignOnNext.MatchString(f[t.end:]) {
			m = nil // "60.000 € sign-on bonus 5.000 €": the bonus is the next amount
		}
		if reSignOnBefore.MatchString(f[:t.start]) || bonus >= 0 && bonus == i-1 && isRangeJoin(f[toks[i-1].end:t.start]) {
			bonus = i
			continue // "Sign-on bonus: $5,000. Salary: $90,000"
		}
		other = append(other, i)
		switch {
		case rePerkBefore.MatchString(f[:t.start]):
		case reBudgetBefore.MatchString(f[:t.start]), m == nil && isBudget(f[t.end:]):
			budget = append(budget, i)
		case m == nil:
			pay = append(pay, i)
			hasPay = hasPay || large(t) || near(t)
		case m != nil && reIncluded.MatchString(f[t.end+m[1]:]):
			incl = append(incl, i)
			hasIncl = hasIncl || large(t) || near(t)
		}
	}
	if !hasPay {
		switch {
		case hasIncl:
			pay = incl
		case slices.ContainsFunc(other, func(i int) bool { return near(toks[i]) }):
			// "42.000 TL yemek yol" is pay, "4.000 TL yemek kartı" is not.
			pay = slices.DeleteFunc(other, func(i int) bool { return slices.Contains(budget, i) || !perkPays(f, toks[i]) })
			if len(pay) == 0 {
				return -1
			}
		default:
			pay = all
		}
	}
	byCur := hasCur && slices.ContainsFunc(pay, func(i int) bool { return near(toks[i]) })
	at, found := 0, false
	for _, i := range pay {
		t := toks[i]
		if !(byCur && near(t) || !byCur && large(t)) {
			continue
		}
		called := (rePayBefore.MatchString(f[:t.start]) || rePayAfter.MatchString(f[t.end:])) && !reCapPost.MatchString(f[t.end:])
		if called || !found {
			at, found = i, true
		}
		if called {
			break
		}
	}
	if at > 0 && isRangeJoin(f[toks[at-1].end:toks[at].start]) && isRange(f, toks[at-1], toks[at]) && strings.Trim(f[toks[at-1].end:toks[at].start], " ₺$€£") != "" { // "Band 5 £28,407"
		at--
	}
	return at
}

// perkPays reports an amount that is large enough for pay although a perk is
// all it is called: well under the minimum wage, well over any meal card.
func perkPays(f string, t numTok) bool {
	cur, least := currencyAt(f, t.start, t.end), 1000.0
	if cur == TRY {
		least = 15000
	}
	return ToMonthly(t.value, nearestPeriod(f, t.start, t.end, cur, t.value)) >= least
}

// isBudget reports whether the text after an amount calls it a budget, a
// bonus or a grant.
func isBudget(after string) bool {
	m := reBudget.FindStringSubmatch(after)
	return m != nil && !rePayWord.MatchString(m[3]) && !reIncluded.MatchString(after[len(m[0]):])
}

// guessPeriod covers statements without a period word. Turkish pay is
// monthly; foreign figures are told apart by size: "$25" is hourly,
// "$120k" yearly, the rest monthly.
func guessPeriod(cur string, mid float64) string {
	if cur == TRY {
		return Month
	}
	switch {
	case mid < 300: // "€400" is an allowance for interns
		return Hour
	case mid >= 15000:
		return Year
	}
	return Month
}

type numTok struct {
	start, end int
	raw, value float64
	mult       float64
	suffix     string
}

func numberTokens(f, cur string) []numTok {
	var out []numTok
	piece := -1 // the end of the last amount that is paid per piece
	for _, m := range reNum.FindAllStringSubmatchIndex(f, -1) {
		raw, ok := parseNum(f[m[2]:m[3]])
		if !ok {
			continue
		}
		if c := reCountAfter.FindStringSubmatch(f[m[1]:]); c != nil && !(c[1] == "maas" && raw >= 1000) || reBillion.MatchString(f[m[1]:]) {
			continue
		}
		t := numTok{start: m[0], end: m[1], raw: raw, value: raw, mult: 1}
		if m[4] >= 0 {
			t.suffix = f[m[4]:m[5]]
			switch t.suffix {
			case "k", "bin":
				t.mult = 1e3
			default:
				t.mult = 1e6
			}
			t.value = raw * t.mult
			if t.mult == 1e6 && (cur != TRY || t.value >= 5e7) {
				continue // funding, a budget or a turnover: "$30 million"
			}
		}
		if rePieceBefore.MatchString(f[:t.start]) || piece >= 0 && isRangeJoin(f[piece:t.start]) {
			piece = t.end
			continue
		}
		if rePieceAfter.MatchString(f[t.end:]) {
			piece = t.end
			if n := len(out); n > 0 && isRangeJoin(f[out[n-1].end:t.start]) {
				out = out[:n-1] // "£40 - £60 per visit"
			}
			continue
		}
		out = append(out, t)
	}
	if piece >= 0 { // "$45 per visit, 5-7 visits a day"
		out = slices.DeleteFunc(out, func(t numTok) bool {
			return t.value < 100 && !reCurAfter.MatchString(f[t.end:]) && !reCurBefore.MatchString(f[:t.start])
		})
	}
	return out
}

var rePeriods = []*regexp.Regexp{reHour, reDay, reWeek, reMonth, reYear}

// joinsWithPeriods reports a range that names the period after its first end
// ("$120,000/yr - $150,000/yr"); "$25/hour - 40 hours" and "$5,000/month and
// $500 bonus" are none.
func joinsWithPeriods(between, after string) bool {
	s := between
	for _, c := range rePeriods {
		s = c.ReplaceAllString(s, "")
	}
	s = strings.ReplaceAll(s, ".", "") // "$16.90/hr. - $19.50/hr."
	return s != between && (strings.ContainsAny(s, "-–—~") || reJoinWord.MatchString(s)) && isRangeJoin(s) &&
		!reTimeAfter.MatchString(after) && !reAllowance.MatchString(after) && !reBonusAfter.MatchString(after)
}

var (
	reAnd        = regexp.MustCompile(`\b(and|ve)\b`)
	reJoinWord   = regexp.MustCompile(`\b(ile|ila|to|and|ve)\b`)
	reTimeAfter  = regexp.MustCompile(`^\s*(hours?|hrs?|days?|weeks?|months?|saat|gun|hafta|ay)\b`)
	reBonusAfter = regexp.MustCompile(`^\s*(tl|try|eur|usd|gbp|[€$£₺])?\s*(\S+ )?(bonus|prim)`)
)

// The word that calls an amount net or gross, on either side of a range.
var (
	reBasis     = regexp.MustCompile(`\b(net|brut|gross)\b`)
	basisBefore = regexp.MustCompile(`\b(net|brut|gross)(\s+[a-z]+)?\s*[:=]?\s*[₺$€£]?\s*$`)
	basisAfter  = regexp.MustCompile(`^[ \t]*(₺|\$|€|£|(tl|try|eur|usd|gbp)\b)?[ \t]*(net|brut|gross)\b`)
	// "Net 40.000 - 50.000 TL Brüt 55.000 - 70.000 TL": the word belongs to the next amount.
	basisOfNext = regexp.MustCompile(`^(\s+[a-z]+)?\s*[:=]?\s*[₺$€£]?\s*\d`)
)

// reFromEnding: "40.000 TL'den 50.000 TL'ye kadar".
var reFromEnding = regexp.MustCompile(`['’]?\s?([dt][ae]n)\b`)

var joinWords = map[string]bool{"": true, "ile": true, "ila": true, "to": true, "bis": true, "and": true, "ve": true}

// isRangeJoin reports whether the text between two numbers only joins a
// range ("-", "–", "ile", "to", "TL -", "€ –").
func isRangeJoin(between string) bool {
	s := strings.NewReplacer("-", "", "–", "", "—", "", "~", "", "/", "").Replace(reFromEnding.ReplaceAllString(between, ""))
	for _, c := range []*regexp.Regexp{reTRY, reEUR, reUSD, reGBP, reNet, reGross} {
		s = c.ReplaceAllString(s, "")
	}
	s = strings.Join(strings.Fields(s), "")
	return joinWords[s]
}

// parseNum reads "35.000", "35,000", "1.234,56", "45", "1,5" or "50.5".
// A separator followed by exactly three digits (and a one-to-three digit
// head) is a thousands mark; anything else is a decimal point.
func parseNum(s string) (float64, bool) {
	hasDot, hasComma := strings.Contains(s, "."), strings.Contains(s, ",")
	switch {
	case hasDot && hasComma:
		dec := ","
		if strings.LastIndex(s, ".") > strings.LastIndex(s, ",") {
			dec = "."
		}
		thou := map[string]string{",": ".", ".": ","}[dec]
		s = strings.ReplaceAll(s, thou, "")
		s = strings.Replace(s, dec, ".", 1)
	case hasDot || hasComma:
		sep := "."
		if hasComma {
			sep = ","
		}
		parts := strings.Split(s, sep)
		thousands := len(parts[0]) >= 1 && len(parts[0]) <= 3
		for _, p := range parts[1:] {
			if len(p) != 3 {
				thousands = false
			}
		}
		if thousands && len(parts) > 1 {
			s = strings.Join(parts, "")
		} else if len(parts) == 2 {
			s = parts[0] + "." + parts[1]
		} else {
			return 0, false
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
