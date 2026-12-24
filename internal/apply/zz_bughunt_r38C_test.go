package apply

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// r38cNurse worked in two jobs of 3.7 and 7 years, with a start date that
// has a day.
func r38cNurse() *profile.Profile {
	p := profile.New()
	p.Basics = profile.Basics{Name: "Ayşe Örnek", City: "Van"}
	p.Experience = []profile.Experience{
		{Company: "Van Bölge Hastanesi", Role: "Hemşire", Type: "full_time", Start: "2018-03", End: "2025-02", Bullets: []profile.Bullet{{Text: "12 yataklı ünitede hasta takibi yaptı"}}},
		{Company: "İpekyolu Tıp Merkezi", Role: "Hemşire", Type: "full_time", Start: "2014-07", End: "2018-02", Bullets: []profile.Bullet{{Text: "Alman hastaların kabulünü yaptı"}}},
	}
	p.Languages = []profile.Language{{Language: "İngilizce", Level: "B1"}}
	p.Licences = []profile.Licence{{Name: "Sürücü belgesi", Class: "B", Expires: "2026-11"}}
	p.Preferences.RoleCategories = []string{"healthcare"}
	p.Preferences.EarliestStart = "2099-03-15"
	profile.Normalize(p)
	return p
}

func r38cFlags(p *profile.Profile, text, note string) string {
	var ids, out []string
	for _, f := range profile.Facts(p) {
		if f.Kind == "experience" {
			ids = append(ids, f.ID)
		}
	}
	j := model.Job{Title: "Hemşire", Company: "Şifa Hastanesi", DescriptionText: "Almanca bilen hemşire arıyoruz."}
	for _, f := range LetterFlags(p, j, Letter{Text: text, FactIDs: ids, Note: note}) {
		out = append(out, f.Severity+" "+f.Term)
	}
	return strings.Join(out, "; ")
}

// True statements about time were "invented numbers": the day of the start date,
// whole years of a total of 10.5, and the time in one job.
func TestBughuntR38CTrueTimes(t *testing.T) {
	p := r38cNurse()
	for text, want := range map[string]string{
		"15 Mart 2099 tarihinden itibaren başlayabilirim.":                    "",
		"I can start on March 15, 2099.":                                      "",
		"10 yılı aşkın deneyimim var.":                                        "",
		"I have more than ten years of experience.":                           "",
		"Van Bölge Hastanesi'nde yedi yıl çalıştım.":                          "",
		"I worked there for seven years, and for almost 4 years before that.": "",
		"Sayın Şifa Hastanesi Yetkilileri,":                                   "",
		"I have 20 years of experience.":                                      "error 20",
		"I ran 7 stations for 7 years.":                                       "error 7",
		"On hastaya baktım, seven patients a day.":                            "error seven",
		"In 2016 I led nobody.":                                               "error 2016; warn led",
		"Hemşire olarak 12 yataklı ünitede 13 yıl çalıştım.":                  "error 13",
	} {
		if got := r38cFlags(p, text, ""); got != want {
			t.Errorf("%s\n got %q\nwant %q", text, got, want)
		}
	}
}

// An invented language passed without any flag.
func TestBughuntR38CInventedLanguage(t *testing.T) {
	p := r38cNurse()
	for text, want := range map[string]string{
		"Akıcı Rusça konuşuyorum.":     "error Rusça",
		"Rusça biliyorum.":             "error Rusça",
		"I am fluent in French.":       "error French",
		"I speak English and Turkish.": "",
		"İngilizce biliyorum.":         "",
		"I admitted German patients.":  "", // "Alman hastalar"
		"Polish the letter.":           "",
	} {
		if got := r38cFlags(p, text, ""); got != want {
			t.Errorf("%s\n got %q\nwant %q", text, got, want)
		}
	}
	p.Experience[1].Bullets[0].Text = "Hastaların kabulünü yaptı"
	if got := r38cFlags(p, "Almanca biliyorum.", ""); got != "warn Almanca" { // only the posting has it
		t.Error(got)
	}
}

// "**Led** a team" became "Led** a team", and "**15%**" was printed with its marks.
func TestBughuntR38CBoldMarks(t *testing.T) {
	for in, want := range map[string]string{
		"- **Cut** waste by **15%**": "Cut waste by 15%",
		"* Ran 2 shifts":             "Ran 2 shifts",
		"Wrote C code with a**b":     "Wrote C code with a**b",
	} {
		if got := cleanLine(in); got != want {
			t.Errorf("%q -> %q", in, got)
		}
	}
	r := &fakeRunner{answers: map[string]string{"apply_letter": `{"text":"Sayın Yetkili, **Hemşire** ` + strings.Repeat("kelime ", 50) + `","fact_ids":[]}`}}
	l, err := (&Generator{LLM: r}).Letter(context.Background(), r38cNurse(), model.Job{}, "tr", nil, Selection{}, "")
	if err != nil || strings.Contains(l.Text, "*") {
		t.Errorf("%q %v", l.Text, err)
	}
}

// "Yes, I hold a driving licence" for one whose validity is over.
func TestBughuntR38CExpiredLicence(t *testing.T) {
	p := r38cNurse()
	j := model.Job{Title: "Şoför", DescriptionText: "B sınıfı ehliyet"}
	for _, c := range []struct {
		expires, now string
		yes          bool
	}{{"2026-11", "2026-12-01", false}, {"2026-11", "2026-11-30", true}, {"2026", "2026-12-31", true}, {"2025", "2026-01-01", false}, {"", "2026-01-01", true}} {
		p.Licences[0].Expires = c.expires
		now, _ := time.Parse(time.DateOnly, c.now)
		items, _ := baseAnswers(p, j, "tr", now)
		for _, it := range items {
			if it.Key == QDrivingLicence && (it.Text != "") != c.yes {
				t.Errorf("%+v: %q (%s)", c, it.Text, it.Note)
			}
			if it.Key == QDrivingLicence && !c.yes && !strings.Contains(it.Note, c.expires) {
				t.Errorf("%+v: note %q", c, it.Note)
			}
		}
	}
	if len(p.Licences) != 1 {
		t.Error("the profile changed")
	}
}
