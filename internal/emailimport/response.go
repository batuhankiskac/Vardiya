package emailimport

import (
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/roles"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// ResponseKind is the outcome an application-response e-mail reports.
type ResponseKind string

const (
	ResponseInterview ResponseKind = "interview"
	ResponseOffer     ResponseKind = "offer"
	ResponseRejected  ResponseKind = "rejected"
	ResponseReceived  ResponseKind = "received" // acknowledgement, no state change
)

// ResponseTextSep separates the subject from the body in Response.Text.
// titlesIn (match.go) reads the subject as the first line, up to the
// separator's newline; both sides use this constant so the format has one
// definition.
const ResponseTextSep = " |\n"

// Response is what ClassifyResponse found in one message. Company/Title are
// best-effort hints: the caller decides whether they match a tracked job.
type Response struct {
	Kind         ResponseKind `json:"kind"`
	Company      string       `json:"company"`
	CompanyHints []string     `json:"companyHints"`
	// Mentioned are other names in the text of a company that has its own mail
	// domain ("an interview at Zara"): a sister brand, a client or just a town.
	Mentioned []string `json:"-"`
	Title     string   `json:"title"`
	Excerpt   string   `json:"excerpt"`
	Text      string   `json:"-"` // subject + ResponseTextSep + body, without quoted earlier mails
}

// normWords folds Turkish/English text and keeps only letters, digits and a
// few technical characters, surrounded by single spaces. Phrase matching runs
// on this form so punctuation and line breaks never break a signal.
func normWords(s string) string {
	f := textnorm.Fold(s)
	var b strings.Builder
	for _, r := range f {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return " " + strings.Join(strings.Fields(b.String()), " ") + " "
}

func anchor(phrase string) string {
	w := strings.Fields(normWords(phrase))
	if len(w) == 0 {
		return ""
	}
	return " " + strings.Join(w, " ")
}

var (
	digestSubjects = phrases(
		"job alert", "job alerts", "alert", "alerts", "is alarmi", "is uyarisi",
		"is ilani", "is ilanlari", "yeni ilan", "yeni ilanlar", "is firsatlari",
		"jobs for you", "recommended jobs", "jobs you may be interested in",
		"new jobs", "weekly jobs", "job matches", "kariyer firsatlari",
	)

	newsletters = phrases("newsletter", "bulten") // not the job of a "Newsletter Editor"

	promoMarkers = phrases(
		"newsletter", "bulten", "webinar", "discount", "indirim", "kampanya",
		"promotion", "promo code", "subscribe", "abone", "sponsor", "tips",
		"ipucu", "ipuclari", "rehber", "guide", "blog", "makale", "article",
		"survey", "anket", "special offer", "ozel teklif", "kayit ol",
	)
	// customerWords without any of jobWords: the bank, shop or operator the
	// reader also applied to writes to its customer ("kredi başvurunuz",
	// "yeni internet teklifimiz").
	customerWords = phrases(
		"kredi", "fatura", "siparis", "abonelig", "tarife", "policeniz", "fiyat teklif", "size ozel", "musterimiz",
		"loan", "credit card", "mortgage", "invoice", "your order", "your booking", "next booking", "quotation", "your quote", "dear customer", "policyholder", "valued customer",
	)
	jobWords = phrases(
		"pozisyon", "kadro", "ilan", "mulakat", "aday", "ise al", "is teklif", "is bas", "is gorusme", "insan kaynaklari", "kariyer", "ozgecmis", "cv", "staj", "maas", "uzmanlig", "eleman", "ise bas", "ekib", "calisma",
		"position", "role", "candidate", "candidacy", "applicant", "interview", "job", "vacanc", "employment", "career", "resume", "internship", "salary", "hiring", "recruit", "team", "post", "start date",
	)
	applicationContext = phrases(
		"basvuru", "application", "aday", "candidate", "pozisyon", "position",
		"job offer", "offer letter", "offer of employment", "is teklifi",
		"interview invitation", "mulakat daveti", "mulakat davet",
		"invite you to an interview", "davet ediyoruz",
	)

	cancelWords = []string{
		"iptal", "cancel", "withdraw", "vazgec",
	}
	cancelPhrases = phrases(
		"geri cek", "geri cekil", "geri alindi", "geri alinmistir",
	)

	// Suppressors for signals that describe a change to an existing process
	// rather than a new outcome. "Cancellation" is handled globally above. The
	// bare noun "update" is not one: "Update on your application" is a common
	// subject of real outcomes.
	updateWords = []string{
		"reschedul", "postpone", "ertele", "guncellen", "updated", "changed", "degisiklik",
	}
	ownApplication = phrases("basvurunuz", "your application")

	rejectStrong = phrases(
		"not moving forward", "not be moving forward", "not going to move forward",
		"decided not to move forward", "move forward with other candidates",
		"move forward with other applicants", "not selected", "not chosen",
		"not shortlisted", "not been selected", "not been shortlisted", "application unsuccessful",
		"unsuccessful application", "unable to offer you an interview", "cannot offer you an interview", "not able to offer you an interview",
		"secilmediniz", "basvurunuz uygun bulunmamis", "basvurunuz uygun gorulmemis", "basvurunuz olumsuz", "basvurunuzun olumsuz", "olumsuz sonucland", "olumsuz sonuclanmis",
		"basvurunuzu degerlendiremedik", "basvurunuz degerlendirilemedi",
		"sureciniz sonlandir", "surec sonlandirildi", "basvurunuz sonlandir",
		"reddedil", "rejected", "reject your application",
		"decided to reject", "not to proceed",
		"will not be proceeding", "will not proceed", "won t be proceeding",
		"will not be moving forward", "won t be moving forward",
	)
	rejectSoft = phrases(
		"maalesef", "ne yazik ki", "uzulerek", "unfortunately", "regret to inform",
		"regret to let you know", "sorry to inform", "uzgunuz",
	)
	rejectContextWords = []string{
		"basvur", "applic", "applied", "aday", "candidate", "pozisyon",
		"position", "mulakat", "interview", "degerlendir", "surec", "process",
		"ilan", "role", "vacanc", "hiring", "eleman", "kadro",
	}

	offerStrongPhrases = phrases(
		"job offer", "offer letter", "offer of employment", "employment offer",
		"formal offer", "written offer", "is teklifi", "teklifimiz",
		"teklif sunuyoruz", "teklif etmek", "teklif vermek",
		"offer you the position", "offer you a position", "offer you the role",
		"offer for the position", "offer the position", "offer you employment",
		"offer you a job", "offer you the job", "offer you the post", "offer you a place",
	)
	offerTriggerWords = []string{
		"pleased", "delighted", "happy", "excited", "like", "love", "want",
		"extend", "make", "job", "employment", "formal", "written",
	}
	offerContextWords = []string{
		"position", "role", "employment", "compensat", "contract", "salary",
		"package", "internship", "job", "staj", "kadro", "pozisyon", "rol",
		"sozlesme", "maas", "ucret", "paket",
	}

	interviewPhrases = phrases("join us for an interview",
		"interview invitation", "invitation to an interview", "invitation for an interview",
		"invitation to interview", "invite you to an interview", "invite you for an interview",
		"invite you to interview", "invited to an interview", "invited for an interview",
		"invited to interview", "schedule an interview", "scheduling an interview",
		"interview request", "call you for an interview",
		"been selected for an interview", "been selected for interview", "are selected for an interview",
		"been shortlisted for an interview", "been shortlisted for interview",
		"offer you an interview", "offer an interview", "offer you the interview",
		"mulakat daveti", "mulakata davet", "mulakat icin davet",
		"mulakat planla", "mulakat programi", "mulakat ayarla", "mulakat duzenle",
		"mulakat gorusmesi", "gorusmeye davet", "mulakat teklifi",
	)
	interviewWords = []string{"mulakat", "interview"}
	inviteWords    = []string{"invit", "davet"}
	scheduleWords  = []string{
		"schedule", "arrange", "plan", "request", "confirm", "availability",
		"available", "uygun", "musait", "randevu", "planla",
	}

	receivedExplicitPhrases = phrases(
		"basvurunuz alin", "basvurunuzu ald", "basvurunuz teslim alin",
		"basvurunuz kaydedil", "basvurunuz bize ulas", "basvurunuz basariyla",
		"application received", "we received your application",
		"we have received your application", "received your application",
		"application has been received", "application was received",
		"application submitted successfully",
	)
	receivedSoftPhrases = phrases(
		"basvurunuz icin tesekkur", "basvuru icin tesekkur",
		"basvuru yaptiginiz icin tesekkur", "thank you for applying", "thanks for applying",
	)
	notReceivedPhrases = phrases("not received", "have not received", "did not receive", "could not receive")
)

func phrases(ss ...string) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		if a := anchor(s); a != "" {
			out = append(out, a)
		}
	}
	return out
}

func has(norm string, anchors []string) bool {
	for _, a := range anchors {
		if a != "" && strings.Contains(norm, a) {
			return true
		}
	}
	return false
}

func hasWord(words []string, stems ...string) bool {
	for _, w := range words {
		for _, st := range stems {
			if strings.HasPrefix(w, st) {
				return true
			}
		}
	}
	return false
}

var (
	// reQuoteStart matches the line that introduces a quoted earlier message.
	reQuoteStart = regexp.MustCompile(`(?im)^[ \t>]*(?:on\s[^\n]{4,200}(?:\n[^\n]{0,120})?\swrote:|[^\n]{4,200}\s(?:tarihinde|saatinde)\s(?:[^\n]{0,200}\n?){0,2}yazd[ıi]:|-{2,}\s*(?:original message|or[iıİ]j[iıİ]nal [iıİ]let[iıİ]|özgün [iıİ]let[iıİ]|[iıİ]let[iıİ]len [iıİ]let[iıİ])\s*-{2,})`)
	// reQuoteHead is the head Outlook puts above the earlier message, without any
	// other mark. In HTML the values stand on lines of their own.
	reQuoteHead = regexp.MustCompile(`(?im)^[ \t*]*(?:from|kimden|gönderen)[ \t*]*:(?:[^\n]*\n){1,3}?[ \t*]*(?:sent|date|gönderildi|gönderme tarihi|tarih)[ \t*]*:(?:[^\n]*\n){1,3}?[ \t*]*(?:to|cc|subject|kime|bilgi|konu)[ \t*]*:`)
	// In a forwarded message the part below that head is the news.
	reForwarded  = regexp.MustCompile(`(?i)^\s*(?:fwd?|wg|[iıİ]lt|i̇lt|yönl)\s*:`)
	reForwardTop = regexp.MustCompile(`(?i)(?:forwarded message|[iıİ]let[iıİ]len (?:[iıİ]let[iıİ]|mesaj)|yönlend[iıİ]r[iıİ]len [iıİ]let[iıİ])[\s\-:*]*$`)
	// reQuotedHead is that head in a forwarded message of Apple Mail, all of it quoted.
	reQuotedHead = regexp.MustCompile(`(?im)^[ \t]*>[ \t*]*(?:from|kimden|gönderen)[ \t*]*:`)
	reQuoteMark  = regexp.MustCompile(`(?m)^[ \t]*> ?`)
	reQuotedLine = regexp.MustCompile(`(?m)^[ \t]*>.*$`)
	reBlockquote = regexp.MustCompile(`(?is)<blockquote\b.*</blockquote>`)
)

// maxNote is how many words of the user may stand above a forwarded message. More is an
// answer: some employers write theirs under "FW:", above their own earlier message.
const maxNote = 15

// ownText drops the quoted earlier message from a reply: what the candidate
// wrote is not the employer's answer. A message that is nothing but a quote is
// kept as it is.
func ownText(subject, s string) string {
	out, forward := s, reForwarded.MatchString(subject)
	if forward && reQuotedHead.MatchString(out) && !reQuoteHead.MatchString(out) {
		out = reQuoteMark.ReplaceAllString(out, "")
	}
	from := 0
	if loc := reQuoteStart.FindStringIndex(out); forward && loc != nil && strings.HasSuffix(strings.TrimSpace(out[:loc[1]]), "-") &&
		!reQuoteHead.MatchString(out[:loc[0]]) && len(strings.Fields(out[:loc[0]])) <= maxNote {
		from = loc[1] // "-----Original Message-----" stands above what is passed on
	}
	if loc := reQuoteStart.FindStringIndex(out[from:]); loc != nil {
		out = out[:from+loc[0]]
	}
	if loc := reQuoteHead.FindStringIndex(out); loc != nil && !forward && !reForwardTop.MatchString(out[:loc[0]]) {
		out = out[:loc[0]]
	}
	out = reQuotedLine.ReplaceAllString(out, "")
	if strings.Trim(out, " \t\r\n_-") == "" {
		return s
	}
	return out
}

// IsForward reports a message that passes on another one.
func IsForward(m Message) bool {
	if reForwarded.MatchString(m.Subject) {
		return true
	}
	body := rawBody(m)
	loc := reQuoteHead.FindStringIndex(body)
	return loc != nil && reForwardTop.MatchString(body[:loc[0]])
}

var reQuoteTag = regexp.MustCompile(`(?i)<(/?)blockquote\b[^>]*>`)

// outerQuotes opens the quotes of a page and leaves out those inside them.
func outerQuotes(html string) string {
	var b strings.Builder
	depth, last := 0, 0
	for _, m := range reQuoteTag.FindAllStringSubmatchIndex(html, -1) {
		if depth < 2 {
			b.WriteString(html[last:m[0]] + "<br>")
		}
		if m[2] == m[3] {
			depth++
		} else {
			depth = max(depth-1, 0)
		}
		last = m[1]
	}
	if depth < 2 {
		b.WriteString(html[last:])
	}
	return b.String()
}

// reLetter: words of an employer to the applicant, not a note of the user ("no offer, sadly").
var reLetter = regexp.MustCompile(` (?:we|our|your|you|dear|hello|merhaba|sayin|regards|sincerely|saygilar\S*|siz\S*|basvurunuz\S*|\S{3,}n[iu]z|\S+[iu]yoruz|\S+r[iu]z|\S+m[iu]st[iu]r) `)

// tells: the text has news of its own, so what it quotes is older.
func tells(s string) bool {
	if !reLetter.MatchString(normWords(s)) {
		return false
	}
	sig := signalText(s)
	if sig.positive || sig.jobGone || sig.meets || interviewSignal(sig.norm) {
		return true
	}
	for _, sent := range reSentenceEnd.Split(s, -1) {
		if decided, passed, _, weak := verdict(formal(normWords(sent))); decided || passed || weak {
			return true
		}
	}
	return false
}

func messageBody(m Message) string {
	if h := reBlockquote.ReplaceAllString(m.HTML, " "); h != m.HTML {
		cut := m
		cut.HTML = h
		t := rawBody(cut)
		if reForwarded.MatchString(m.Subject) && !reQuoteHead.MatchString(t) {
			// Mail on a phone or a Mac quotes all of what it forwards; a quote inside that is
			// an older message. A head in another language is not known: then a short note
			// outside tells that the quote is the news.
			cut.HTML = outerQuotes(m.HTML)
			if f := rawBody(cut); reQuoteHead.MatchString(f) || len(strings.Fields(t)) <= maxNote && !tells(t) {
				t = f
			}
		}
		if strings.TrimSpace(t) != "" {
			return ownText(m.Subject, t)
		}
	}
	return ownText(m.Subject, rawBody(m))
}

func rawBody(m Message) string {
	text := strings.TrimSpace(m.Text) != ""
	if text && (m.HTML == "" || len(strings.Fields(m.Text)) > 30) {
		return m.Text
	}
	if m.HTML == "" {
		return ""
	}
	var parts []string
	for _, it := range htmlItems(m.HTML) {
		switch it.kind {
		case 't', 'l':
			if it.text != "" {
				parts = append(append(parts, it.text), it.rest...)
			}
		}
	}
	html := strings.Join(parts, "\n")
	if text && !stubOf(m.Text, html) {
		return m.Text
	}
	return html
}

// stubOf reports a short text part that does not say what the HTML part says
// ("please view this e-mail in an HTML capable client").
func stubOf(text, html string) bool {
	words, full := strings.Fields(normWords(text)), strings.Fields(normWords(html))
	have := map[string]bool{}
	for _, w := range full {
		have[w] = true
	}
	same := 0
	for _, w := range words {
		if have[w] {
			same++
		}
	}
	return len(full) > len(words) && (len(full) >= 4*len(words) || 2*same < len(words))
}

func looksLikeDigest(m Message) bool {
	subj := normWords(m.Subject)
	if (has(subj, digestSubjects) || has(subj, newsletters) && !strings.Contains(subj, " edit")) && !has(subj, ownApplication) {
		return true
	}
	// A digest carries several job links; a response e-mail may include one
	// "view job" link in its footer and must not be skipped for that.
	return len(Extract([]Message{m})) >= 2
}

func looksPromotional(norm string) bool {
	return has(norm, promoMarkers) && !has(norm, applicationContext) || has(norm, customerWords) && !has(norm, jobWords)
}

// ClassifyResponse detects an application outcome in a parsed message.
// It is deliberately conservative: digests, newsletters, cancellations,
// reschedules and generic mail return false, and an ambiguous mix of signals
// prefers rejection over an offer/interview.
func ClassifyResponse(m Message) (Response, bool) {
	if looksLikeDigest(m) {
		return Response{}, false
	}
	body := messageBody(m)
	full := m.Subject + ResponseTextSep + body // no name runs from one into the other
	sig := signalText(m.Subject + "\n\n" + body)
	norm := sig.norm
	words := strings.Fields(norm)

	if looksPromotional(norm) {
		return Response{}, false
	}
	// A cancelled/withdrawn process must not look like a fresh outcome.
	if (hasWord(words, cancelWords...) || has(norm, cancelPhrases)) && !sig.jobGone {
		return Response{}, false
	}

	mk := func(kind ResponseKind) (Response, bool) {
		r := Response{Kind: kind, Excerpt: excerptOf(body), Text: full}
		r.Company, r.CompanyHints = companyHints(m, full)
		r.Mentioned = mentioned(full, r.CompanyHints)
		r.Title = titleHint(m.Subject, body)
		return r, true
	}

	update := hasWord(words, updateWords...)
	strongReject := sig.negated
	// Soft rejection words ("unfortunately", "maalesef") must not turn a
	// reschedule/update notice into a rejection.
	// Next to an invitation or an offer they are about a detail ("unfortunately
	// we cannot cover travel expenses").
	softReject := sig.softOwn && has(norm, rejectSoft) && hasWord(words, rejectContextWords...) && !update && (!sig.positive || sig.softDecision)
	notReceived := hasWord(words, "alinmadi", "alinamadi") || has(norm, notReceivedPhrases)
	receivedExplicit := !notReceived && has(norm, receivedExplicitPhrases)
	receivedSoft := !notReceived && has(norm, receivedSoftPhrases)
	offer := offerSignal(sig.gives, normWords(m.Subject))
	interview := interviewSignal(sig.gives) || sig.meets

	if sig.clash {
		return Response{}, false
	}
	if strongReject {
		return mk(ResponseRejected)
	}
	// Beside an acknowledgement a soft word is no decision ("unfortunately we
	// cannot answer calls about applications"), and a wrong rejection would move
	// the job.
	if softReject && !receivedExplicit {
		if sig.meets || sig.mayInvite {
			return Response{}, false // the signals contradict each other
		}
		return mk(ResponseRejected)
	}
	if receivedExplicit {
		return mk(ResponseReceived)
	}
	if offer && !update {
		return mk(ResponseOffer)
	}
	if interview && !update {
		return mk(ResponseInterview)
	}
	if receivedSoft {
		return mk(ResponseReceived)
	}
	if sig.softLeftOut && !update {
		return mk(ResponseRejected)
	}
	return Response{}, false
}

// reLabel is a line of its own about one position: "Cook: unfortunately ...".
var reLabel = regexp.MustCompile(`\n[ \t]*([\pL][^:\n]{1,60}):[ \t]`)

// reBut joins two outcomes in one sentence.
var reBut = regexp.MustCompile(`(?i)[,;] (but|however|ancak|fakat|ama) `)

// positionWords follow or precede the title of a position.
var positionWords = `(?:position|role|vacancy|opening|post|pozisyon\S*|rol\S*|kadro\S*|gorev\S*|ilan\S*)`

// namesPosition: "the Cook position", "the role of Cook", "Aşçı pozisyonu", and the title
// is one of a known field: "for employment with us" names no other position.
func namesPosition(text, title string) bool {
	k := regexp.QuoteMeta(textnorm.Key(title))
	return k != "" && roles.FromTitle(title, "") != roles.Other &&
		regexp.MustCompile(` `+k+` `+positionWords+` | `+positionWords+` (?:of|as) (?:an? )?`+k+` `).MatchString(" "+textnorm.Key(text)+" ")
}

var (
	// reLooksBack tells of an invitation or an interview of before.
	reLooksBack = regexp.MustCompile(reGaveBefore.String() + `| \S+m[ea]k iste(?:mis|di)\S*| (?:were|was|had) (?:\S+ ){0,2}(?:invited|inviting|selected|shortlisted|scheduled|arranged|pleasure)` +
		`| (?:after|since) (?:our|your|the) (?:\S+ )?(?:invitation|interview) | (?:we|i|you) (?:have |ve )?(?:met|interviewed|spoke|attended|enjoyed|offered) | thank you for (?:\S+ )?(?:attending|coming|taking|joining|interviewing|meeting) ` +
		`| (?:(?:for|appreciate (?:you|your)) (?:\S+ )?accepting|(?:you|have|ve) accepted) (?:our|the) (?:\S+ )?invitation | davet\S* (?:kabul ettiginiz|olumlu \S+ (?:verdiginiz|yaptiginiz))(?:den| icin) | (?:biriy|adayiy|aday|arasinday)diniz | katildiginiz icin ` +
		`| (?:last|previous|previously|earlier|ago|yesterday|gecen|gectigimiz|dun|onceki|daha once) ` +
		`| \S+m[iu]st(?:ik|iniz|uk|unuz|i|u) | (?:gorustuk|gorusmustuk|tanistik|bulustuk|gerceklestirdik|yaptik) `)
	// reInvitesNow is an invitation in the present tense. It has to invite: "we invited you, and
	// would love to see you apply again" does not.
	reInvitesNow = regexp.MustCompile(` (?:(?:would|d)(?: \S+){0,2} (?:like|love)|want|wish|pleased|delighted|happy|excited|thrilled|glad)(?: \S+)? to (?:invite|extend` +
		`|(?:meet|schedule|arrange|set up|organi[sz]e|book|hold|conduct|move|proceed|confirm)(?: \S+){0,5} (?:interview|call|meeting|conversation)|offer you (?:an?|the) (?:\S+ ){0,4}(?:interview|position|job|role|place)) ` +
		`| (?:are|am|re|m) (?:\S+ )?inviting | are (?:\S+ )?invited | (?:we|i)(?: \S+)? invite you ` +
		`| davet (?:ediyor|etmekte|ed(?:er|ece[gk])iz )| davetlisiniz | davet etmekten \S+ duy(?:ar|uyor)| (?:sizi|mulakat\S*|gorusme\S*) (?:\S+ )?(?:bekliyoruz|bekleriz|beklemekteyiz)` +
		`| (?:davet etmek|yapmak|planlamak|gerceklestirmek|gorusmek|tanismak|duzenlemek|ayarlamak|sunmak|teklif etmek) (?:istiyoruz|isteriz|arzu ed)` +
		`| (?:mulakat|gorusme)\S* (?:\S+ )?(?:planliyoruz|duzenliyoruz)| teklif(?:\S* \S+)? (?:ediyoruz|sunuyoruz|ederiz|sunariz)`)
)

// reAsks is what the reader is still to do: "we would really appreciate you accepting",
// "grateful if you accepted". It is no thanks for something done.
var reAsks = regexp.MustCompile(` (?:(?:would|d|should)(?: \S+){0,2} (?:appreciate|(?:grateful|thankful) for)|(?:will|ll) (?:(?:really|greatly|truly|highly|very|much|certainly|also|sincerely) ){0,2}appreciate|if you accepted) `)

var (
	// reAcceptedAnd is "davetimizi kabul ettiğiniz (ve) ... için ...", which goes on with
	// thanks or with what to do next: the words before "için" and those after it.
	reAcceptedAnd = regexp.MustCompile(` (davet\S* (?:kabul ettiginiz|olumlu \S+ (?:verdiginiz|yaptiginiz))) (?:ve )?((?:\S+ ){1,8}?)icin (.*)$`)
	// "davetimizi kabul edip bizimle görüştüğünüz için", but not "kabul edip etmediğinizi".
	reAcceptedBy = regexp.MustCompile(`( davet\S*) kabul (?:edip|ederek) ([^e]|e[^t])`)
	reThanks     = regexp.MustCompile(`\b(?:tesekkur|mutesekkir|minnettar|memnun(?:uz| ol|iyet \S*duy)|mutlu(?:yuz| ol|luk \S*duy)|sukran|sag ?ol)`)
	// What makes the thanks after it one for something still to come: "bağlantıya
	// tıklarsanız memnun oluruz", "şimdiden teşekkürler".
	reInAdvance = regexp.MustCompile(` (?:simdiden|\S+s[ae]niz) (?:\S+ ){0,3}$`)
	// Thanks for something done, whatever else is asked for: "zaman ayırdığınız için".
	reForDone = regexp.MustCompile(`[dt][iu]g[iu]n[iu]z (?:\S+ ){0,3}icin `)
	// "bağlantıya tıklayınız, teşekkür ederiz"
	reDoIt = regexp.MustCompile(` (?:lutfen|rica ed\S*|(?:tiklay|sec|bildir|aray|kullan|doldur|ilet|yanitlay|belirt|onaylay|gonder|isaretley)(?:[iu]n(?:[iu]z)?|[ae]bilirsiniz)) `)

	// "görüşmeniz 5 Ocak'ta yapılacaktır": the words between tell whether it is the interview
	// that is held, and not a decision, an answer or something else after it.
	reAppointment = regexp.MustCompile(` (?:gorusme|mulakat)(?:niz|iniz|miz|imiz) ((?:\S+ ){0,14}?)(?:yapilacak|gerceklesecek|gerceklestirilecek|olacak)(?:tir)? `)
	reAboutIt     = regexp.MustCompile(`^(?:hakkinda|ile ilgili|sonrasi|sonunda|sonuc|neticesi)|\b(?:bilgilendirme|aciklama|duyuru|donus|belli|ozgecmis|basvuru|tamamlan(?:di|mis)|sona er(?:di|mis)|gerceklesti|yapildi|bitti|havuzumuz|bilgi (?:ver|paylas)|karar(?:imiz|lar\S*|iniz)? |degerlendirme(?:si|niz|miz)? (?:[^m]|$))`)
	reWhen        = regexp.MustCompile(`\d|\b(?:pazartesi|sali|carsamba|persembe|cuma|cumartesi|pazar|yarin|bugun|hafta)\b`)
)

// thanksOrTask cuts reAcceptedAnd out of a sentence, but for the thanks.
func thanksOrTask(n string) string {
	m := reAcceptedAnd.FindStringSubmatchIndex(n)
	if m == nil || strings.HasPrefix(n[m[4]:], "icin ") {
		return n
	}
	rest := n[m[6]:m[7]]
	if t := reThanks.FindStringIndex(rest); t != nil {
		before := " " + n[m[4]:m[6]] + rest[:t[0]] // up to the first word of thanks: more may follow in advance
		if !reInAdvance.MatchString(before) && (reForDone.MatchString(before) || !reDoIt.MatchString(before)) {
			return n[:m[3]] + " icin " + rest
		}
	}
	return n[:m[2]] + "| " + rest
}

// appointmentAhead reports an interview that is still to be held.
func appointmentAhead(n string) bool {
	for from := 0; ; { // the first may be over and the second ahead
		m := reAppointment.FindStringSubmatchIndex(n[from:])
		if m == nil {
			return false
		}
		between := n[from+m[2] : from+m[3]]
		if !reAboutIt.MatchString(between) && !reThanks.MatchString(between) && (reWhen.MatchString(between) || !strings.Contains(" "+between, " icin ")) {
			return true
		}
		from += m[0] + 1
	}
}

// invitesToday tells an invitation of this mail from one it looks back at, for a sentence
// that was read as an invitation. There are too many ways to invite for a list, so only
// words of the past count against it, and an invitation in the present beside them wins:
// "after our call last week we would like to invite you".
func invitesToday(sentence string) bool {
	n := reAcceptedBy.ReplaceAllString(normWords(sentence), "$1 kabul ettiginiz ve $2")
	n = reAsks.ReplaceAllString(thanksOrTask(n), " | ")
	return !reLooksBack.MatchString(n) || appointmentAhead(n) || reInvitesNow.MatchString(reLooksBack.ReplaceAllString(n, " | "))
}

// reTurns begins the second half of a sentence that reBut parted.
var reTurns = regexp.MustCompile(`(?i)^(?:but|however|ancak|fakat|ama)\b`)

// akin reports two titles that may mean one position: one holds the other ("Nurse",
// "Registered Nurse"), or their words differ only in the ending ("Danışmanı", "Danışmanlığı").
func akin(a, b string) bool {
	if hasWords(a, b) || hasWords(b, a) {
		return true
	}
	x, y := strings.Fields(textnorm.Key(a)), strings.Fields(textnorm.Key(b))
	n := min(len(x), len(y))
	if n == 0 {
		return false
	}
	x, y = x[len(x)-n:], y[len(y)-n:]
	for i := range x {
		n := 0
		for n < min(len(x[i]), len(y[i])) && x[i][n] == y[i][n] {
			n++
		}
		if x[i] != y[i] && (n < 4 || 3*n < 2*max(len(x[i]), len(y[i]))) {
			return false
		}
	}
	return true
}

// OutcomeFor returns resp, or the outcome of t where the mail refuses another position and
// invites for t, or offers it. A refusal counts as that of another position only when it
// names one; in doubt the mail stays a refusal. When it names a title like that of t, or t
// beside the other, only an invitation made in this mail goes before it.
func OutcomeFor(resp Response, m Message, t model.ResponseTarget) Response {
	if resp.Kind != ResponseRejected {
		return resp
	}
	body := reLabel.ReplaceAllString("\n"+messageBody(m), "\n\n$1: ")
	body = reBut.ReplaceAllString(body, ". $1 ")
	better, refusals := Response{}, 0
	near, recalled := false, false // the refusal may be about t; better is a thing of the past
	for _, part := range reSentenceEnd.Split(body, -1) {
		one := m
		one.Subject, one.HTML, one.Text = "", "", strings.TrimSpace(part)
		r, ok := ClassifyResponse(one)
		if !ok {
			if recalled && reTurns.MatchString(one.Text) { // "we invited you, but we chose another candidate"
				better = Response{}
			}
			continue
		}
		title, label := r.Title, false
		if l := reLabel.FindStringSubmatch("\n" + one.Text); l != nil {
			title, label = strings.TrimSpace(l[1]), true
		}
		k := textnorm.Key(title)
		exact := k != "" && (k == textnorm.Key(t.Title) || k == textnorm.Key(BaseTitle(t.Title)))
		switch r.Kind {
		case ResponseRejected:
			if exact || !namesPosition(one.Text, title) && !(label && roles.FromTitle(title, "") != roles.Other) {
				return resp
			}
			refusals++
			near = near || akin(title, BaseTitle(t.Title)) || hasWords(one.Text, BaseTitle(t.Title))
		case ResponseInterview, ResponseOffer:
			if exact || len(titledTargets(Response{Text: one.Text}, []model.ResponseTarget{t})) > 0 {
				if past := !invitesToday(one.Text); better.Kind == "" || !past {
					better, recalled = r, past
				}
			}
		}
	}
	if refusals == 0 || better.Kind == "" || near && recalled {
		return resp
	}
	resp.Kind, resp.Excerpt = better.Kind, better.Excerpt
	return resp
}

var (
	reSentenceEnd = regexp.MustCompile(`[.!?]+(?:\s+|$)|\n[ \t\r]*\n|\n[ \t]*(?i:dear|hi|hello|merhaba|sayın|sevgili)[ \t,]`)

	fraudWords = []string{"scam", "phishing", "beware"}
	// "Fraud" alone may be the job ("Fraud Analyst"); with one of these it is a warning.
	fraudContext     = []string{"alert", "aware", "warning", "attempt", "fake", "impersonat", "never", "asla", "adimiza", "adina", "sahte", "dikkat", "uyari"}
	fraudPhrases     = phrases("never ask", "never request", "never charge", "asla ucret", "asla para")
	conditionPhrases = phrases("halinde", "durumunda", "takdirde")
	selectedWords    = []string{"shortlist", "select", "successful", "suitab", "qualif", "match", "uygun", "secil"}
	invitesNow       = phrases("would like to", "d like to", "want to", "pleased to", "delighted to", "happy to", "isteriz", "istiyoruz", "davet ediyoruz", "mutluluk duyar", "been selected", "been shortlisted")
	futureStep       = phrases("will contact", "will reach out", "will be in touch", "will get in touch", "will schedule", "will invite", "will be contacted", "will be invited", "ll contact", "ll reach out", "ll be in touch", "ll invite")
	timeWords        = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "works", "slot", "pazartesi", "sali", "carsamba", "persembe", "cuma", "cumartesi", "saat", "tarih", "takvim"}
	settingsWords    = []string{"preference", "notification", "subscription", "tercih", "bildirim", "abonelik", "unsubscrib"}

	reNeverAsk = regexp.MustCompile(` (?:not|never|t) (?:ask|request|charge|require|demand)| talep (?:et|edil)m| iste(?:n)?m[ei]z`)
	// reTheirStep: the condition is something the candidate does or agrees to.
	reTheirStep = regexp.MustCompile(` if you (?:are|re) (?:still )?(?:interested|available|happy|ok)| if you (?:accept|agree|confirm|would like|d like|wish)|` +
		` (?:bildir|ilet|onayla|paylas|gonder|iste|dile|yanitla|cevapla|kabul et|teyit et)m[ea]niz (?:halinde|durumunda)`)

	// reNotEveryone: "we are unable to invite every applicant to an interview".
	reNotEveryone = regexp.MustCompile(` (?:not|unable|cannot|t) (?:\S+ ){0,8}(?:every|each|all)(?: \S+)? (?:applicants?|candidates?) `)
	reEveryMail   = regexp.MustCompile(` (?:not|unable|cannot|t) (?:\S+ ){0,4}(?:respon|reply|answer)\S* (?:\S+ )?(?:every|each|all) (?:\S+ )?applications? `)
	reWillContact = regexp.MustCompile(` (?:will|ll) (?:contact|notify|inform|update|let) you `)
	// reOfferToOther: the job went to somebody else.
	reOfferToOther = regexp.MustCompile(` offer(?:ed)?(?: \S+){0,6} to (?:someone else|somebody else|(?:another|a different) (?:\S+ )?(?:candidate|applicant|person|finalist)|other (?:candidates|applicants)|(?:someone|somebody|an? (?:\S+ )?(?:candidate|applicant)) (?:with|who has|who had|whose \S+ (?:is|was)) (?:\S+ )?(?:more|better|greater|stronger|closer)) `)
	// reMayOfferOther: it goes to somebody else later ("after Friday we will
	// offer the role to another candidate").
	reMayOfferOther = regexp.MustCompile(` (?:will|may|might|would|ll|can|could|have to|need to) (?:\S+ )?offer(?:ed)?(?: \S+){0,6} to (?:someone else|somebody else|(?:another|a different) (?:\S+ )?(?:candidate|applicant|person)|other (?:candidates|applicants)) `)
	// reOfferLater: only after a date, or maybe.
	reOfferLater = regexp.MustCompile(` otherwise | aksi | (?:may|might|could|can) (?:\S+ )?offer| (?:after|until) (?:(?:this|next|that|the|your|\d+) )*(?:(?:mon|tues|wednes|thurs|fri|satur|sun)day|date|deadline|week|january|february|march|april|may|june|july|august|september|october|november|december) `)
	// The Turkish forms of the two.
	reNotEveryoneTR  = regexp.MustCompile(` (?:tum|butun|her) (?:bir )?(?:aday|basvur)\S* (?:\S+ ){0,6}\S*(?:miyoruz|memekteyiz|mamaktayiz|meyecegiz|mayacagiz) `)
	reOfferToOtherTR = regexp.MustCompile(` (?:baska|diger|farkli) (?:bir )?(?:aday|arkadas|kisi)\S* (?:\S+ ){0,4}teklif\S* (?:\S+ )?` + offeredTR + ` | teklif\S* (?:\S+ ){0,3}(?:baska|diger|farkli) (?:bir )?(?:aday|arkadas|kisi)\S* (?:\S+ )?` + offeredTR + ` `)
	// reAddressedTR: what is refused is this application ("her başvuruyu inceledik
	// ancak sizinle ilerleyemiyoruz").
	reAddressedTR = regexp.MustCompile(` (?:aday|basvur)\S* (?:\S+ )*(?:sizinle|size|sizi|basvurunuz\S*|profiliniz\S*|ozgecmisiniz\S*) (?:\S+ ){0,3}\S*(?:miyoruz|memekteyiz|mamaktayiz|meyecegiz|mayacagiz) `)
	// "Teklifimizi başka adaylara da ilettik": this applicant has it too.
	reAlsoToOthersTR = regexp.MustCompile(` aday(?:a|lara|larimiza) (?:da|de) `)
	// reGivesNow is an offer or invitation made in this sentence; reGaveBefore
	// recalls an earlier one.
	reGivesNow   = regexp.MustCompile(` (?:pleased|delighted|happy|excited|thrilled|glad) to (?:offer|invite|extend|make)| (?:would|d) (?:like|love) to (?:offer|invite|extend|make)| davet etmek ist| teklif\S*(?: \S+)? (?:sunmak|yapmak)`)
	reGaveBefore = regexp.MustCompile(` (?:was|were)(?: \S+)? (?:pleased|delighted|happy|excited|thrilled|glad) to (?:offer|invite|extend|make)| (?:we|had) invited you | davet et(?:mis|ti)`)

	// rePassedOver: the job went another way, said without a negated offer.
	rePassedOver = regexp.MustCompile(` (?:application|candidacy|status|outcome|result) not (?:been )?successful | (?:positions?|role|vacancy|job|opening) (?:has|have|is) (?:(?:now|already|since|been) )*filled | filled (?:the|this) (?:position|role|vacancy) ` +
		`| (?:pursu(?:e|ing)|(?:proceed(?:ing)?|continu(?:e|ing)|mov(?:e|ing) (?:ahead|forward)|go(?:ing)?) with|(?:hire|hired|chosen|selected)) (?:an)?other (?:candidates?|applicants?|profiles?) ` +
		`| not (?:to )?(?:pursue|pursuing|be taking|taking) your application | no longer (?:under consideration|being considered) ` +
		`| (?:not|unable|cannot|t) (?:(?:to|be|been|able|going) )*(?:mov(?:e|ing) forward|proceed(?:ing)?|continu(?:e|ing)|progress(?:ing)?) (?:with )?(?:your (?:application|candidacy)|you) ` +
		`| application (?:will|has|did) not (?:progress|proceed|(?:be |been )?(?:taken|considered|progressed) (?:any )?(?:further|forward)) ` +
		`| (?:farkli|baska|diger) (?:bir )?aday\S* (?:ile )?(?:ilerleme|ilerlemeye|ilerlemeyi|ilerleyecegiz|ilerleyecegimiz\S*|devam etme\S*|devam edecegi\S*|tamamladik) `)
	// reReplyAll: "unfortunately we cannot reply to everybody" decides nothing.
	reReplyAll = regexp.MustCompile(` (?:geri donus|donus yap|respond|response|reply|replies|answer|feedback|individual)`)
	// For unsuccessful, below: the verb, the application, and what else can be in vain.
	reUnsuccessful = regexp.MustCompile(` (?:(?:has|have|had|is|are|was|were|ve|s|re) (?:(?:\S+ ){0,4}?been |(?:(?:\S+ly|also|again|now|therefore|on this occasion|this time|in this instance) ){0,3})(?:unsuccessful|not successful)` +
		`|(?:has|have|had|is|are|was|were|ve|s|re) (?:(?:\S+ly|also|therefore|on this occasion|this time) ){0,3}not (?:been )?successful|(?:haven|hasn|hadn|weren|wasn|aren|isn) t (?:been )?successful) `)
	reVerb = regexp.MustCompile(` (?:has|have|had|is|are|was|were) `)
	// "It was unsuccessful" after a sentence about the application.
	reItWas = regexp.MustCompile(`^((?: \S+){0,12}) (?:it|this) ((?:was|has|s|wasn|hasn) )`)
	// What "it" is instead: "I rang you but it was unsuccessful".
	reInVain = regexp.MustCompile(` (?:tried|trying|attempt\S*|rang|ring|call\S*|phon\S*|e?mail\S*|contact\S*|reach\S*|upload\S*|transfer\S*|pay\S*|login|log|link|sent|send|deliver\S*|open\S*|book\S*|connect\S*) `)
	// What else than the application is the reader's own candidacy.
	reCandidacy = regexp.MustCompile(` your (?:\S+ ){0,2}(?:interview|assessment) (?:\S+ ){0,12}$| your (?:\S+ ){0,2}(?:candidacy|candidature|profile|cv|resume|submission) (?:(?:for|with|on|at|this|as|to|in|which|and (?:your )?(?:cover(?:ing)? letter|cv|resume|profile|interview|answers)|\S+ly) (?:\S+ ){0,8})?$| (?:the|your) (?:\S+ )?(?:outcome|result) (?:\S+ ){0,6}$| yours $`)
	reApplied   = regexp.MustCompile(` you (?:(?:have|had|were|been|also|\S+ly) ){0,3}(?:applied|interviewed|performed|shortlisted|considered|attended|came|did|made (?:it|an? (?:\S+ ){0,2}(?:impression|application|start|case|effort))|reached|scored|impressed|showed|presented) `)
	reLongAgo   = regexp.MustCompile(` (?:in 20\d\d|last (?:time|year)|previously|before (?:and|but)|(?:years?|months?|time) ago|earlier this year) `)
	reThisTime  = regexp.MustCompile(`^(?:on this occasion|this time|in this instance) `)
	// "I am emailing to let you know" is the letter itself, no call in vain.
	reWritingNow = regexp.MustCompile(` (?:am|are|m|re) (?:e ?mailing|contacting|calling|phoning)(?: you)? `)
	// reNewChance, in the mail of a weak refusal (see refusedWeak): something can be done again, or there is a new job.
	reNewChance   = regexp.MustCompile(` please try (?:\S+ \S+ )?again (?:later )?$| (?:choose|pick|select) (?:another|a new|a different) | send (?:it|them) again | system error | (?:register|log in|sign in|book) again | reset your | we have a new (?:\S+ )?(?:role|vacancy|position|opening|job) | we are (?:hiring|recruiting) again `)
	reApplication = regexp.MustCompile(` (?:your|the|this) (?:\S+ )?applications? `)
	reTried       = regexp.MustCompile(` (?:tried|trying|attempt\S*|called|calling|phoned) `)
	reTryingYou   = regexp.MustCompile(` (?:attempt\S*|efforts?|calls?) (?:\S+ ){0,3}to (?:\S+|get \S+ of|speak (?:to|with)) you $`)
	reInDoingIt   = regexp.MustCompile(`^in \S+ing (?:it|the \S+|a \S+) $`)
	reInDoing     = regexp.MustCompile(`^in (?:(?:confirm|upload|logg?|submitt?|contact|book|call|complet)ing |reaching (?:you|your|(?:\S+ ){0,2}referees?) )`)
	reNotTheirs   = regexp.MustCompile(` (?:calls?|attempts?|upload\S*|submission|payment|link|request|transfer|login|booking|registration|recording|reschedul\S*|update|import|conversion|activation|invitation|reminder|reset|scheduling|check in|confirmation|reservation|verification|sign (?:in|up)|order|delivery) (?:to (?:\S+ ){1,5})?$`)
	reOtherClause = regexp.MustCompile(` (?:but|because) (?:the|our|my|a|an|this) (?:\S+ )*$| (?:as|and) (?:our|we|i|my) (?:\S+ )*$`)
	reGetting     = regexp.MustCompile(`^in (?:obtaining|securing|getting|gaining|winning|landing) `)
	// The words straight after "your interview" say whether something else failed: a booking, a camera test.
	reOfInterview = regexp.MustCompile(` your (?:\S+ ){0,2}(?:interview|assessment) ((?:\S+ )*)$`)
	reItsDetails  = regexp.MustCompile(` (?:for|on|with|from|as|in|at|to|of|which|that|you) .*$`)
	reItsThing    = regexp.MustCompile(` (?:(?:connection|camera|sound|audio|video|system|browser) (?:test|check)|\S+ claim|refund|sync\S*|video|appointment) $`)
	// reNoInvitation: a sentence that mentions an offer or an interview, but not for the reader now.
	reNoInvitation = regexp.MustCompile(` (?:can|could) only | only (?:\S+ )?(?:candidates|applicants|those|people) | (?:we|i) (?:may|might) `)
	reForJob       = regexp.MustCompile(`^ (?:for|to|as|in|at|with) `)
	reTriedBefore  = regexp.MustCompile(` (?:attempts?|upload|submission|transfer|payment|calls?) (?:\S+ ){0,5}?(?:of|about|regarding|for|with|to)$| (?:submitt|upload|complet|send|process|sav)ing$| to (?:submit|upload|complete|send|process|save)$`)
	// reWhenSo: general terms, not the news.
	reWhenSo = regexp.MustCompile(` (?:in the event|in (?:the )?case|unless|means?|why|assume|(?:not|t) (?:\S+ )?(?:contacted|heard|hear)|(?:hear|heard|receive|received) nothing|(?:no|receive no) (?:reply|response|answer|contact|communication)|(?:if|where|should) (?:you|we) (?:\S+ ){0,2}(?:not|t) (?:\S+ ){0,2}?(?:invited|shortlisted|contact|in touch|get|got|receive|reply|respond|write|call|called)) | where $`)
	// The same in Turkish: "30 gün içinde dönüş yapılmazsa ...", "dönüş yapılmayan başvurular".
	reWhenSoTR  = regexp.MustCompile(` (?:(?:donus|haber|yanit|cevap|bilgi|iletisim\S*) (?:\S+ ){0,3}?|(?:size|sizi|sizinle|tarafiniza) (?:\S+ )?(?:ulas|ara|don|gec|yaz))\S*(?:m[ae]z(?:s[ae]k?|s[ae]niz)|m[ae]m[iu]ss[ae]|m[ae]y[ae]n (?:basvurular|aday)\S*|m[ae]d[iu]g\S* (?:basvurular|aday)\S*) `)
	reClauseEnd = regexp.MustCompile(` (?:but|however|so (?:i|we)) `)
	// An earlier refusal, named in a mail about something new. "In the last round" is a
	// stage of this one.
	reEarlierOne = regexp.MustCompile(` your (?:previous|earlier|last|first|former|other) applications? (?:\S+ ){0,8}$`)
	reLastTime   = regexp.MustCompile(` (?:last (?:time|year)|previously) (?:when )?(?:you |your application (?:\S+ ){0,4})$`)
	reBackThen   = regexp.MustCompile(`^(?:last (?:time|year)|previously|in (?:(?:january|february|march|april|may|june|july|august|september|october|november|december) )?20\d\d|(?:in|with|for) (?:a|an|your|the) (?:previous|earlier|last|past)) `)
	reThisStage  = regexp.MustCompile(`^(?:in|with|for) (?:your|the) \S+ (?:\S+ )?(?:rounds?|stage|step|interview|phase|assessment|test|part) `)
	reSurvey     = regexp.MustCompile(` (?:tell us|survey|feedback|rate|how did) (?:\S+ )*even (?:though|if) you $`)
	// reGeneral: how the process goes, not what was decided.
	reGeneral = regexp.MustCompile(` (?:candidates|applicants|those) (?:who|that) (?:are|were|have) not (?:been )?(?:selected|shortlisted|chosen|successful) ` +
		`| (?:selected|shortlisted|successful|suitable) (?:candidates|applicants) will be (?:invited|contacted) ` +
		`| if (?:you|your application) (?:were|are|was|is|have been|has been) (?:rejected|unsuccessful|not selected|not shortlisted|not successful) ` +
		`| (?:may|might) (?:contact|call|reach out to|get in touch with) you (?:to|for) | (?:not|cannot|t) (?:guarantee|promise|constitute) `)
	// reNotYet, before a decision: "until the position", "if we decide to".
	reNotYet = regexp.MustCompile(` (?:if|should (?:you|your|we|the)|in case|whether|otherwise)(?: \S+){0,5}$` +
		`| (?:until|once|when|before|after)(?: (?:the|this|that|our|each|a|any)(?: \S+)?|(?: (?:we|you|to|have|are|were|decide|decided))*)$`)
	reNotRejectedTR = regexp.MustCompile(`^ reddedilme(?:di|mis\S*|z|den) `)
	reDenied        = regexp.MustCompile(` (?:not|t) (?:(?:been|yet|be) )*reject\S*(?: your application)? $`)
	reThing         = regexp.MustCompile(` (?:photo|picture|document|file|upload|payment|date|time|claim|(?:leave|holiday) request)(?: for (?:\S+ )?\S+)?(?: (?:you \S+|was|were|has|have|been|is|automatically))*$| (?:fotograf|belge|evrak|dosya|odeme)\S*$`)
	reWholeFile     = regexp.MustCompile(` your application (?:for|file) | basvuru dosya\S*$`)
	reWouldBe       = regexp.MustCompile(` (?:will|may|might|can|could|would) be$`)
	reIfTold        = regexp.MustCompile(` (?:if|whether) `)
	reThenTold      = regexp.MustCompile(`^.* (?:will|ll) (?:let you know|inform you|tell you|notify you|contact you|be in touch) `)
	// reOthers, before a decision: it is about whoever is not selected.
	reOthers = regexp.MustCompile(` (?:\S+ )?(?:candidates|applicants|applications|those)(?: (?:who|that|whose|not|without)(?: \S+)*?)?(?: (?:are|were|have))?$`)
	reReader = regexp.MustCompile(` (?:you|your|yours|we)(?: |$)`)
	// "belgeleriniz tamamlanmadan", "teklifi kabul etmezseniz"
	reTheirDocsTR = regexp.MustCompile(` \S{4,}m[ae]d[ae]n(?: \S+)?$| \S+s[ae]niz(?: \S+){0,3}$`)
	reIfRightTR   = regexp.MustCompile(`^(?: \S+){0,2} (?:durumunda|halinde|takdirde) `)
	// "If you do not accept by Friday, we will move forward with other candidates."
	reOtherWord  = regexp.MustCompile(`other (?:candidate|applicant|profile)`)
	reIfOther    = regexp.MustCompile(` (?:if|should|otherwise) .*$`)
	reOtherLater = regexp.MustCompile(` (?:will|ll|have to|need to|may|might|could) .*other (?:candidate|applicant)`)
	// reFirm: an offer or invitation beside which "the previous opening has been
	// filled" is about another job.
	reFirm         = regexp.MustCompile(` davet ed(?:iyoruz|eriz) | davetlisiniz | teklif\S* (?:\S+ )?(?:ekte\S*|iletiyoruz|sunuyoruz) `)
	sideWords      = []string{"survey", "anket", "feedback", "community", "discount", "training"} // no invitation to the job
	reContrast     = regexp.MustCompile(` (?:but|so|however|instead|ancak|fakat|ama|nedenle|yuzden) `)
	reIfNegativeTR = regexp.MustCompile(` (?:olumsuz(?: (?:sonuclan|degerlendiril|ol)\S*)?|reddedil\S*) (?:\S+ )?(?:durumunda|halinde|takdirde) | (?:olumsuz (?:sonuclan|degerlendiril|ol)|reddedil)\S*[iu]rs[ea] `)
	// reMissing: the process waits for something from the candidate.
	reMissing = regexp.MustCompile(` (?:until|unless|without) | if (?:you|we) (?:\S+ )?(?:not|t|cannot|fail) `)
	// reNoNews: "if you have not heard from us within three weeks ...".
	reNoNews = regexp.MustCompile(` (?:not|t) (?:hear|heard|receive|received|been contacted) | (?:donus|haber|yanit|cevap) (?:al(?:ma|amaz)|yapilma|verilme)\S* | iletisime gecilme\S* `)

	// A negated offer or invitation is a rejection.
	reNegated = regexp.MustCompile(` teklif\S*(?: \S+){0,2} (?:sun|yap|ver|ilet)(?:amiyoruz|emiyoruz|amayacagiz|emeyecegiz|amayacagimiz|emeyecegimiz|amadik|emedik)` +
		`| davet ed(?:emiyoruz|emeyecegiz|emeyecegimiz|emedik|ilmediniz|ilmeyeceksiniz)`)
)

// offeredTR: the offer was made.
const offeredTR = `(?:yaptik|sunduk|ettik|verdik|ilettik|yapildi|sunuldu|iletildi|yapilmistir|sunulmustur|iletilmistir|tamamladik|tamamlandi)`

// notEveryone reports a sentence about applicants in general that is not the
// decision on this one.
func notEveryone(n string) bool {
	if has(n, rejectStrong) {
		return false
	}
	if reNotEveryoneTR.MatchString(n) {
		return !strings.Contains(n, " teklif") && !reAddressedTR.MatchString(n)
	}
	if reEveryMail.MatchString(n) && !strings.Contains(n, " you ") && !strings.Contains(n, " your ") {
		return true
	}
	if !reNotEveryone.MatchString(n) {
		return false
	}
	n = reWillContact.ReplaceAllString(n, " ")
	return !strings.Contains(n, " you ") && !strings.Contains(n, " your ") &&
		!(has(n, rejectSoft) && strings.Contains(n, " offer"))
}

// signals is what signalText finds in a message.
type signals struct {
	norm         string
	negated      bool   // a declined offer or invitation
	positive     bool   // a real offer or invitation
	softDecision bool   // "unfortunately" about the application itself
	softLeftOut  bool   // "unfortunately" in a sentence that was left out
	gives        string // norm without the sentences that only speak of a possible invitation or offer
	meets        bool   // asks the reader for a meeting, without the word "interview"
	mayInvite    bool   // names an invitation to the reader, in whatever words
	jobGone      bool   // the job itself was cancelled, closed or filled
	softOwn      bool   // "unfortunately" in a sentence about more than a day or a delay
	clash        bool   // the job went another way, yet the reader is asked for a meeting
}

// Rejections in general terms: a verb about going on with this applicant and
// its negation, the choice of somebody else, or the end of the job. verdict
// sorts out those that are only possible.
const (
	negTR = `(?:[ea]m[iu]yoruz|[ea]m[ea]yece\S*|[ea]m[ea]yaca\S*|[ea]medik|[ea]madik|[ea]m[ea]mekte\S*|[ea]m[ea]makta\S*|[ea]m[ea]mis\S*|m[iu]yoruz|m[ea]yece\S*|m[ea]yaca\S*|m[ea]di\S*|m[ea]mis\S*|m[ea]m[ea](?:y[ea])? karar\S*)`
	jobEN = `(?:positions?|role|vacancy|job|opening|post)`
	jobTR = `(?:pozisyon|kadro)`
)

var (
	reTurnedDown = regexp.MustCompile(` (?:decided|decision|chosen|opted) (?:\S+ )?(?:to )?not (?:to )?(?:move|proceed|continue|progress|pursue|advance|go|take) ` +
		`| (?:decided|chosen|chose|opted|elected|going|moving|proceeding) (?:\S+ ){0,4}(?:with|on|appoint|hire|select) (?:others|(?:an)?other (?:\S+ )?(?:candidate|applicant|profile|person|people|finalist|developer|engineer|intern)\S*|someone (?:who|with|else)|(?:a|the) (?:candidate|applicant) (?:who|whose|with|that (?:has|had|is|was|better|more))) ` +
		`| (?:not|t) (?:be )?taking (?:things|this|it|your \S+) (?:any )?further | not (?:be )?(?:the|a) (?:right|good|best|strong) (?:fit|match) | clos(?:e|ing) your application ` +
		`| (?:have|are) no (?:\S+ )?(?:vacancies|openings) ` +
		`| (?:sizinle|sizi|size|surec\S*) (?:\S+ ){0,6}(?:ilerle|ilerley|ilerlet|devam ed|devam et|dahil ed|dahil et|tasiy|firsati bul)` + negTR + ` ` +
		`| basvurunuz\S* (?:\S+ ){0,6}(?:kabul ed|kabul edil|onaylan|degerlendir|degerlendiril)` + negTR + ` ` +
		`| olumlu (?:bir )?(?:geri )?(?:\S+ )?(?:degerlendir|degerlendiril|sonuclan|ver|yap|devam ed|devam edil|ilerle)` + negTR + ` ` +
		`| olumsuz (?:bir )?(?:karar (?:al|ver)\S*|donus yapmak|degerlendirildi|degerlendirilmis\S*|sonuclandi) | (?:sonucu|sonucunuz|durumu) olumsuz ` +
		`| (?:basvurunuz|profiliniz|ozgecmisiniz)\S* (?:\S+ ){0,6}uygun (?:bulmadik|bulamadik|bulunmadi|bulunmamis\S*|gormedik|gorulmedi|gorulmemis\S*) ` +
		`| (?:hak kazan|basarili ol|yer al)[ea]?m[ea]di(?:niz|giniz\S*) | uygun (?:\S+ )?pozisyon\S* (?:bulunma(?:maktadir|di|mis\S*)|yok) ` +
		`| (?:basvurunuz\S*|surec\S*) (?:\S+ ){0,3}sonlandir(?:iyoruz|dik|ildi|ilmistir) ` +
		`| (?:baska|diger|farkli|deneyimli|kidemli) (?:bir )?(?:aday|arkadas|kisi|isim)\S* (?:\S+ ){0,3}(?:karar\S*|yana|devam ediyoruz|ilerliyoruz|anlastik) | ortusen aday\S* (?:\S+ ){0,2}(?:karar\S*|devam ediyoruz|ilerliyoruz) `)
	reJobGone = regexp.MustCompile(` ` + jobEN + ` (?:(?:of|for|as) (?:\S+ ){1,5})?(?:has|have) (?:now |already |since |been )*(?:filled|cancell?ed|withdrawn) ` +
		`| (?:filled|cancell?ed|withdrawn) (?:the|this|our) (?:\S+ ){0,4}` + jobEN + ` ` +
		`| ` + jobTR + `\S* (?:\S+ ){0,3}(?:doldurduk|dolduruldu|doldurulmustur|doldu|dolmustur|kapandi|kapanmistir|kapatildi|kapatilmistir|iptal ettik|iptal edildi|iptal edilmistir|durduruldu|durdurulmustur|tamamladik|tamamlamis) `)
	// reWillThen, before a decision: "if the position is filled, we will ..."
	reWillThen = regexp.MustCompile(` (?:if|should|once|when) .* (?:will|ll)(?: \S+)?$`)
	// reStill: not yet, something is missing, or a question.
	reStill = regexp.MustCompile(` (?:mi|mu|henuz|yet|olmadan|eksik\S*|evrak\S*|belge\S*|documents?|missing) `)

	// reOtherOffer: an offer of another employer, or one to another candidate.
	reOtherOffer = regexp.MustCompile(` (?:other|another|competing|fake) (?:job )?offers? | sahte (?:is )?teklif\S* | (?:job )?offer (?:\S+ ){0,3}from (?:the |an)?other (?:company|employer|firm) | (?:baska|diger) (?:bir )?(?:(?:firma|sirket|kurum)\S* (?:\S+ ){0,2})?(?:is )?teklif\S* | adaya (?:\S+ ){0,2}teklif\S* | offer(?:ed)? (?:\S+ ){0,6}to (?:our|the) (?:preferred|first|chosen|top|selected) (?:candidate|applicant|choice) `)
	// reTheyOffer: a client of the agency offers ("rekabetçi maaş teklif etmektedir"),
	// unless it is "size ... teklif etmektedir".
	reTheyOffer = regexp.MustCompile(` teklif e(?:tmektedir|tmekteler|diyor|diyorlar) `)
	reToReader  = regexp.MustCompile(` size (?:[^u]|u[^y])| sizi `)
	reStillOpen = regexp.MustCompile(` still (?:in progress|under review|being (?:considered|reviewed)|in the running) `)
	// reNoTime: the interview is not arranged yet.
	reNoTime = regexp.MustCompile(` (?:not|cannot|unable|t) (?:(?:yet|able|to|be|currently) )*(?:confirm|schedule|arrange) (?:\S+ ){0,3}interview `)

	// reDay: "unfortunately I can't make Thursday" is about the meeting,
	// "unfortunately this takes two weeks" about the process.
	reDay = regexp.MustCompile(` (?:(?:mon|tues|wednes|thurs|fri|satur|sun)days?|today|tomorrow|bugun\S*|yarin\S*|pazartesi\S*|sali|carsamba\S*|persembe\S*|cuma\S*|weeks?|days|longer|delay\S*|hafta\S*|gun|gunu|gunler\S*|gecik\S*) `)

	// reSoftNo: what follows "unfortunately" says no to this applicant, or that
	// the job is gone. Anything else ("... your interview will be in room 5",
	// "... our portal is down", "... we saw your mail only now") decides nothing.
	reSoftNo = regexp.MustCompile(` (?:regret to|sorry to inform|uzulerek) ` +
		`| (?:you|your (?:application|candidacy|profile|cv|resume|background|experience|skills|qualifications|licence|license|\S+ (?:score|result|test))) (?:\S+ ){0,5}?(?:not|t|unsuccessful|below|declined|closed|lacks?) ` +
		`| (?:not|unable|cannot|t) (?:\S+ ){0,3}?(?:progress|proceed|consider|select|hire|hiring|filling|sponsor|taking|take you|take your|move you|moving|interview you|(?:invit(?:e|ing)|offer(?:ing)?|schedule|arrange) (?:you|an?|any|this|the|interviews?) (?:\S+ ){0,3}?(?:interview|stage|round|admission|place|position|role|job|post|contract|offer|employment)|have (?:an?|any) (?:\S+ )?(?:position|role|job|vacancy|opening)) ` +
		`| (?:no from us|answer is no|(?:is|s) a no|(?:not|t) a yes|bad news|(?:not|t) (?:\S+ ){0,3}?(?:(?:good|better) news|positive)|feedback (?:\S+ ){0,6}?(?:not|t) (?:very |so |that |as )?good|no longer (?:hiring|open|available|vacant)|hiring plans|(?:paused|stopped|frozen) hiring|not the|say(?:ing)? no to|turn(?:ed)? down|looking for (?:more|someone|people|an? (?:\S+ )*?(?:candidate|person|with|who))|need (?:an?|someone|people) (?:\S+ )*(?:with|who)|only (?:candidates|applicants)|overqualified|fully staffed|under ?qualified) ` +
		`| (?:not|t) (?:\S+ ){0,6}?(?:fit|(?:an?|the) (?:\S+ )?match|match (?:for|with|our|what|this|the (?:role|job|position|profile|requirements|criteria))|work out) | only open to (?:\S+ ){1,4}$| missed out | too (?:low|high|far) (?:for|from) | pass(?:ed)? on your | end(?:ing|ed)? your (?:application|candidacy) | yours (?:was|has|is|did) not | application (?:\S+ ){0,9}?declined ` +
		`| (?:no|(?:not|t) have any) (?:\S+ ){0,3}?(?:positions|roles|jobs|vacancies|openings) | (?:places|positions) (?:are|have been) (?:\S+ )?(?:taken|filled) | filled (?:all|the|this) ` +
		`| recruitment (?:\S+ ){0,6}?(?:stopped|cancelled|on hold|paused|closed|ended) | (?:deadline|closing date) (?:\S+ ){0,4}?(?:has|is|was) (?:\S+ )?(?:passed|over) | after the (?:closing date|deadline) ` +
		`| (?:(?:other|another|others|better|stronger|successful|suitable) (?:\S+ ){0,3}?|more (?:\S+ ){1,3}?)(?:candidates?|applicants?|applications?|person|people) | (?:candidates|applicants) who (?:are|have) | (?:someone|somebody) (?:else|more|with|who|for|better) | (?:offer|giv)\S* (?:\S+ ){0,3}to (?:someone|somebody) | yours (?:\S+ ){0,3}?(?:further|unsuccessful) ` +
		`| (?:found|chosen|chose|picked|on|appoint|appointed|hire|hired|recruited) (?:someone|somebody|an? (?:\S+ )?(?:candidate|applicant)) | (?:go|going|went|gone|ahead|forward|proceed\S*|continu\S*|progress\S*) with (?:someone|somebody|an? (?:candidate|applicant)) | (?:have|has) (?:already |now )?(?:just )?(?:appointed|recruited|hired) ` +
		`| (?:different|another|other|internal) (?:candidate|applicant|finalist|colleague|direction) ` +
		`| (?:positions?|role|vacancy|job|opening|post|places?) (?:\S+ ){0,5}?(?:filled|closed|taken|gone|given|went|go to|not going ahead|on hold|cancell?ed|withdrawn|(?:requires?|needs?) (?:an?|more|at least|someone|\S+ years)) | (?:require|need) \S+ years | clos(?:e|ed|ing) (?:this|the) (?:role|position|vacancy|job|post) ` +
		`| (?:degerlendir|degerlendirmeye al|ilerle|ilerley|devam ed|cagir|calis|ise al|planlay|olumlu (?:\S+ ){0,2}ver|sonuclandir|kabul ed|alim\S* yap|tercih ed|davet ed|teklif ed|istihdam ed|sec|tasi|dusun|onayla|ise (?:al|baslat)|listeye al|kimseyi al|pozisyona (?:\S+ )?al|sizi (?:\S+ )?al|pozisyon\S* ver|ekibimize kat)\S*?` + negTR + ` | alim\S* (?:\S+ )?(?:tamamla|durdur|kapat|yok|bulunm|sona er)\S* ` +
		`| (?:yeterli|uygun|basarili|olumlu|karsila\S*|uy\S*|esles\S*|gec\S*) ?(?:degil\S*|olmadi\S*|cikmadi\S*|bulunm\S*|gorulm\S*|(?:bul|gor)(?:m[ea]m[ea]kt[ea]\S*|` + negTR + `)|sonuclanm\S*) | \S*(?:gecem|gecilem|secilem|eslesm|uymu|uymad|karsilam|hak kazanam|basarili olam|ortusm|elen(?:di|mis)|yetersiz|basarisiz|askiya al)\S* | olumsuz\S* | ret (?:cevab|karar)\S* | yer kalmadi | kadro(?:muz|lar\S*)? (?:(?:su an\S* (?:icin )?|simdilik )?tam (?:$|[^gz])|(?:\S+ ){1,2}tam (?:$|oldu))| (?:tecrube|deneyim|ehliyet)\S* sart\S* | (?:birine|biri|adaya) ihtiyac\S* | barajin altinda | yer alm?[ia]\S* ` +
		`| (?:deneyim|tecrube|nitelik|sart|kosul|kriter|yetkinlik)\S* (?:\S+ ){0,4}?(?:yok\S*|bulunmu\S*|bulunma\S*|sahip degil\S*|tasimi\S*|tasima\S*|saglami\S*|saglama\S*) | siz (?:degil\S*|olmad\S*) | bu (?:sefer|kez|defa) olmadi ` +
		`| (?:liste|asama|tur)\S* (?:\S+ )?(?:kal(?:ma|ama)|alinma)di\S* | (?:adayli|surec)\S* (?:\S+ ){0,2}(?:sona er|son bul|tamamlanmis)\S* | (?:acik|bos|uygun) (?:\S+ )?(?:pozisyon|kadro)\S* (?:\S+ )?(?:yok|bulunm)\S* | (?:personel|eleman) ihtiyac\S* (?:yok|bulunm|kalma)\S* ` +
		`| (?:eleman|personel|aday(?:la)?) (?:\S+ )?(?:aldik|bulduk|alindi|belirlendi|anlastik) | ise (?:aldik|alindi) | (?:bir )?baskas\S* | (?:kadro|pozisyon|ilan)\S* (?:\S+ )?(?:dolu|tamamlan(?:di|mis\S*)|mevcut degil\S*|aktif degil\S*) | (?:tecrubeli|deneyimli|mezun\S*|tecrube|deneyim|birini|eleman|personel) ariyoruz | (?:suresi|tarihi) (?:\S+ )?(?:doldu|dolmus\S*|gecti|gecmis\S*|sona er\S*) ` +
		`| (?:baska|farkli|diger|daha \S+) (?:bir )?(?:aday|arkadas|kisi|isim|profil|birini|biriyle)\S* | (?:pozisyon|kadro|kontenjan|ilan)\S* (?:\S+ ){0,5}(?:doldu\S*|dolmus\S*|kapan\S*|kapat\S*|iptal\S*|durdur\S*) `)
	// reFarewell: a message that takes leave says no in whatever words, unless
	// something is still to come (reGoesOn). "Thank you for your interest" and
	// a plain "Good luck!" or "Kolay gelsin" also end mails about a delay, a test or a document.
	reFarewell = regexp.MustCompile(` (?:wish you (?:\S+ ){0,4}(?:best|luck|success|well)|best of luck|good luck (?:with|in|for) (?:your|the) (?:\S+ )?(?:search|hunt|career|future|applications)|(?:will|ll) (?:keep|retain) your|on file|future (?:vacancies|roles|positions|opportunities|openings)) ` +
		`| (?:basarilar|yolunuz acik|(?:ozgecmis|cv|basvuru)\S* (?:\S+ ){0,3}(?:sakla|havuz)|ileride acilacak|havuzumuz)`)
	reGoesOn = regexp.MustCompile(` please (?:\S+ )?(?:send|complete|bring|use|add|upload|write|call|reply|confirm|wait) | (?:we|i|he|she|they|you) (?:will|ll) (?:\S+ )?(?:send|write|come|get|call|ring|meet|wait|hear|know|receive) | (?:will|ll) have it | still (?:yours|open) | instead | until then | (?:with|to) your application | takes over ` +
		`| (?:donecegiz|bildirecegiz|yazacagiz|iletecegiz|arayacagiz|\S+(?:m[ae]niz[ia]?|[ae]bilirsiniz)|misiniz|bekliyoruz) (?:\S+ ){0,3}$`)
	// reEvent: a test, a visit or a first day is still ahead.
	reEvent    = regexp.MustCompile(` (?:tests?|exam|interviews?|assessment|starts?|sinav\S*|mulakat\S*|baslangic|dosya\S*) `)
	reQuestion = regexp.MustCompile(`\?(?:\s|$)`)
	// reDetail: what may carry such words and is still no decision. reSmall:
	// things around a visit, unless the sentence also names the application.
	reDetail = regexp.MustCompile(` (?:cv|resume|ozgecmis\S*|dosya\S*|files?|attachments?|documents?|belge\S*|evrak\S*|form\S*) (?:\S+ ){0,8}(?:eksik\S*|missing|blank|corrupt\S*|not (?:be )?(?:open\S*|read|attached|included)|acilm\S*|acilam\S*|okunm\S*|okunam\S*) ` +
		`| slot | more time | incomplete | until (?:we|you) (?:\S+ )?(?:receiv|get|got|sen[dt]|provid|complet|upload)\S* | running late | saat \d+ | not (?:include|contain) | you (?:did not|didn t) (?:turn up|show up|attend|come) (?:\S+ ){0,6}$| (?:yukle|kayd|kayit)\S* (?:\S+ )?(?:basarisiz|yetersiz) | (?:test|sinav|baglanti)\S* (?:\S+ )?sure\S* | references? (?:\S+ ){0,5}(?:answer|answered|respond|responded|replied) | needs? (?:\S+ ){0,3}documents? | i (?:am|m) not the | uzaktan calis\S* | not (?:be )?(?:saved|submitted|received|completed?|arrive|reach (?:us|you|me|them)|remote|finished|been (?:saved|submitted|received|reviewed|completed|processed)) | (?:tell|say|know|confirm) (?:\S+ ){0,2}(?:whether|who) | yet | henuz | you (?:can(?:not| t)|must not) (?:skip|start|change|use|bring) `)
	// reAnyway: a no to the reader is one beside such a detail too.
	reAnyway = regexp.MustCompile(` (?:not|unable|cannot|t) (?:\S+ ){0,3}?(?:consider|progress|select|hire) (?:you|it|your application) | (?:you|your (?:experience|skills|profile)) (?:are|is|do|does) not yet (?:\S+ ){0,5}(?:ready for|level|experience|skills|qualifications) ` +
		`| olumsuz(?:dur)? $| olumsuz (?:sonuc|deger)\S* | sizi (?:\S+ )?(?:tercih ed|sec|davet ed|ise al)\S*?` + negTR + ` | yeterli (?:\S+ )?(?:deneyim|tecrube)\S* | basvurunuz\S* (?:\S+ )?(?:kabul edil|degerlendirmeye alin)m[ea](?:di|mis\S*) `)
	reSmall = regexp.MustCompile(` (?:parking|car park|otopark\S*|lift|stairs|(?:cannot|unable to|not be able to|t) (?:join|attend)|katilam(?:ayacak|iyor)|katilamadiniz|we missed you|travel|expenses|masraf\S*|lunch|baglanti\S*|accommodation|link\S*) `)

	// reMeet: the employer wants to meet or call the reader now.
	reMeet = regexp.MustCompile(` (?:would like|d like|would love|d love|want|happy|pleased|delighted) to (?:invite you|schedule|arrange|set up|meet you|speak (?:to|with) you|talk (?:to|with) you|chat with you|have you in|move forward with) (?:\S+ ){0,8}?(?:interview|call|chat|conversation|round|assessment (?:centre|center)|discuss) ` +
		`| (?:have|ve) been (?:selected|chosen|shortlisted) for (?:the )?(?:next|first|second|final) (?:round|stage|interview) ` +
		`| please (?:choose|pick|select|book) an? (?:\S+ ){0,3}(?:time|slot) (?:\S+ ){0,4}interview | please (?:choose|pick|select|book) an? (?:\S+ )?interview (?:time|slot) ` +
		`| like you to come in for (?:\S+ ){0,2}interview ` +
		`| (?:sizi|sizinle) (?:\S+ ){0,8}(?:gorusme\S*|gorusmek|gorusmesi\S*|mulakat\S*|tanismak) (?:\S+ ){0,3}(?:isteriz|istiyoruz|isterim|istiyorum|bekliyoruz|bekleriz) ` +
		`| (?:sizi|sizinle) (?:\S+ ){0,8}(?:gorusme|mulakat)\S* (?:\S+ ){0,6}davet (?:ediyoruz|ederiz|etmek ist\S*) | gorusme\S* (?:\S+ )?(?:icin )?sizi (?:\S+ ){0,3}(?:davet ediyoruz|bekliyoruz) `)
	// ... but not about feedback, an event or another time.
	reMeetOther = regexp.MustCompile(` (?:feedback|geri bildirim\S*|survey|anket\S*|webinar\S*|future|ileride|gelecekte|tekrar|yeniden|again|fuar\S*|etkinlig?\S*|seminer\S*|kariyer gun\S*|open day|career day|test\S*) `)
	reMayInvite = regexp.MustCompile(` invit(?:e|ing) you | you are invited | (?:sizi|size) (?:\S+ )*davet| davet ediyoruz `)

	// reThird: other people get the invitation; reReached: the reader does.
	reThird   = regexp.MustCompile(` (?:candidates|applicants|adaylar\S*) `)
	reReached = regexp.MustCompile(` (?:invite you|you (?:are|re|have been|ve been)|offer you|sizi|sizinle|size|\S+(?:iniz|unuz)) `)
	reWeighs  = regexp.MustCompile(` (?:if|whether|should|once|when) (?:we (?:would|d|do|decide|wish|want|like|think|feel|believe|choose|move)|(?:you|you re|you are|you have been|you ve been|you were) (?:\S+ )?(?:invited|selected|shortlisted|chosen|successful)) `)
	reStages  = regexp.MustCompile(` (?:process|stages?|steps?|surec\S*|asama\S*|adim\S*) `)
	reStage   = regexp.MustCompile(` (?:interviews?|mulakat\S*|offer|teklif\S*|test\S*|review|inceleme\S*|call|gorusme\S*|assessment|degerlendirme|case study|vaka)`)
)

// tentative reports a sentence about how an invitation or offer may come
// about: other candidates get it, it depends on a decision, or it is one stage
// in a list. It moves no job.
func tentative(n string) bool {
	return reThird.MatchString(n) && !reReached.MatchString(n) || (reOtherOffer.MatchString(n) || reTheyOffer.MatchString(n) && !reToReader.MatchString(n) || reNoTime.MatchString(n)) && !reGivesNow.MatchString(n) || reWeighs.MatchString(n) ||
		reStages.MatchString(n) && len(reStage.FindAllString(n, 3)) == 3 && !has(n, invitesNow)
}

// reOfferToCome: the offer is being prepared, waits for something or is somebody
// else's. In group 1 stands what is sent instead of it.
var reOfferToCome = regexp.MustCompile(` teklif\S* ((?:\S+ ){0,2})(?:hazirla|ilet|gonder|paylas|sun|yap|olustur)\S*(?:ece[gk]|aca[gk])\S* ` +
	`| teklif\S* (?:\S+ ){0,2}hazirla(?:niyor|nmakta|maktayiz)\S* | teklif\S* (?:\S+ ){0,2}hazirliyoruz | teklif (?:asama|surec)\S* ` +
	`| teklif\S* (?:\S+ )?onay (?:asama|surec)\S* | teklif\S* (?:\S+ ){0,4}(?:ilet|gonder|sun|paylas|yap)m\S*[iu] (?:\S+ )?(?:planl|hedefl|dusun)\S* ` +
	`| (?:once|after|when|before|as soon as|upon|following) (?:\S+ )*(?:will|ll) (?:\S+ )?(?:send|prepare|make|issue|extend|draft) (?:\S+ ){0,4}offer ` +
	`| offer (?:letter )?is (?:\S+ )?being | (?:candidate|applicant) (?:declines|withdraws|refuses|does not accept) (?:\S+ )*offer you | has been offered `)

// reBeforeOffer: "teklif aşamasına geçmeden sizinle görüşmek istiyoruz" is about
// the interview.
var reBeforeOffer = regexp.MustCompile(` teklif (?:asama|surec)\S* (?:gecmeden|gecilmeden|oncesi\S*)(?: once)? `)

// reOfferMail: the letter follows. Beside congratulations it follows an offer.
var reOfferMail = regexp.MustCompile(` (?:will|ll) (?:\S+ ){0,2}(?:send|receive|get|share|issue|email) (?:\S+ ){0,4}offer (?:letter )?`)

// reMadeOffer: the mail gives the job, whatever letter follows.
var reMadeOffer = regexp.MustCompile(` (?:congratulations|congrats|tebrik\S*|you (?:\S+ )?got the job|you (?:have been|ve been) (?:hired|selected for the (?:\S+ )?(?:position|role|job))|welcome to the team) `)

// reOfferToJoin: "happy to offer you the opportunity to join our team", but not
// for a day on trial. What follows "as a nurse" are the hours of the job.
var (
	reOfferToJoin = regexp.MustCompile(` (?:pleased|happy|delighted|thrilled|excited|glad) to (?:offer you|extend(?: to)?(?: you)?) (?:the|an|this) (?:\S+ )?(?:opportunity|chance) to join (?:(?:our|the) (?:\S+ )?team|\S+ (?:\S+ )?as) (.*)$`)
	reAsAJob      = regexp.MustCompile(`(?:^| )as (?:an?|our|the) .*$`)
	reForADay     = regexp.MustCompile(`(?:^| )(?:for|at|on|during) (?:(?:\S+ ){0,3}(?:interviews?|trials?|assessments?|events?|call|webinar)|(?:an?|one|the|our) (?:\S+ )?(?:day|shift)|(?:two|three|\d|a few|a couple of) (?:\S+ )?(?:days|shifts)(?: (?:next|this|in|on|from|at|to)|$))(?: |$)`)
	// Behind the job only the trial itself tells: "for our events team", "on call".
	reForATrial = regexp.MustCompile(` as (?:\S+ )+?(?:for|at|on|during) (?:\S+ ){0,3}?(?:interviews?|(?:trial|taster|assessment) (?:shift|day|session)s?) `)
	// In group 1 stands the article, in 2 the kind of the trial, in 4 the word behind it: see onTrial.
	reATrial = regexp.MustCompile(` as (?:\S+ )+?(?:for|at|on|during) (an?|our|your) ((?:\S+ ){0,3}?)(trial|assessment) (\S*)((?: \S+){0,2})`)
	// reWorkTrial: a trial or an assessment that is the work, or a job on trial.
	reWorkTrial = regexp.MustCompile(`\b(?:clinical|medical|drug|research|field|vaccine|cancer|phase \S+|impact|environmental|months?) (?:trial|assessment)|(?:trial|assessment) (?:basis|period|unit|ward|team|clinic|service)|assessment (?:and|centre and)`)
)

// reTrialGroup: "our trial preparation team", "a risk assessment company".
var reTrialGroup = regexp.MustCompile(`^(?:teams?|groups?|programmes?|programs?|projects?|units?|departments?|divisions?|clinics?|services?|office|wards?|labs?|laborator(?:y|ies)|studies|contracts?|company|firm|business|sites?|operations|practice|platforms?|products?)$`)

var reTrialEmployer = regexp.MustCompile(`\b(?:company|firm|business|teams?|units?|departments?|groups?|sites?|office)\b`)

var reTrialEnds = regexp.MustCompile(`^(?:with|at|in|on|from|for|next|this|tomorrow|today|before|after|to|and|days?|weeks?|shifts?|sessions?|cent(?:re|er)|starting|(?:mon|tues|wednes|thurs|fri|satur|sun)day)$`)

// trialGroup reports whether the words behind "trial" name a group before the
// sentence goes on: not "a trial week on site".
func trialGroup(words string) bool {
	for _, w := range strings.Fields(words) {
		if reTrialEnds.MatchString(w) {
			return false
		}
		if reTrialGroup.MatchString(w) {
			return true
		}
	}
	return false
}

// reGladOffer: glad to offer the job itself; in group 1 stands what else is given
// ("an interview", "an invitation").
var reGladOffer = regexp.MustCompile(` (?:pleased|happy|delighted|thrilled|excited|glad) to (?:extend|make|offer) ((?:\S+ ){0,6}?)(?:offer|position|role|job|employment|contract) `)

var reOtherGift = regexp.MustCompile(`(?:^| )(?:interviews?|invit\S*|assessment|test|call|chat|feedback|progress|place|slot|chance|opportunity) `)

// reOfferSent: the offer has left, or its approval is over.
var reOfferSent = regexp.MustCompile(` offer (?:letter )?is (?:\S+ )?being (?:\S+ )?(?:sent|issued|delivered|held|emailed|extended|made|presented|offered) | teklif\S* (?:\S+ )?onay surec\S* (?:\S+ )?(?:gecti|gecmistir|tamamlan(?:di|mistir)|bitti) `)

// onTrial: what follows "join our team" is "as a chef for a paid trial".
func onTrial(n string) bool {
	m := reATrial.FindStringSubmatch(n)
	if m == nil || reForATrial.MatchString(n) {
		return reForATrial.MatchString(n)
	}
	// "Our trial preparation team" is where the job is; "our trial on Monday" is a try-out.
	return !reWorkTrial.MatchString(m[2]+m[3]+" "+m[4]) && (m[1] == "your" || !trialGroup(m[4]+m[5]) ||
		// "A paid trial project" is a try-out, "a trial software company" is not.
		m[1] != "our" && m[3] == "trial" && !reTrialEmployer.MatchString(m[4]+m[5]))
}

func madeOffer(s string) bool {
	return slices.ContainsFunc(reSentenceEnd.Split(s, -1), func(sent string) bool {
		n := normWords(sent)
		if isConditional(n) {
			return false
		}
		if j := reOfferToJoin.FindStringSubmatch(n); j != nil && !reForADay.MatchString(reAsAJob.ReplaceAllString(j[1], " ")) && !onTrial(" "+j[1]) {
			return true
		}
		m := reGladOffer.FindStringSubmatch(n)
		return reMadeOffer.MatchString(n) || m != nil && !reOtherGift.MatchString(m[1])
	})
}

func offerToCome(n string, made bool) bool {
	if reMeet.MatchString(n) || interviewSignal(n) || reOfferSent.MatchString(n) {
		return false // "before the offer we would like to meet you on 5 January"
	}
	if !made && reOfferMail.MatchString(n) && !reGivesNow.MatchString(n) {
		return true
	}
	m := reOfferToCome.FindStringSubmatch(n)
	if m == nil || reGivesNow.MatchString(n) || reFirm.MatchString(n) {
		return false
	}
	return !hasWord(strings.Fields(m[1]), "var", "kabul", "sozlesme", "detay", "ekte") && !strings.Contains(n, " offered to you ")
}

// reInformal and formal turn "başvurun", "seninle" into the polite forms the
// rules are written in.
var reInformal = regexp.MustCompile(` (?:seninle|seni|sana|senin|basvurun|basvurunu|basvuruna|profilin|profilini)\b`)

func formal(n string) string {
	return reInformal.ReplaceAllStringFunc(n, func(w string) string {
		switch w {
		case " seninle":
			return " sizinle"
		case " seni":
			return " sizi"
		case " sana":
			return " size"
		case " senin":
			return " sizin"
		case " basvurunu", " profilini":
			return w + "zu"
		case " basvuruna":
			return " basvurunuza"
		}
		return w + "uz"
	})
}

// reDecisionWord: next to an offer "the position is not remote" is a detail,
// these are not. reTopicWord counts when only the subject names an interview or offer.
var reDecisionWord = regexp.MustCompile(` (?:basvur|your (?:application|candidacy|profile)|aday|(?:other|another|different|successful|suitable) (?:candidate|applicant)|profil|sizinle|(?:decided|chosen|able) not |you (?:are|were|have|did) not )`)
var reTopicWord = regexp.MustCompile(` (?:application|candidate|applicant|pozisyon|position|role |vacanc)`)

// verdict looks for the decision on this application in one sentence. decided:
// it is there. passed: it is there in words that may be about an earlier job.
// weak: see refusedWeak.
// open: its words are there, but about a condition, a later time
// or other candidates ("if you are not selected", "until the position is filled").
func verdict(n string) (decided, passed, open, weak bool) {
	n = strings.ReplaceAll(n, " olumsuz olan ", " ") // "sonucu olumsuz olan adaylarımız"
	if reIfNegativeTR.MatchString(n) {
		return false, false, true, false
	}
	later := reOfferLater.MatchString(n) && reOtherLater.MatchString(n)
	check := func(from, to int, found *bool) {
		before := n[:from]
		if reDenied.MatchString(n[:to]+" ") || reThing.MatchString(before) && !reWholeFile.MatchString(before) && strings.HasPrefix(strings.TrimSpace(n[from:to]), "re") {
			return // "your application has not been rejected", "your photo was rejected"
		}
		others := reOthers.FindString(before)
		if later || reNotYet.MatchString(before) || reIfTold.MatchString(before) && reThenTold.MatchString(n[to:]) || reWouldBe.MatchString(before) && strings.HasPrefix(n[from:], " reject") || reOtherWord.MatchString(n[from:to]) && reIfOther.MatchString(before) || others != "" && !reReader.MatchString(others) ||
			has(before+" ", conditionPhrases) || reWhenSoTR.MatchString(n[:to]+" ") || reTheirDocsTR.MatchString(before) || reIfRightTR.MatchString(n[to:]) {
			open = true
		} else {
			*found = true
		}
	}
	for _, a := range rejectStrong {
		if i := strings.Index(n, a); i >= 0 && !reNotRejectedTR.MatchString(n[i:]) {
			check(i, i+len(a), &decided)
		}
	}
	for _, m := range reUnsuccessful.FindAllStringIndex(n, -1) {
		// "have called you but have been": the verb is the last one.
		m[0] += lastVerb(n[m[0]:m[1]])
		switch who, from := unsuccessful(n[:m[0]+1], n[m[0]+1:m[1]], n[m[1]:]); who {
		case refusedGeneral:
			open = true
		case refusedDirect:
			check(from, m[1]-1, &decided)
		case refused:
			check(from, m[1]-1, &passed)
		case refusedWeak:
			check(from, m[1]-1, &weak)
		}
	}
	if loc := rePassedOver.FindStringIndex(n); loc != nil {
		if reOtherWord.MatchString(n[loc[0]:loc[1]]) || !reMissing.MatchString(n[loc[1]-1:]) {
			check(loc[0], loc[1]-1, &passed)
		}
	}
	for _, re := range []*regexp.Regexp{reTurnedDown, reJobGone} {
		if loc := re.FindStringIndex(n); loc != nil && !passed && !decided && !reStill.MatchString(n) && !reMissing.MatchString(n[loc[1]-1:]) {
			if reWillThen.MatchString(n[:loc[0]]) && !strings.HasPrefix(n[loc[0]:], " not ") {
				open = true
				continue
			}
			check(loc[0], loc[1]-1, &passed)
		}
	}
	weak = weak && !decided && !passed && !open
	return decided, passed, open && !decided && !passed, weak
}

// lastVerb is where the last form of have or be stands in s.
func lastVerb(s string) int {
	at := 0
	for i := range s {
		if s[i] == ' ' {
			if loc := reVerb.FindStringIndex(s[i:]); loc != nil && loc[0] == 0 {
				at = i
			}
		}
	}
	return at
}

const (
	notRefused     = iota // a call in vain, an earlier application, other candidates
	refusedGeneral        // "unless you hear from us ..."
	refused
	refusedWeak   // said of something near it ("it", "your interview"); an invitation in the mail outweighs it
	refusedDirect // "your application was unsuccessful", without words between
)

// notTheInterview: something else than the candidacy failed, such as a booking.
func notTheInterview(before string) bool {
	if m := reOfInterview.FindStringSubmatch(before); m != nil {
		head := reItsDetails.ReplaceAllString(" "+m[1], " ") // "booking", without "for Monday at 10:00"
		return reNotTheirs.MatchString(head) || reItsThing.MatchString(head)
	}
	return reNotTheirs.MatchString(before)
}

// inVain: a call, a mail or an upload is what did not work.
func inVain(s string) bool { return reInVain.MatchString(reWritingNow.ReplaceAllString(s, " ")) }

// unsuccessful tells who or what was, from the words before the verb: the reader, the
// application, or a call and an upload. from is where the words that say so begin.
func unsuccessful(before, verb, after string) (kind, from int) {
	w := strings.Fields(before)
	if len(w) == 0 || reInDoing.MatchString(after) {
		return notRefused, 0
	}
	last := w[len(w)-1]
	if strings.HasSuffix(last, "ly") && len(w) > 1 {
		last = w[len(w)-2] // "you sadly were"
	}
	kind, from = refused, len(before)-1
	start := from // of the subject: what stands before it may be a condition
	switch app := reApplication.FindAllStringIndex(before, -1); {
	case last == "you":
		if strings.HasPrefix(verb, "was") || strings.HasPrefix(verb, "has") || reTryingYou.MatchString(before) {
			return notRefused, 0 // "our attempt to reach you was"
		}
		start = strings.LastIndex(before, " you ")
		from = start
	case last == "i" || last == "we" || last == "who":
		return notRefused, 0
	case last == "but" || last == "and" || last == "which" || last == "that" || last == "however": // the subject stands before
		if len(app) == 0 && (last == "and" || last == "but") && (!reLongAgo.MatchString(before) || reThisTime.MatchString(after)) && (!reInDoingIt.MatchString(after) || reGetting.MatchString(after)) && !reTried.MatchString(before) {
			if app = reApplied.FindAllStringIndex(before, -1); len(app) > 0 { // "you interviewed well but were"
				kind = refusedWeak
			}
		}
		if len(app) == 0 || last != "which" && reTried.MatchString(before) {
			return notRefused, 0
		}
		start = app[len(app)-1][0]
	case len(app) > 0:
		at := app[len(app)-1]
		rest := before[at[1]-1:]
		if len(strings.Fields(rest)) > 20 || reOtherClause.MatchString(rest) || !reForJob.MatchString(rest) && reNotTheirs.MatchString(rest) || reTriedBefore.MatchString(before[:at[0]]) || last == "it" && inVain(before[:at[0]+1]) {
			return notRefused, 0
		}
		start, from = at[0], at[0]
		if last == "it" {
			kind = refusedWeak
		}
		if strings.TrimSpace(rest) == "" { // "your" tells the reader from other candidates
			kind, from = refusedDirect, at[0]+1+strings.Index(before[at[0]+1:], " ")
		}
	case notTheInterview(before) || reOtherClause.MatchString(before) || !strings.Contains(verb, " been ") && !strings.HasPrefix(verb, "been ") && !reCandidacy.MatchString(before):
		return notRefused, 0
	default:
		kind = refusedWeak
	}
	if (last != "you" || !reThisTime.MatchString(after)) && reEarlierOne.MatchString(before) || reLastTime.MatchString(before) || reBackThen.MatchString(after) && !reThisStage.MatchString(after) || reSurvey.MatchString(before) {
		return notRefused, 0
	}
	clause := before[:start+1]
	if c := reClauseEnd.FindAllStringIndex(clause, -1); len(c) > 0 {
		clause = clause[c[len(c)-1][1]-1:]
	}
	if reWhenSo.MatchString(clause) {
		return refusedGeneral, 0
	}
	return kind, from
}

// signalText normalizes a message sentence by sentence and leaves out
// boilerplate that mentions an outcome without reporting one: fraud warnings,
// "only shortlisted candidates ...", "if you need to cancel or reschedule ...",
// notification settings.
func signalText(s string) (sig signals) {
	negated := false
	kept := []string{" "}
	declined, tentativeAt := map[int]bool{}, map[int]bool{}
	later := false    // the job may go to somebody else after a date
	positive := false // a real offer or invitation in this message
	inText := false   // the same, not only in the subject
	softTopic := false
	passedOver, firm := false, false
	stillOpen, otherOffer := false, false
	made := madeOffer(s)
	goesOn := reGoesOn.MatchString(normWords(s)) || reQuestion.MatchString(s)
	farewell := reFarewell.MatchString(normWords(s)) && !goesOn
	weakNo, newChance := false, false
	before := ""
	for i, sent := range reSentenceEnd.Split(s, -1) {
		n := formal(normWords(sent))
		if reUnsuccessful.MatchString(n) && reApplication.MatchString(before) && !reTried.MatchString(before) && !strings.Contains(before, " upload") && !interviewSignal(before) && !reGivesNow.MatchString(before) {
			if m := reItWas.FindStringSubmatch(n); m != nil && !inVain(m[1]+" ") {
				n = m[1] + " your application " + m[2] + n[len(m[0]):]
			}
		}
		before = n
		if m := reBeforeOffer.ReplaceAllString(n, " "); m != n && (reMeet.MatchString(m) || interviewSignal(m)) {
			n = m
		}
		w := strings.Fields(n)
		if len(w) == 0 || isConditional(n) && reNoNews.MatchString(n) {
			continue
		}
		decided, passed, open, weak := verdict(n)
		newChance = newChance || reNewChance.MatchString(n)
		if weak && !reGivesNow.MatchString(n) {
			weakNo = true // its own words ("your interview was") invite to nothing
			at := reUnsuccessful.FindAllStringIndex(n, -1)
			rest := n[at[len(at)-1][1]-1:]
			loc := reContrast.FindStringIndex(rest) // "..., but you are invited to"
			if loc == nil {
				continue
			}
			n = rest[loc[1]-1:]
			if w = strings.Fields(n); len(w) == 0 || !interviewSignal(n) && !offerSignal(n, " ") {
				continue
			}
		}
		negated, passedOver = negated || decided, passedOver || passed
		sig.jobGone = sig.jobGone || passed && reJobGone.MatchString(n)
		toCome := offerToCome(n, made)
		vague := toCome || tentative(n)
		stillOpen = stillOpen || reStillOpen.MatchString(n)
		otherOffer = otherOffer || toCome || vague && (reOtherOffer.MatchString(n) || reTheyOffer.MatchString(n))
		firm = firm || (reGivesNow.MatchString(n) || reFirm.MatchString(n)) && givesNow(n, false) && !hasWord(w, sideWords...)
		if open {
			gives := reGivesNow.MatchString(n)
			sig.softLeftOut = sig.softLeftOut || has(n, rejectSoft)
			if gives || !has(n, rejectSoft) && !isBoilerplate(n, w) && !interviewSignal(n) && !offerSignal(n, " ") {
				gives = givesNow(n, false)
				positive, inText = positive || gives, inText || gives
				kept = append(kept, n[1:])
			}
			continue
		}
		if !decided && !passed && (isBoilerplate(n, w) || notEveryone(n)) {
			sig.softLeftOut = sig.softLeftOut || has(n, rejectSoft) && (strings.Contains(n, " olumlu ") || !reReplyAll.MatchString(n))
			continue
		}
		if has(n, rejectSoft) && (!reDetail.MatchString(n) || reAnyway.MatchString(n) && !goesOn && !strings.Contains(n, " until ")) {
			decision, topic := reDecisionWord.MatchString(n), reTopicWord.MatchString(n)
			if reSoftNo.MatchString(n) || farewell && !reEvent.MatchString(n) && !reSmall.MatchString(n) && (topic || decision && !strings.Contains(n, " sizinle ")) {
				sig.softDecision = sig.softDecision || decision
				sig.softOwn = sig.softOwn || decision || topic || !reDay.MatchString(n) && !reSmall.MatchString(n)
				softTopic = softTopic || topic
			}
		}
		no, offer := declines(w)
		if reNegated.MatchString(n) {
			no, offer = true, !strings.Contains(n, " davet ed")
		}
		if reMayOfferOther.MatchString(n) {
			// Alone it is the decision; after a deadline or a condition it is not.
			later = later || !isConditional(n) && !reOfferLater.MatchString(n)
			gives := reGivesNow.MatchString(n) && strings.Contains(n, " offer you ")
			positive, inText = positive || gives, inText || gives
			kept = append(kept, reMayOfferOther.ReplaceAllString(n, " ")[1:]) // no offer to this applicant
			continue
		}
		if (reOfferToOther.MatchString(n) || reOfferToOtherTR.MatchString(n) && !reAlsoToOthersTR.MatchString(n)) && !isConditional(n) {
			no, offer = true, false
		}
		if no && !offer {
			negated = true
		} else if no && reGivesNow.MatchString(n) && interviewSignal(n) {
			positive, inText = true, true // "we cannot offer remote interviews, so we would like to invite you to ..."
		} else if no {
			declined[len(kept)] = true
		} else {
			part := n
			if has(n, rejectSoft) && !reGivesNow.MatchString(n) {
				// "Unfortunately we cannot schedule an interview" gives nothing,
				// "Tuesday is taken, but we can offer you an interview ..." does.
				part = " "
				if loc := reContrast.FindStringIndex(n); loc != nil {
					part = n[loc[1]-1:]
				}
			}
			gives := !vague && givesNow(part, i == 0)
			if i > 0 && !vague && !isConditional(n) && !reGaveBefore.MatchString(n) && !reMeetOther.MatchString(n) {
				sig.meets = sig.meets || reMeet.MatchString(part)
				positive, inText = positive || sig.meets, inText || sig.meets
				sig.mayInvite = sig.mayInvite || reMayInvite.MatchString(part)
			}
			tentativeAt[len(kept)] = vague
			positive, inText = positive || gives, inText || gives && i > 0
		}
		kept = append(kept, n[1:])
	}
	if weakNo && !newChance && !sig.meets && !firm && !invites(kept) {
		negated = true
	}
	sig.clash = passedOver && !firm && !negated && (sig.meets || stillOpen)
	if otherOffer && !inText && len(kept) > 1 {
		tentativeAt[1] = true // the subject "Teklif" names that offer
	}
	if passedOver && !firm || later && !positive {
		negated = true
	}
	if len(declined) > 0 && !negated {
		// "We are pleased to offer you the job. We cannot offer this role
		// remotely.": next to an offer or an invitation it is a limit, and it
		// must not read as an offer itself.
		if negated = !positive; positive {
			for i := range kept {
				if declined[i] {
					kept[i] = ""
				}
			}
		}
	}
	sig.softDecision = sig.softDecision || softTopic && !inText
	sig.norm, sig.negated, sig.positive = strings.Join(kept, ""), negated, positive
	for i := range kept {
		if tentativeAt[i] {
			kept[i] = ""
		}
	}
	sig.gives = strings.Join(kept, "")
	return sig
}

// invites reports an invitation or an offer in the text (not the subject) of a mail.
func invites(kept []string) bool {
	return len(kept) > 2 && slices.ContainsFunc(kept[2:], func(n string) bool {
		n = " " + n
		return givesNow(n, false) && !reNoInvitation.MatchString(n) && (interviewSignal(n) || strings.Contains(n, " you") || !strings.Contains(n, " offer"))
	})
}

// givesNow reports a sentence that makes an offer or an invitation, not one
// that mentions an earlier one ("thank you for accepting our invitation").
func givesNow(n string, subject bool) bool {
	if !offerSignal(n, " ") && !interviewSignal(n) {
		return false
	}
	w := strings.Fields(n)
	if subject {
		return !slices.Contains([]string{"re", "fw", "fwd", "ynt", "ilt"}, w[0])
	}
	if strings.Contains(n, " future ") {
		return false
	}
	if reGivesNow.MatchString(n) && !reGaveBefore.MatchString(n) {
		return true // "We were impressed by your CV and would like to invite you"
	}
	return !hasWord(w, "appreciated", "enjoyed", "took", "last", "thank", "tesekkur", "accepting", "attending") && !slices.Contains(w, "were") && !slices.Contains(w, "was") && !reGaveBefore.MatchString(n)
}

func isConditional(norm string) bool {
	if has(norm, conditionPhrases) {
		return true
	}
	for _, w := range strings.Fields(norm) {
		if w == "if" || w == "should" || strings.HasSuffix(w, "seniz") || strings.HasSuffix(w, "saniz") {
			return true
		}
	}
	return false
}

func isBoilerplate(norm string, words []string) bool {
	if reGeneral.MatchString(norm) || strings.Contains(norm, " if we ") && has(norm, futureStep) {
		return true
	}
	if hasWord(words, "fraud", "dolandiric") && hasWord(words, "ucret", "para", "money", "payment") && reNeverAsk.MatchString(norm) {
		return true
	}
	if hasWord(words, fraudWords...) || has(norm, fraudPhrases) || hasWord(words, "fraud", "dolandiric") && hasWord(words, fraudContext...) {
		return true
	}
	cond := isConditional(norm)
	if cond && (hasWord(words, cancelWords...) || hasWord(words, updateWords...)) {
		return true
	}
	only := hasWord(words, "only", "sadece", "yalnizca") || has(norm, phrases("uygun gorulen aday", "uygun bulunan aday"))
	only = only && !has(norm, invitesNow) && hasWord(words, selectedWords...) && !has(norm, phrases("have been selected", "have been shortlisted"))
	if (only || ifSelected(words) || cond && promises(norm, words)) && (hasWord(words, interviewWords...) || hasWord(words, inviteWords...) || hasWord(words, "offer", "teklif", "contact", "iletisim")) {
		return true
	}
	return hasWord(words, settingsWords...) && (hasWord(words, "update", "change", "manage", "cancel", "guncelle", "degisti", "iptal", "unsubscrib"))
}

// promises reports a conditional sentence that announces a later step ("if we
// move forward, we will contact you", "... halinde davet edeceğiz") without
// inviting now. A condition about the time ("if Tuesday works") is no such.
func promises(norm string, w []string) bool {
	if has(norm, invitesNow) || hasWord(w, timeWords...) || reTheirStep.MatchString(norm) {
		return false
	}
	if has(norm, futureStep) {
		return true
	}
	for _, t := range w {
		for _, end := range []string{"ecegiz", "acagiz", "eceksiniz", "acaksiniz", "ecektir", "acaktir", "ilecek", "ulasacak"} {
			if strings.HasSuffix(t, end) {
				return true
			}
		}
	}
	return false
}

// ifSelected reports a condition about being chosen: "if your profile matches",
// "uygun görülürseniz". "If Tuesday is suitable" is about the time.
func ifSelected(w []string) bool {
	at := func(i int) string {
		if i >= 0 && i < len(w) {
			return w[i]
		}
		return ""
	}
	chosen := func(from, to int) bool { // Turkish
		for i := max(0, from); i <= to; i++ {
			about := func(k int) bool {
				return at(k) == "basvurunuz" || at(k) == "basvuru" || wordHasAny(at(k), "profil", "nitelik", "ozgecmis")
			}
			if wordHasAny(at(i), "secil", "olumlu", "kisa") || wordHasAny(at(i), "uygun") && (wordHasAny(at(i+1), "gor", "bul") || about(i-1) || about(i-2) || slices.Contains(w[max(0, i-6):max(0, min(i, len(w)))], "basvurunuzun")) {
				return true
			}
		}
		return false
	}
	for i, t := range w {
		switch {
		case t == "if" || t == "should":
			switch at(i + 1) {
			case "you", "your", "we", "candidates", "selected", "shortlisted", "successful":
				for j := i + 1; j <= i+8; j++ {
					if at(j) != "select" && wordHasAny(at(j), "shortlist", "select", "successful", "suitab", "qualif", "match") {
						return true
					}
				}
			case "there", "it":
				for j := i + 2; j <= i+5; j++ {
					if wordHasAny(at(j), "match", "fit") {
						return true
					}
				}
			}
		case strings.HasSuffix(t, "seniz") || strings.HasSuffix(t, "saniz") || strings.HasSuffix(t, "lurse") || strings.HasSuffix(t, "lirse") || strings.HasSuffix(t, "nursa"):
			if chosen(i-2, i) {
				return true
			}
		case t == "halinde" || t == "durumunda" || t == "takdirde":
			if chosen(i-4, i) {
				return true
			}
		}
	}
	return false
}

// declines reports a negated offer or invitation: "we are not able at this
// time to extend you an offer". Idioms ("couldn't be happier to", "can't wait
// to") and a new clause end the search. offer: an offer is declined, which can
// be a mere limit next to a real one.
func declines(w []string) (no, offer bool) {
	near := func(from int, word string) bool {
		for j := from; j < len(w) && j <= from+5; j++ {
			if strings.HasPrefix(w[j], word) {
				return true
			}
			switch w[j] {
			case "it", "this", "that", "we", "i", "please", "but", "the":
				if word == "offer" && (j+1 == len(w) || !strings.HasPrefix(w[j+1], word)) {
					return false
				}
			}
		}
		return false
	}
	for i, t := range w {
		if t == "if" || t == "should" {
			return false, false // "if you cannot make it, we can offer another slot"
		}
		neg := t == "not" && !(i > 0 && w[i-1] == "or") || t == "unable" || t == "cannot"
		if t == "t" && i > 0 {
			switch w[i-1] {
			case "can", "won", "couldn", "wouldn", "aren", "don":
				neg = true
			}
		}
		if !neg {
			continue
		}
	scan:
		for j := i + 1; j < len(w) && j <= i+8; j++ {
			switch w[j] {
			case "but", "and", "we", "only", "whether", "wait", "more", "happier", "prouder", "hesitate", "reply", "forget", "worry":
				break scan
			case "extend", "extending", "make", "making":
				if near(j+1, "offer") {
					return true, true
				}
			case "offer", "offering":
				if offersJob(w[j+1:]) {
					return true, true
				}
			case "selected", "shortlisted", "chosen":
				if (w[j-1] == "been" || j == i+1) && !aboutOthers(w[:i]) {
					return true, false
				}
			case "invite", "inviting", "invited":
				if near(j+1, "interview") {
					return true, false
				}
			}
		}
	}
	return false, false
}

// offersJob reports whether the words after "offer" name the job itself: "you
// the Data Analyst position", not "you relocation support for this role".
func offersJob(w []string) bool {
	if len(w) > 0 && w[0] == "you" {
		w = w[1:]
	}
	w = w[:min(len(w), 12)]
	for i, t := range w {
		if i > 0 && w[0] != "the" && w[0] != "this" && (t == "for" || t == "in" || t == "with") {
			w = w[:i]
			break
		}
	}
	for i, t := range w { // "interview feedback", "another interview time"
		if t == "interview" && (i+1 == len(w) || !wordHasAny(w[i+1], "feedback", "date", "time", "slot", "expense", "question", "result")) {
			return true
		}
	}
	return !hasWord(w, "slot", "parking", "car", "visa", "sponsorship", "relocation", "accommodation", "housing") &&
		hasWord(w, "position", "role", "job", "employment", "contract", "internship", "traineeship", "place", "spot", "seat", "opportunity", "offer", "consideration", "anything")
}

// aboutOthers: the words before a negation make other candidates its subject
// ("candidates who have not been selected"), not the reader.
func aboutOthers(w []string) bool {
	others := false
	for _, t := range w {
		switch t {
		case "candidates", "applicants", "those", "who":
			others = true
		case "you", "your", "application":
			others = false
		}
	}
	return others
}

func wordHasAny(t string, stems ...string) bool {
	for _, st := range stems {
		if strings.HasPrefix(t, st) {
			return true
		}
	}
	return false
}

// nearWordPrefix reports whether any token in [idx-before, idx+after] (other
// than idx) starts with one of stems.
func nearWordPrefix(toks []string, idx, before, after int, stems ...string) bool {
	start, end := idx-before, idx+after
	if start < 0 {
		start = 0
	}
	if end >= len(toks) {
		end = len(toks) - 1
	}
	for j := start; j <= end; j++ {
		if j == idx {
			continue
		}
		if wordHasAny(toks[j], stems...) {
			return true
		}
	}
	return false
}

// interviewSignal requires actual invitation language near an interview
// mention ("invite you to an interview", "schedule an interview", "mülakat
// daveti"). A bare mention ("may be contacted for an interview", "Thank you
// for interviewing") is not an outcome.
func interviewSignal(norm string) bool {
	if has(norm, interviewPhrases) {
		return true
	}
	toks := strings.Fields(norm)
	for i, t := range toks {
		if !wordHasAny(t, interviewWords...) {
			continue
		}
		if nearWordPrefix(toks, i, 5, 5, inviteWords...) {
			return true
		}
		if nearWordPrefix(toks, i, 4, 0, scheduleWords...) {
			return true
		}
		if nearWordPrefix(toks, i, 0, 2, "scheduled") {
			return true
		}
	}
	return false
}

// offerSignal distinguishes a job offer from an offer that refers to an
// interview ("we would like to offer you an interview"). Soft offer phrases
// need an employment context word nearby (position, role, contract, ...).
func offerSignal(norm, subjectNorm string) bool {
	if has(norm, offerStrongPhrases) {
		return true
	}
	toks := strings.Fields(norm)
	subjectOffer := has(subjectNorm, phrases("offer"))
	for i, t := range toks {
		if strings.HasPrefix(t, "teklif") {
			if nearWordPrefix(toks, i, 6, 8, interviewWords...) &&
				!nearWordPrefix(toks, i, 6, 8, offerContextWords...) {
				continue
			}
			return true
		}
		if !strings.HasPrefix(t, "offer") {
			continue
		}
		// "offer you an interview" / "offer you a first interview" refers to
		// an interview, not an employment offer.
		if nearWordPrefix(toks, i, 0, 4, interviewWords...) {
			continue
		}
		trigger := subjectOffer ||
			nearWordPrefix(toks, i, 4, 2, offerTriggerWords...) ||
			(i+1 < len(toks) && toks[i+1] == "you")
		if !trigger {
			continue
		}
		if nearWordPrefix(toks, i, 4, 8, offerContextWords...) {
			return true
		}
	}
	return false
}

func excerptOf(body string) string {
	s := clean(body)
	r := []rune(s)
	if len(r) > 400 {
		return strings.TrimSpace(string(r[:400])) + "…"
	}
	return s
}

var freeMailDomains = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "outlook.com": true, "hotmail.com": true,
	"live.com": true, "msn.com": true, "yahoo.com": true, "icloud.com": true,
	"me.com": true, "proton.me": true, "protonmail.com": true, "mail.com": true,
	"yandex.com": true, "yandex.ru": true, "gmx.com": true, "aol.com": true,
	"mynet.com": true, "btinternet.com": true, "gmx.net": true, "web.de": true, "t-online.de": true,
}

// freeMailBrands also give addresses under country endings (hotmail.co.uk).
var freeMailBrands = map[string]bool{"hotmail": true, "outlook": true, "live": true, "yahoo": true, "yandex": true, "gmx": true}

func freeMail(domain string) bool {
	brand, ending, _ := strings.Cut(Registrable(domain), ".")
	return HostUnder(domain, freeMailDomains) || freeMailBrands[brand] && len(ending[strings.LastIndex(ending, ".")+1:]) == 2
}

// JobBoardDomains belong to boards and applicant systems that write for many
// employers: such a sender or job link says nothing about the company. It
// holds the domains of every site boardDomains (urls.go) parses links for,
// plus the boards whose links are not parsed; a new board is added in one
// place only.
var JobBoardDomains = func() map[string]bool {
	domains := map[string]bool{
		"greenhouse.io": true, "lever.co": true, "ashbyhq.com": true,
		"workable.com": true, "smartrecruiters.com": true, "recruitee.com": true,
		"secretcv.com": true, "eleman.net": true, "yenibiris.com": true, "isinolsun.com": true,
		"iskur.gov.tr": true, "stepstone.de": true, "stepstone.co.uk": true, "totaljobs.com": true,
		"reed.co.uk": true, "monster.com": true, "ziprecruiter.com": true,
		"kariyerkapisi.gov.tr": true, "usajobs.gov": true, "trac.jobs": true, "jobs.nhs.uk": true,
		"civilservicejobs.service.gov.uk": true,
	}
	for _, site := range boardDomains {
		for d := range site {
			domains[d] = true
		}
	}
	return domains
}()

// SharedATSHosts serve every customer from a subdomain (acme.bamboohr.com), so
// the registrable domain says nothing about the company; only the exact host does.
var SharedATSHosts = map[string]bool{
	"bamboohr.com": true, "teamtailor.com": true, "personio.com": true, "personio.de": true,
	"myworkdayjobs.com": true, "myworkday.com": true, "workday.com": true, "breezy.hr": true,
	"jobvite.com": true, "icims.com": true, "successfactors.com": true, "successfactors.eu": true,
	"oraclecloud.com": true, "taleo.net": true, "applytojob.com": true, "jazz.co": true,
	"pinpointhq.com": true, "freshteam.com": true, "zohorecruit.com": true, "zohorecruit.eu": true,
	"comeet.co": true, "comeet.com": true, "eightfold.ai": true, "avature.net": true, "join.com": true,
	"jobs.cz": true, "hrpeak.com": true, "rippling.com": true, "hibob.com": true, "factorialhr.com": true,
}

// domainCompany returns the likely company label of a sender domain:
// "hr@mail.acme.com" -> "acme", free mail and job-board domains -> "".
func domainCompany(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" || freeMail(domain) || HostUnder(domain, JobBoardDomains) {
		return ""
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return ""
	}
	// Drop the public suffix: one label, or two for a two-label suffix such as
	// com.tr / co.uk / com.pl — suffixLabels, the same rule Registrable uses.
	// A domain that is nothing but a suffix keeps its first label.
	drop := suffixLabels(domain)
	if drop > len(labels)-1 {
		drop = len(labels) - 1
	}
	labels = labels[:len(labels)-drop]
	// Drop generic mail/recruiting subdomains in front.
	for len(labels) > 1 {
		switch labels[len(labels)-1] {
		case "mail", "email", "hr", "jobs", "careers", "recruiting", "noreply", "no-reply":
			labels = labels[:len(labels)-1]
			continue
		}
		break
	}
	base := labels[len(labels)-1]
	if base == "" || len([]rune(base)) < 2 {
		return ""
	}
	return base
}

var senderSuffixes = []string{
	"insan kaynaklari", "insan kaynaklari ekibi", "human resources", "human resources team",
	"talent acquisition", "talent acquisition team", "talent team", "talent", "recruiting team",
	"recruiting", "recruitment team", "recruitment", "careers team", "careers", "career",
	"kariyer ekibi", "kariyer", "ise alim ekibi", "ise alim", "hr team", "hr", "ik",
	"team", "ekip", "ekibi", "noreply", "no reply", "no-reply", "notifications", "notification",
	"bildirim", "support", "destek", "hello", "merhaba", "jobs", "job", "apply", "applications",
	"application", "ak",
}

func cleanHint(s string) string {
	s = clean(s)
	s = strings.Trim(s, " \t\r\n-|·:.,;()[]\"'")
	// Cut trailing bracketed/list noise and strip leading greetings.
	for _, g := range []string{"merhaba ", "sayin ", "hello ", "hi ", "dear ", "sevgili "} {
		if strings.HasPrefix(strings.ToLower(s), g) {
			s = strings.TrimSpace(s[len(g):])
		}
	}
	if i := strings.IndexAny(s, "()[]<>\"\r\n"); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	if r := []rune(s); len(r) > 80 {
		s = strings.TrimSpace(string(r[:80]))
	}
	switch textnorm.Key(s) {
	case "", "the", "our", "your", "a", "an", "you", "we", "team", "ekip", "hr", "ik",
		"careers", "kariyer", "recruiting", "recruitment", "noreply", "no reply",
		"notifications", "bildirim", "support", "destek",
		"the position", "the role", "this position", "this role", "pozisyon", "rol":
		return ""
	}
	return s
}

func stripSenderSuffixes(name string) string {
	fields := strings.Fields(clean(name))
	for len(fields) > 0 {
		folded := make([]string, len(fields))
		for i, f := range fields {
			folded[i] = strings.TrimFunc(textnorm.Fold(f), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		}
		trimmed := false
		for _, suf := range senderSuffixes {
			sw := strings.Fields(suf)
			if len(sw) == 0 || len(sw) > len(folded) {
				continue
			}
			match := true
			for i := range sw {
				if folded[len(folded)-len(sw)+i] != sw[i] {
					match = false
					break
				}
			}
			if match {
				fields = fields[:len(fields)-len(sw)]
				trimmed = true
				break
			}
		}
		if !trimmed {
			break
		}
	}
	s := strings.Trim(strings.Join(fields, " "), " -|·:.,()")
	// "Careers at Acme" / "Jobs - Acme" style prefixes.
	low := strings.ToLower(s)
	for _, pre := range []string{"careers at ", "jobs at ", "recruiting at ", "hr at ", "talent at ", "team at ", "careers ", "jobs "} {
		if strings.HasPrefix(low, pre) {
			s = s[len(pre):]
			break
		}
	}
	return strings.Trim(s, " -|·:.,()")
}

var (
	reAtCompany    = regexp.MustCompile(`(?i:\b(?:at|with)\b)\s+([\p{Lu}\p{N}][\p{L}\p{N}&.'\-]*(?:\s+[\p{Lu}\p{N}][\p{L}\p{N}&.'\-]*){0,5})`)
	reEkibiCompany = regexp.MustCompile(`([\p{Lu}\p{N}][\p{L}\p{N}&.'\-]*(?:\s+[\p{Lu}\p{N}][\p{L}\p{N}&.'\-]*){0,5})\s+(?:ekibimiz(?:e|den)?|firmam[ıi]z|[şŞ][iıİI]rketimiz|ekibinde|ekibine|ekibinden|firmas[ıi](?:nda|na)?|[şŞ][iıİI]rketinde|[şŞ][iıİI]rketine)\b`)
	// Around such a name: the words that make it the employer of this job.
	reJobAt      = regexp.MustCompile(`(?i)(?:\b(?:appl\w+|position|role|job|opening|vacancy|interest|internship|opportunity|offer)\b[^.!?\n]{0,60}\b(?:at|with)|\binterview(?:ing)?\s+with)\s+$`)
	reEarlierJob = regexp.MustCompile(`(?i)\b(?:worked|experience|(?:current|previous|last|former|past|earlier) (?:\S+ )?(?:jobs?|roles?|positions?|posts?|work|employers?|company)|(?:you|your|been|are|currently|years) (?:\S+ )?(?:time|working|work|career|internship|background|years|projects?))\b[^.!?\n]{0,40}$`)
	reEarlierTR  = regexp.MustCompile(`(?i)^[^.!?\n]{0,40}(?:deneyim|tecr[üu]be|edindi|[çc]al[ıi][şs])`)
	reOurTeam    = regexp.MustCompile(`(?i)(?:m[ıi]z|mize|mizden|ekibine)$`)
	reJobIn      = regexp.MustCompile(`(?i)^[^.!?\n]{0,60}(?:pozisyon|ba[şs]vur|m[üu]lakat|ilan)`)

	reSubjectFor    = regexp.MustCompile(`(?i)^\s*(?:your\s+|sizin\s+)?(?:application|başvuru(?:nuz)?)\s*(?:for|için|:|-)\s*(.+)$`)
	reApplicationAt = regexp.MustCompile(`(?i)(?:applying|applied|application)\s+(?:for|to)\s+(?:the\s+|our\s+)?([\p{L}\p{N}][\p{L}\p{N}/&+.,'\- ]{1,60}?)\s+(?:position|role|opening|job|internship|staj[ıi]?)?\s*(?:at|with|için|i[çc]in)\b`)
	reOfferTitle    = regexp.MustCompile(`(?i)(?:offer you|offering you|position of|role of|opening for)\s+(?:the\s+|a\s+|an\s+)?([\p{L}\p{N}][\p{L}\p{N}/&+.'\- ]{1,60}?)\s+(?:position|role|opening|job|internship)\b`)
	reForTitle      = regexp.MustCompile(`(?i)\bfor\s+(?:the\s+|our\s+)?([\p{L}\p{N}][\p{L}\p{N}/&+.'\- ]{1,60}?)\s+(?:position|role|opening|job|internship)\b`)
	rePositionOf    = regexp.MustCompile(`(?i)(?:position|role|opening|pozisyon|rol)\s*(?:of|as|için|:|-)\s*([\p{L}\p{N}][\p{L}\p{N}/&+.'\- ]{1,60}?)(?:\s+(?:at|with)\b|[.,\n;])`)
	reIcinFor       = regexp.MustCompile(`(?i)([\p{L}\p{N}][\p{L}\p{N}/&+.,'\- ]{1,60}?)\s+(?:pozisyonu|rolü|rolu)\s+(?:için|icin)\b`)
)

func companyHints(m Message, full string) (string, []string) {
	var hints []string
	seen := map[string]bool{}
	add := func(s string) {
		s = cleanHint(s)
		if s == "" {
			return
		}
		k := textnorm.Key(s)
		if k == "" || seen[k] {
			return
		}
		// Do not let a generic word like "merhaba" through as a company.
		if len(k) < 2 {
			return
		}
		seen[k] = true
		hints = append(hints, s)
	}
	if n := stripSenderSuffixes(m.FromName); n != "" {
		add(n)
	}
	if c := domainCompany(m.FromDomain()); c != "" {
		add(c)
	}
	// A company with its own mail domain has said who it is: a name in its text
	// counts only as the place of the job ("the Clerk position at Acme"), not as
	// the reader's past ("your time at Acme") or a town ("an interview at Leeds").
	own := domainCompany(m.FromDomain()) != "" && !HostUnder(m.FromDomain(), SharedATSHosts)
	for _, loc := range reAtCompany.FindAllStringSubmatchIndex(full, 6) {
		if before := full[:loc[2]]; !own || reJobAt.MatchString(before) && !reEarlierJob.MatchString(before) {
			add(full[loc[2]:loc[3]])
		}
	}
	for _, loc := range reEkibiCompany.FindAllStringSubmatchIndex(full, 6) {
		if !own || reOurTeam.MatchString(full[loc[3]:loc[1]]) || reJobIn.MatchString(full[loc[1]:]) {
			add(full[loc[2]:loc[3]])
		}
	}
	// A hint that swallowed a greeting ("Merhaba Acme") is trimmed to the
	// remaining words.
	for i, h := range hints {
		hints[i] = cleanHint(h)
	}
	if len(hints) == 0 {
		return "", nil
	}
	return hints[0], hints
}

// mentioned returns the names companyHints left out, but for the reader's past.
func mentioned(full string, hints []string) []string {
	var out []string
	add := func(s string) {
		if i := strings.IndexByte(s, '\n'); i > 0 {
			s = s[:i]
		}
		if s = cleanHint(s); s != "" && !slices.Contains(hints, s) {
			out = append(out, s)
		}
	}
	for _, loc := range reAtCompany.FindAllStringSubmatchIndex(full, 6) {
		if !reEarlierJob.MatchString(full[:loc[2]]) {
			add(full[loc[2]:loc[3]])
		}
	}
	for _, loc := range reEkibiCompany.FindAllStringSubmatchIndex(full, 6) {
		if !reEarlierTR.MatchString(full[loc[1]:]) {
			add(full[loc[2]:loc[3]])
		}
	}
	return out
}

func titleHint(subject, body string) string {
	if m := reSubjectFor.FindStringSubmatch(strings.TrimSpace(subject)); len(m) > 1 {
		if t := cleanTitle(m[1]); t != "" {
			return t
		}
	}
	for _, re := range []*regexp.Regexp{reApplicationAt, reOfferTitle, reForTitle, rePositionOf, reIcinFor} {
		full := subject + "\n" + body
		if m := re.FindStringSubmatch(full); len(m) > 1 {
			if t := cleanTitle(m[1]); t != "" {
				return t
			}
		}
	}
	return ""
}

var (
	reTitleSep  = regexp.MustCompile(`(?i) (?:at|with|[iİ]çin|icin|\||—|-) `)
	reTitleTail = regexp.MustCompile(`(?i) (?:position|role|opening|pozisyonu|rolü|[iİ]çin|icin)$`)
)

func cleanTitle(s string) string {
	s = clean(s)
	s = strings.Trim(s, " \t\r\n-|·:.,;()[]\"'")
	// Matched on s itself: lower-casing can change the byte length ("İ", "Ⱥ").
	if loc := reTitleSep.FindStringIndex(s); loc != nil && loc[0] > 0 {
		s = strings.TrimSpace(s[:loc[0]])
	}
	for loc := reTitleTail.FindStringIndex(s); loc != nil; loc = reTitleTail.FindStringIndex(s) {
		s = strings.TrimSpace(s[:loc[0]])
	}
	if r := []rune(s); len(r) > 80 {
		s = strings.TrimSpace(string(r[:80]))
	}
	switch textnorm.Key(s) {
	case "", "the", "a", "an", "this", "that", "our", "your", "position", "role",
		"interview", "application", "basvuru", "pozisyon":
		return ""
	}
	return s
}
