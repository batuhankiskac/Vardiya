// Package roles holds the closed set of role categories and a cheap,
// non-LLM guess from the job title. The guess lets the inbox filter work
// before any extraction ran; the LLM extraction may later overwrite it.
package roles

import (
	"regexp"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Role categories. "other" means "looked at the title, nothing matched or it
// is something else"; "" (empty) means "not classified yet".
const (
	Software = "software"
	Data     = "data"
	DevOps   = "devops-cloud"
	Security = "security"
	Hardware = "hardware-embedded"
	Product  = "product-design"
	// Business is the legacy catch-all for every non-technical role (before
	// v0.8). It is no longer assigned; stored values are migrated to the
	// profession-neutral categories below (see store migration).
	Business = "business"

	// Profession-neutral categories (v0.8): any job seeker, not only tech.
	Engineering   = "engineering"          // non-software engineering: civil, mechanical, industrial, chemical...
	Healthcare    = "healthcare"           // nursing, medicine, pharmacy, care, lab
	Education     = "education"            // teaching, training, academia
	Finance       = "finance-accounting"   // accounting, finance, banking, audit, insurance
	SalesMarket   = "sales-marketing"      // sales, marketing, communications, content
	HRAdmin       = "hr-admin"             // HR, office, administration, assistants
	CustomerSvc   = "customer-service"     // call centre, support, front desk
	Legal         = "legal"                // law, compliance
	Operations    = "operations-logistics" // operations, supply chain, logistics, purchasing, warehouse
	Manufacturing = "manufacturing-trades" // production, technicians, trades, maintenance, drivers
	Hospitality   = "hospitality-retail"   // retail stores, hotels, food & beverage, tourism
	Media         = "media-creative"       // journalism, media, arts (design stays in product-design)
	Public        = "public-social"        // public sector, NGOs, social work

	Other        = "other"
	Unclassified = ""
)

// All lists the valid categories (also the LLM schema enum). Business is not
// in it: it is legacy and only read during migration.
var All = []string{
	Software, Data, DevOps, Security, Hardware, Product,
	Engineering, Healthcare, Education, Finance, SalesMarket, HRAdmin, CustomerSvc,
	Legal, Operations, Manufacturing, Hospitality, Media, Public, Other,
}

// Technical are the categories of the "Teknoloji" group (UI grouping and the
// optional tech source pack).
var Technical = []string{Software, Data, DevOps, Security, Hardware}

// Valid reports whether c is one of All.
func Valid(c string) bool {
	for _, v := range All {
		if v == c {
			return true
		}
	}
	return false
}

// LegacyBusinessExpansion is what the legacy "business" category means in
// v0.8 terms: every non-technical office category it used to cover. Stored
// filters and profile role lists that contain "business" are expanded to it.
var LegacyBusinessExpansion = []string{Finance, SalesMarket, HRAdmin, Operations, CustomerSvc, Legal}

// ExpandLegacy replaces the legacy "business" category with
// LegacyBusinessExpansion, keeping order and dropping duplicates. Other values
// pass through unchanged (validation is the caller's job). nil stays nil.
func ExpandLegacy(cats []string) []string {
	if cats == nil {
		return nil
	}
	out := make([]string, 0, len(cats))
	seen := map[string]bool{}
	add := func(c string) {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, c := range cats {
		if c == Business {
			for _, e := range LegacyBusinessExpansion {
				add(e)
			}
			continue
		}
		add(c)
	}
	return out
}

type rule struct {
	cat string
	re  *regexp.Regexp
}

func mk(cat, pattern string) rule {
	return rule{cat, regexp.MustCompile(`\b(` + pattern + `)\b`)}
}

// rules are checked in order: the first matching rule wins. A category may
// appear more than once: narrow "override" rules come first to resolve words
// that would otherwise hit a broader rule (an electrician is not hardware
// engineering, a lab technician is healthcare, a teacher of software is
// education). Patterns run on textnorm.Fold output (ASCII, lower case).
//
// Layout: narrow overrides → technology block (the pre-v0.8 rules minus the
// generic "engineer", which no longer means software) → profession
// categories from specific to broad → generic engineering → weak catch-alls.
// Add a title to roles_test.go for every change.
// reLateRecruiter: "Remote - Nurse Recruiter", but not "Software Engineer, Recruiter",
// where group 1 names the job.
var reLateRecruiter = regexp.MustCompile(`^(.*)[-–,(/|][^-–,(/|]*\brecruiter\s*([-–,(/|]|$)`)

// reJobNoun: "Healthcare - Recruiter" names the department first, no job.
var (
	reJobNoun = regexp.MustCompile(`\b(engineer|developer|programmer|manager|nurse|doctor|physician|therapist|physiotherapist|pharmacist|dentist|carer|designer|analyst|architect|scientist|administrator|accountant|auditor|teacher|tutor|lecturer|trainer|driver|courier|technician|electrician|mechanic|welder|plumber|operator|consultant|specialist|worker|guard|teller|surveyor|clerk|secretary|buyer|planner|controller|underwriter|assistant|officer|director|coordinator|supervisor|representative|advisor|adviser|agent|executive|cashier|chef|cook|waiter|waitress|barista|operative|porter|hygienist|housekeeper|receptionist|cleaner|lawyer|solicitor|paralegal|editor|writer|translator|tester|intern|muhendis\w*|gelistirici\w*|yazilimci|uzman\w*|mudur\w*|hemsire\w*|ogretmen\w*|teknisyen\w*|tekniker\w*|sofor\w*|asci\w*|garson\w*|danisman\w*|temsilci\w*|analist\w*|tasarimci\w*|avukat\w*|muhasebeci\w*|eleman\w*|personel\w*|sorumlu\w*|asistan\w*|stajyer\w*)s?\b`)
	// reFieldName: a department, or the employer ("Acme Bank - Recruiter").
	reFieldName = regexp.MustCompile(`\b(machine learning|social (?:work|care)|electrical|mechanical|robotics|network|qa|quality|welding|plumbing|civil|environmental|volunteer(?:ing)?|tibbi|health ?care|health|medical|clinical|nursing|hospital|pharmacy|dental|sales|marketing|financ(e|ial)|accounting|audit|tax|bank(ing)?|insurance|legal|compliance|it|tech(nology)?|engineering|software|hardware|electronics|web|mobile|data|ai|analytics|java|python|cloud|devops|infrastructure|security|cyber|product|design|creative|media|content|operations?|logistics|supply chain|transport|warehouse|retail|store|hospitality|hotel|restaurant|kitchen|tourism|education|school|training|academy|academic|manufacturing|production|factory|maintenance|construction|customer (service|support|care|success)|call cent(er|re)|contact cent(er|re)|hr|human resources|public sector|government|charity|office|corporate|consulting|saglik\w*|hastane\w*|klinik\w*|eczane\w*|satis\w*|pazarlama\w*|finans\w*|muhasebe|banka\w*|sigorta\w*|hukuk\w*|yazilim|bilgi islem|donanim|elektronik|guvenlik|uretim\w*|fabrika\w*|bakim|kalite|insaat|lojistik|depo|operasyon\w*|perakende|magaza\w*|turizm|otel\w*|restoran\w*|mutfak|egitim|okul\w*|akademi\w*|musteri hizmetleri|cagri merkezi|insan kaynaklari|kamu|belediye\w*|ofis)\b`)
	// reByRecruiter: the recruiter is who published the posting.
	reByRecruiter = regexp.MustCompile(`\b(by|via|through|no) (an? |our |the )?recruiter`)
)

var rules = []rule{
	// --- narrow overrides ---
	mk(Engineering, `is sagligi\w*|is guvenli[gk]\w*|isg|hse|ehs|osha|yapi denetim\w*|quantity surveyor|metraj\w*`),
	// The job itself comes first; what follows is its place ("Hastane Projesi").
	{HRAdmin, regexp.MustCompile(`^([^,(/-]+ )?recruiter\b`)},
	{HRAdmin, reLateRecruiter},
	{Engineering, regexp.MustCompile(`^((senior|junior|kidemli|stajyer) )?(insaat muhendisi|civil engineer|food scientist)\b[^/]*\b(hospital|hastane\w*|clinic\w*|klinik|saglik|health\w*)`)},
	mk(Security, `siber guvenlik (personeli|elemani|amiri|sefi)`),
	mk(Other, `guvenlik (gorevlisi|personeli|elemani|amiri|sefi)|sila(hli|hsiz) guvenlik|security guard|^security officer|ozel guvenlik\w*`),
	mk(HRAdmin, `veri giris\w*|data entry|veri kayit\w*`),
	mk(SalesMarket, `tibbi mumessil\w*|ilac mumessil\w*|urun mumessil\w*|tibbi satis|medical (sales|representative|rep)`),
	mk(CustomerSvc, `customer care (assistant|worker)`),
	mk(Education, `ogretmen\w*|usta ogretici\w*|nursery (assistant|nurse|practitioner)|teacher|ogretim (gorevlisi|uyesi)|akademisyen|lecturer|professor|profesor|docent|egitmen\w*|instructor|trainer|tutor|arastirma gorevlisi|teaching assistant|research assistant|antrenor\w*`),
	mk(Manufacturing, `(plant|pipe|gas|tyre|kitchen|bathroom|maintenance) fitter|mobile (plant|crane)`),
	mk(Hospitality, `hardware store|nalbur\w*`),
	mk(Healthcare, `hemsire\w*|nurse|nursing|doktor\w*|doctor|hekim\w*|physician|eczaci\w*|eczane\w*|pharmac\w*|ebe|midwife|fizyoterapist\w*|physiotherap\w*|laborant\w*|laboratuvar\w*|lab (technician|assistant)|hasta\w*|acil tip|diyaliz\w*|care (assistant|worker)|(^|senior |night |health |disability )support worker|yasli bakim\w*|caregiver|bakici\w*|saglik\w*|health ?care|tibbi|dis teknisyen\w*|dentist\w*|dental|diyetisyen\w*|dietitian|veteriner\w*|veterinar\w*|radyoloji\w*|radiolog\w*|anestezi\w*|paramedi\w*|ameliyathane|odyolog\w*|optisyen\w*|klinik|clinical|hospital`),
	mk(Hospitality, `asci\w*|chef|cook|mutfak\w*|kitchen|garson\w*|waiter|waitress|komi|barista\w*|barmen|bartender|pastaci\w*|pasta ustasi|firinci\w*|baker|kabin (memuru|ekibi)|cabin crew|hostes|flight attendant|housekeeping|kat gorevlisi|(shop|customer) assistant`),
	mk(HRAdmin, `(bordro|ozluk)\w*( isleri)? ve sosyal guvenlik`),
	mk(Public, `sosyal guvenlik|social security`),
	mk(Security, `security|siber|cyber|guvenlik|pentest|penetration|infosec|soc analyst|appsec|malware|kriptografi|cryptograph\w*`),
	mk(DevOps, `it support|it destek\w*|bilgi islem|helpdesk|help desk|teknik destek|technical support|it technician|it uzman\w*|it specialist|desktop support|son kullanici destek\w*`),
	mk(CustomerSvc, `cagri merkez\w*|call cent(er|re)|contact cent(er|re)`),
	mk(Manufacturing, `teknisyen\w*|tekniker\w*|technicians?|elektrikci\w*|electrician|kaynakci\w*|welder|welding|tesisatci\w*|plumber|cnc|torna\w*|operator\w*|forklift\w*|sofor\w*|^driver|(truck|delivery|bus|lorry|van|shuttle|personal|company|taxi|tir|kamyon) drivers?|kurye\w*|courier|usta|ustasi|ustabasi|mechanic|tamirci\w*`),

	// --- technology block (pre-v0.8 rules) ---
	mk(Hardware, `embedded|gomulu|firmware|fpga|asic|vlsi|hardware|donanim|elektronik|electronics|electrical|elektrik|pcb|rtl|mekatronik|mechatronics?|robotics?|robotik|otomasyon|iot|plc|telecom|telekom\w*|rf|antenna|anten`),
	mk(SalesMarket, `network marketing|ag pazarlama\w*`),
	mk(Engineering, `insaat muhendisi|civil engineer`),
	mk(DevOps, `devops|devsecops|sre|site reliability|cloud|bulut|platform engineer\w*|infrastructure|altyapi|sysadmin|system administrator|system admin|sistem yonetici\w*|sistem muhendis\w*|network|ag muhendis\w*|kubernetes|mlops|dba|database administrator|veritabani yonetici\w*`),
	mk(Engineering, `(food|environmental|soil|forensic|materials?|polymer|formulation|plant|animal|crop) scientist`),
	mk(Healthcare, `biomedical scientist`),
	mk(Data, `data|veri|machine learning|makine ogrenme\w*|ml|ai|yapay zeka|analytics|analitik|bi|business intelligence|nlp|computer vision|goruntu isleme|deep learning|derin ogrenme|llm|istatistik|statistic\w*|quant\w*|scientist|etl`),
	mk(Engineering, `(kalip|makine|mekanik|urun|celik|statik|yapi|tesisat|fikstur|aparat)( \w+)? tasarim muhendis\w*|(mechanical|structural|piping|hvac|tool|mould|mold) design engineer\w*`),
	mk(Product, `product manager|product owner|product management|urun yonetici\w*|urun muduru|urun sahibi|product analyst|designer|design|tasarim\w*|ux|ui|grafik|graphic|creative|yaratici|animator|animasyon|illustrator|art director|3d artist|game design\w*|oyun tasarim\w*|product (specialist|operations?|marketing|owner|ops|associate|lead|support)|urun (uzmani|operasyon\w*|pazarlama\w*)`),
	mk(Software, `software|yazilim\w*|developer|gelistirici|programmer|programlama|programci|backend|back-end|frontend|front-end|full ?stack|web|mobile|mobil uygulama\w*|android|ios|flutter|react|java|python|golang|node|dotnet|c\+\+|c#|qa|sdet|test engineer|test muhendis\w*|quality assurance|game programmer|gameplay|unity|unreal|sde|swe|bilgisayar muhendis\w*|computer engineer\w*|product engineer\w*|solutions? architect|cozum mimar\w*`),

	// --- profession categories, specific → broad ---
	mk(Legal, `avukat\w*|hukuk\w*|lawyer|attorney|legal|paralegal|compliance|uyum|mevzuat\w*|noter\w*|kvkk|regulatory|patent\w*|marka vekili`),
	mk(SalesMarket, `(emlak|gayrimenkul) danisman\w*`),
	mk(SalesMarket, `market research\w*|pazar arastirma\w*`),
	mk(Education, `egitim\w*|education|training|okul\w*|school|anaokul\w*|kres|kindergarten|preschool|akademi\w*|academic|arastirmaci|researcher`),
	mk(CustomerSvc, `musteri (hizmet\w*|temsilci\w*|danisman\w*|iliskileri|destek\w*|deneyim\w*)|customer (service|support|care|experience|relations)|resepsiyon\w*|receptionist|front desk|front office|on buro|danisma|canli destek|live support|cagri`),
	mk(Finance, `muhasebe\w*|accountant\w*|accounting|finans\w*|finance|financial|banka\w*|bank|banker|banking|bankacilik|denetci\w*|denetim\w*|auditor|audit\w*|sigorta\w*|insurance|underwriter|aktuer\w*|actuar\w*|kredi\w*|credit|loan|vergi\w*|tax|smmm|ymm|mali (musavir\w*|isler|analist\w*)|hazine|treasury|yatirim\w*|investment|portfoy\w*|portfolio|borsa|controller|controlling|butce\w*|budget\w*|gise|veznedar|teller|tahsilat\w*|risk|ekonomist|economist`),
	mk(Public, `kamu|public sector|public policy|public administration|belediye\w*|municipal\w*|sosyal hizmet\w*|social work\w*|sosyal calisma\w*|psikolog\w*|psycholog\w*|psikolojik danisman\w*|ngo|stk|dernek\w*|vakif|charity|humanitarian|insani yardim|gonullu\w*|volunteer\w*|bakanlik\w*|ministry|valilik|government|devlet|memur\w*|civil servant|cocuk gelisim\w*|child development|aile danisman\w*`),
	mk(Media, `gazeteci\w*|journalist|muhabir\w*|reporter|correspondent|editor\w*|editoryal|broadcast\w*|fotograf\w*|photograph\w*|kameraman|cameraman|videographer|video\w*|kurgu\w*|muzik\w*|music\w*|muzisyen|musician|oyuncu\w*|actor|actress|sanat\w*|artist|ressam|seslendirme\w*|voice over|podcast\w*|yonetmen\w*|senarist|screenwriter|yazar\w*|writer|copywriter|metin yazar\w*|cevirmen\w*|translator|tercuman\w*|interpreter|redaktor\w*|dublaj|tiyatro|theatre|theater|sinema|film|produksiyon|yapimci|producer|radyo|radio|televizyon|television`),
	mk(Hospitality, `magaza\w*|store|retail|perakende\w*|kasiyer\w*|cashier|otel\w*|hotel|resort|concierge|turizm|tourism|tur rehber\w*|tour guide|seyahat|travel (agent|consultant)|restoran\w*|restaurant|kafe|cafe|satis danisman\w*|reyon\w*|supermarket|market (gorevlisi|personeli|calisani)|servis elemani`),
	mk(SalesMarket, `satis\w*|sales|pazarlama\w*|marketing|iletisim|communications?|sosyal medya|social media|icerik|content|reklam\w*|advertising|marka|brand|halkla iliskiler|public relations|pr|seo|sem|ppc|growth|e-?ticaret|e-?commerce|business development|is gelistirme|account (manager|executive)|hesap yonetici\w*|key account|musteri (yonetici\w*|basari\w*)|customer success|crm|partnerships?|is ortakligi|community|topluluk|evangelist|advocate|merchandis\w*|kategori yonetici\w*|category manager|revenue|gelir|pricing|fiyatlama|medya planlama\w*|media (planner|planning|buying)|medya satin alma|bayi\w*|dealer`),
	mk(HRAdmin, `insan kaynaklari|human resources|hr|ik|recruit\w*|ise alim\w*|talent\w*|bordro\w*|payroll|ozluk|people (operations|partner|team)|personel (sorumlusu|uzmani|muduru)`),
	mk(Engineering, `muhendis\w*|engineer\w*|engineering|mimar\w*|architect\w*|insaat\w*|construction|santiye\w*|harita\w*|surveyor|topograf\w*|autocad|teknik ressam|draftsman|kimyager|chemist|biyolog|biologist|ar-?ge|r&d`),
	mk(Operations, `lojistik\w*|logistics|depo\w*|warehouse|antrepo|tedarik\w*|supply chain|satin ?alma\w*|purchasing|procurement|buyer|operasyon\w*|operations?|planlama\w*|planning|planner|sevkiyat\w*|shipping|dagitim|distribution|stok\w*|inventory|envanter\w*|ithalat\w*|ihracat\w*|dis ticaret|foreign trade|import|export|gumruk\w*|customs|filo|fleet|kargo\w*|cargo|transport\w*|tasimacilik|nakliye\w*|freight|forwarder|proje (yonetici\w*|koordinator\w*|uzmani|asistani)|project (manager|coordinator|management)|program manager|is analist\w*|business analyst|business|consult\w*|danisman\w*|strateji\w*|strategy|kurumsal|corporate|management trainee|yonetici aday\w*|ihale\w*|tender`),
	mk(HRAdmin, `ofis\w*|office|idari|administrative|admin\w*|sekreter\w*|secretary|asistan\w*|assistant|arsiv\w*|archiv\w*|dokuman kontrol\w*|document control\w*`),
	mk(Manufacturing, `uretim\w*|production|imalat\w*|manufacturing|fabrika\w*|factory|bakim\w*|maintenance|kalite\w*|quality control|isci\w*|worker|montaj\w*|assembly|paketleme\w*|packaging|boya\w*|painter|marangoz\w*|carpenter|terzi\w*|tailor|dikis\w*|sewing|tekstil\w*|textile|temizlik\w*|cleaning|cleaner|bahcivan\w*|gardener`),
}

// FromTitle guesses the role category from a job title and optional
// department. It returns Other when nothing matches, never "".
func FromTitle(title, department string) string {
	t := textnorm.Fold(title)
	if c := match(t); c != "" {
		return c
	}
	if department != "" {
		if c := match(textnorm.Fold(department)); c != "" {
			return c
		}
	}
	return Other
}

// namesJob reports a job, not only a department, in front of "recruiter".
func namesJob(s string) bool {
	return match(s) != "" && (reJobNoun.MatchString(s) || !reFieldName.MatchString(s))
}

func match(folded string) string {
	for _, r := range rules {
		if r.re == reLateRecruiter {
			if m := r.re.FindStringSubmatch(folded); m != nil && !namesJob(m[1]) && !reByRecruiter.MatchString(folded) {
				return r.cat
			}
			continue
		}
		if r.re.MatchString(folded) {
			return r.cat
		}
	}
	return ""
}
