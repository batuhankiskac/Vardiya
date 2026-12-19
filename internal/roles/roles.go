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

// rules are checked in order: the first matching category wins, so more
// specific categories (security, hardware) come before the broad ones.
// Patterns run on textnorm.Fold output (ASCII, lower case).
var rules = []struct {
	cat string
	re  *regexp.Regexp
}{
	{Security, regexp.MustCompile(`\b(security|siber|cyber|guvenlik|pentest|penetration|infosec|soc analyst|appsec|malware|kriptografi|cryptograph\w*)\b`)},
	{Hardware, regexp.MustCompile(`\b(embedded|gomulu|firmware|fpga|asic|vlsi|hardware|donanim|elektronik|electronics|electrical|elektrik|pcb|rtl|mekatronik|mechatronics?|robotics?|robotik|otomasyon|iot|plc|telecom|telekom\w*|rf|antenna|anten)\b`)},
	{DevOps, regexp.MustCompile(`\b(devops|devsecops|sre|site reliability|cloud|bulut|platform engineer\w*|infrastructure|altyapi|sysadmin|system administrator|sistem yonetici\w*|sistem muhendis\w*|network|ag muhendis\w*|kubernetes|mlops|dba|database administrator|veritabani yonetici\w*|it support|bilgi islem|helpdesk)\b`)},
	{Data, regexp.MustCompile(`\b(data|veri|machine learning|makine ogrenme\w*|ml|ai|yapay zeka|analytics|analitik|bi|business intelligence|nlp|computer vision|goruntu isleme|deep learning|derin ogrenme|llm|istatistik|statistic\w*|quant\w*|scientist|etl)\b`)},
	{Product, regexp.MustCompile(`\b(product manager|product owner|product management|urun yonetici\w*|urun muduru|urun sahibi|product analyst|designer|design|tasarim\w*|ux|ui|grafik|graphic|creative|yaratici|animator|animasyon|illustrator|art director|3d artist|game design\w*|oyun tasarim\w*|product (specialist|operations?|marketing|owner|ops|associate|lead|support)|urun (uzmani|operasyon\w*|pazarlama\w*))\b`)},
	{Software, regexp.MustCompile(`\b(software|yazilim|developer|gelistirici|programmer|programlama|backend|back-end|frontend|front-end|full ?stack|web|mobile|mobil|android|ios|flutter|react|java|python|golang|node|dotnet|c\+\+|c#|qa|sdet|test engineer|test muhendis\w*|quality assurance|game programmer|gameplay|unity|unreal|engineer|muhendis\w*|engineering|sde|swe)\b`)},
	{Business, regexp.MustCompile(`\b(marketing|pazarlama|sales|satis|finans\w*|finance|financial|insan kaynaklari|human resources|hr|recruit\w*|ise alim|talent acquisition|muhasebe|accounting|accountant|denetim|audit\w*|operasyon\w*|operations?|lojistik|logistics|tedarik|supply chain|procurement|satin alma|hukuk|legal|musteri\w*|customer|kurumsal|corporate|communications?|iletisim|sosyal medya|social media|content|icerik|business|is gelistirme|ticari|hesap yonetici\w*|account manager|ofis|asistan\w*|assistant|administrative|idari|risk|kredi|bankacilik|banking|sigorta|insurance|egitim|training|danisman\w*|consultant|consulting|stratejist|strategy|stratejik|planlama|planning|muhendis yardimcisi|growth|specialist|uzman\w*|success|basari|talent|partnerships?|is ortakligi|community|topluluk|evangelist|advocate|merchandis\w*|e-?commerce|e-?ticaret|revenue|gelir|pricing|fiyatlama)\b`)},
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

func match(folded string) string {
	for _, r := range rules {
		if r.re.MatchString(folded) {
			return r.cat
		}
	}
	return ""
}
