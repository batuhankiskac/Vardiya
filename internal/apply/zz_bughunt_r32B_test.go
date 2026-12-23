package apply

import (
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The bank answer to another question turned around or falsified the answer.
func TestBughuntR32BBankOtherQuestion(t *testing.T) {
	j := model.Job{Title: "Satış Temsilcisi", DescriptionText: "Seyahat, vardiya, taşınmaya uygun adaylar. Travel and shift work."}
	for _, c := range []struct {
		key, q string
		used   bool
	}{
		{QTravel, "Seyahat engeliniz var mı?", false},
		{QTravel, "Do you have any travel restrictions?", false},
		{QTravel, "Seyahat edebilir misiniz?", true},
		{QTravel, "Are you able to travel?", true},
		{QShiftWork, "Vardiyalı çalışmanıza engel bir durum var mı?", false},
		{QShiftWork, "Vardiyalı çalışabilir misiniz?", true},
		{QRelocation, "Taşınmanıza engel bir durum var mı?", false},
		{QRelocation, "Taşınmayı düşünür müsünüz?", true},
		{QSalary, "Son maaşınız ne kadardı?", false},
		{QSalary, "En son aldığınız maaş nedir?", false},
		{QSalary, "Şu an ne kadar maaş alıyorsunuz?", false},
		{QSalary, "What is your present salary?", false},
		{QSalary, "Maaş beklentiniz nedir?", true},
		{QSalary, "Almak istediğiniz maaş nedir?", true},
		{QSalary, "What is your desired salary?", true},
		{QAvailability, "Haftada kaç gün müsaitsiniz?", false},
		{QAvailability, "How many days per week are you available?", false},
		{QAvailability, "Görüşme için ne zaman müsaitsiniz?", false},
		{QAvailability, "When are you available for an interview?", false},
		{QAvailability, "Kaç gün içinde başlayabilirsiniz?", true},
		{QAvailability, "Ne zaman müsait olursunuz?", true},
		{QAvailability, "When are you available?", true},
	} {
		p := profile.New()
		p.Answers = []profile.Answer{{ID: "ans.1", Question: c.q, Answer: "the bank answer"}}
		items, _ := baseAnswers(p, j, "tr", time.Now())
		if got := r8bAnswer(items, c.key).Text == "the bank answer"; got != c.used {
			t.Errorf("%s: answer to %q used = %v, want %v", c.key, c.q, got, c.used)
		}
	}
}

// With both languages in the bank, the form got the first answer.
func TestBughuntR32BBankLanguage(t *testing.T) {
	p := profile.New()
	p.Answers = []profile.Answer{
		{ID: "ans.1", Question: "Maaş beklentiniz nedir?", Answer: "60.000 TL net"},
		{ID: "ans.2", Question: "What are your salary expectations?", Answer: "60,000 TRY net per month"},
		{ID: "ans.3", Question: "Ne zaman başlayabilirsiniz?", Answer: "Hemen."},
	}
	for lang, want := range map[string]string{"tr": "60.000 TL net", "en": "60,000 TRY net per month"} {
		items, _ := baseAnswers(p, model.Job{}, lang, time.Now())
		if got := r8bAnswer(items, QSalary).Text; got != want {
			t.Errorf("%s form: %q, want %q", lang, got, want)
		}
		if got := r8bAnswer(items, QAvailability).Text; got != "Hemen." { // the only one there is
			t.Errorf("%s form: availability %q", lang, got)
		}
	}
}

func TestBughuntR32BDrivingLicenceAnswer(t *testing.T) {
	for _, c := range []struct {
		l      profile.Licence
		tr, en string
	}{
		// A forklift licence is no driving licence.
		{profile.Licence{Name: "Forklift ehliyeti"}, "", ""},
		{profile.Licence{Name: "Forklift driver certificate"}, "", ""},
		{profile.Licence{Name: "İş makinesi ehliyeti"}, "", ""},
		{profile.Licence{Name: "İş makinesi sürücü belgesi", Class: "G"}, "Evet, G sınıfı sürücü belgem var.", "Yes, I hold a driving licence (class G)."},
		{profile.Licence{Name: "B sınıfı ehliyet ve forklift belgesi"}, "Evet, sürücü belgem var (B sınıfı ehliyet ve forklift belgesi).", "Yes, I hold a driving licence (B sınıfı ehliyet ve forklift belgesi)."},
		{profile.Licence{Name: "Sürücü belgesi", Class: "B"}, "Evet, B sınıfı sürücü belgem var.", "Yes, I hold a driving licence (class B)."},
		{profile.Licence{Name: "Sürücü belgesi", Class: "B sınıfı"}, "Evet, B sınıfı sürücü belgem var.", "Yes, I hold a driving licence (class B)."},
		{profile.Licence{Name: "Driving licence", Class: "Class B"}, "Evet, B sınıfı sürücü belgem var.", "Yes, I hold a driving licence (class B)."},
		{profile.Licence{Name: "B sınıfı ehliyet"}, "Evet, sürücü belgem var (B sınıfı ehliyet).", "Yes, I hold a driving licence (B sınıfı ehliyet)."},
		{profile.Licence{Name: "Hemşirelik lisansı"}, "", ""},
	} {
		p := profile.New()
		p.Licences = []profile.Licence{c.l}
		profile.Normalize(p)
		if got, _ := profileAnswerFor(p, QDrivingLicence, "tr"); got != c.tr {
			t.Errorf("%s %q tr: %q, want %q", c.l.Name, c.l.Class, got, c.tr)
		}
		if got, _ := profileAnswerFor(p, QDrivingLicence, "en"); got != c.en {
			t.Errorf("%s %q en: %q, want %q", c.l.Name, c.l.Class, got, c.en)
		}
	}
}

// A start date that has passed was still offered ("from June 2026" in December).
func TestBughuntR32BPastStart(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	p := profile.New()
	p.Preferences.CareerStage = profile.StageExperienced
	for _, c := range []struct{ start, notice, tr, en, line string }{
		{"2026-06", "", "Hemen başlayabilirim.", "I can start immediately.", "earliest start: immediately"},
		{"2026-12-23", "", "Hemen başlayabilirim.", "I can start immediately.", "earliest start: immediately"},
		{"2026-06", "2 hafta", "İhbar sürem: 2 hafta.", "My notice period is 2 hafta.", "notice period: 2 hafta"},
		{"2027-02", "", "Şubat 2027 tarihinden itibaren başlayabilirim.", "I can start from February 2027.", "earliest start: 2027-02"},
		{"2026-12-28", "", "28 Aralık 2026 tarihinden itibaren başlayabilirim.", "I can start from 28 December 2026.", "earliest start: 2026-12-28"},
	} {
		p.Preferences.EarliestStart, p.Preferences.NoticePeriod = c.start, c.notice
		if got := availabilityAnswer(p, model.Job{}, "tr", now); got != c.tr {
			t.Errorf("%s: %q, want %q", c.start, got, c.tr)
		}
		if got := availabilityAnswer(p, model.Job{}, "en", now); got != c.en {
			t.Errorf("%s: %q, want %q", c.start, got, c.en)
		}
		if got := availabilityLine(p, model.Job{}, now); got != c.line {
			t.Errorf("%s: prompt line %q, want %q", c.start, got, c.line)
		}
	}
}

// Turkish titles carry a suffix ("Satış Uzmanı", "Takım Lideri"), and a job
// held today is written in the present tense.
func TestBughuntR32BInflationSuffix(t *testing.T) {
	lx := NewLexicon(nil)
	for _, c := range []struct {
		src, out string
		flagged  bool
	}{
		{"Satış Uzmanı", "Worked as a sales expert.", false},
		{"Takım lideri olarak çalıştım", "Worked as a team leader.", false},
		{"12 personel yönetiyorum", "Managed 12 employees.", false},
		{"12 personeli yönettiğim mağaza", "Managed 12 employees.", false},
		{"Manage a team of 5 nurses", "Managed a team of 5 nurses.", false},
		{"Yönetmeliklere uygun çalıştım", "Managed the regulations.", true},
		{"Yönetmen yardımcısı", "Managed the set.", true},
		{"Satış temsilcisi", "Worked as a sales expert.", true},
		{"Ekipte çalıştım", "Worked as a team leader.", true},
		{"12 personelle çalıştım", "Managed 12 employees.", true},
		{"Tank ve boru montajı", "Lead installer of tanks.", true},
	} {
		got := strings.Contains(kinds(Check(lx, c.out, Corpus{Source: []string{c.src}, Profile: []string{c.src}})), FlagInflation)
		if got != c.flagged {
			t.Errorf("%q from %q: inflation = %v, want %v", c.out, c.src, got, c.flagged)
		}
	}
}

// Names that stay as they are must not be counted as untranslated.
func TestBughuntR32BUntranslated(t *testing.T) {
	p := profile.New()
	p.Skills = []profile.SkillGroup{{Name: "Beceriler", NameEN: "Skills", Items: []profile.Skill{{Name: "Excel"}, {Name: "SAP"}, {Name: "Python"}}}}
	if n := untranslated(p, "en"); n != 0 {
		t.Errorf("%d product names reported as untranslated", n)
	}
	p.Skills[0].Items = []profile.Skill{{Name: "Muhasebe"}, {Name: "İSG"}, {Name: "Bordro"}}
	if n := untranslated(p, "en"); n != 3 {
		t.Errorf("%d of 3 Turkish skills reported as untranslated", n)
	}
}
