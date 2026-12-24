package profile

import (
	"encoding/json"
	"testing"
)

func r29cImport(t *testing.T, cur *Profile, cv, doc string) ImportProposal {
	t.Helper()
	var r cvResult
	if err := json.Unmarshal([]byte(doc), &r); err != nil {
		t.Fatal(err)
	}
	return buildProposal(cur, r, cv)
}

// Another degree of the same school is not "already in the profile".
func TestBughuntR29COtherDegree(t *testing.T) {
	const school = "Örnek Üniversitesi"
	for _, c := range []struct {
		have, next Education
		dup        bool
	}{
		{Education{Degree: "Ön lisans", Field: "Adalet", Start: "2010"}, Education{Degree: "Lisans", Field: "Kamu Yönetimi", Start: "2013"}, false},
		{Education{Degree: "Yüksek Lisans", Field: "Hukuk", Start: "2015"}, Education{Degree: "Doktora", Field: "Hukuk", Start: "2018"}, false},
		{Education{Degree: "MSc", Field: "Physics", Start: "2015"}, Education{Degree: "Ph.D.", Field: "Physics", Start: "2018"}, false},
		{Education{Degree: "Lisans", Field: "İktisat", Start: "2008"}, Education{Degree: "Lisans", Field: "Sosyoloji", Start: "2014"}, false},
		{Education{Degree: "Lisans", Field: "Hemşirelik", FieldEN: "Nursing", Start: "2008"}, Education{Degree: "Bachelor", Field: "Nursing", Start: "2009"}, true},
		{Education{Degree: "Lisans", Field: "Hemşirelik", Start: "2008"}, Education{Degree: "BSc", Field: "Nursing", Start: "2008"}, true},
		{Education{Degree: "Lisans", Field: "Hukuk"}, Education{Field: "Hukuk", Start: "2014"}, true},
	} {
		c.have.School, c.next.School = school, school
		b, _ := json.Marshal(map[string]any{"education": []any{map[string]any{"school": school, "degree": c.next.Degree, "field": c.next.Field, "start": c.next.Start, "quote": school}}})
		cv := school + " " + c.next.Degree + " " + c.next.Field + " " + c.next.Start
		p := r29cImport(t, &Profile{Education: []Education{c.have}}, cv, string(b))
		if len(p.Changes) != 1 || p.Changes[0].Duplicate != c.dup {
			t.Errorf("%s then %s: %+v, want duplicate %v", c.have.Degree, c.next.Degree, p.Changes, c.dup)
		}
	}
}

func TestBughuntR29CPostgradNames(t *testing.T) {
	for _, d := range []string{"Ph.D.", "PhD in Law", "M.A.", "MA", "M.Sc.", "LL.M.", "MBA", "Tezsiz Yüksek Lisans", "Doctorate", "Lisansüstü", "Master of Arts"} {
		if !IsPostgrad(d) {
			t.Errorf("%q is a postgraduate degree", d)
		}
	}
	for _, d := range []string{"Lisans", "Ön lisans", "B.A.", "BSc", "Lise", "Associate", "LL.B.", "Meslek lisesi", ""} {
		if IsPostgrad(d) {
			t.Errorf("%q is no postgraduate degree", d)
		}
	}
}

// The English CV of somebody whose profile has confirmed English labels names
// the same school, job, skill, languages and papers.
func TestBughuntR29CTranslatedLabels(t *testing.T) {
	cur := &Profile{
		Education:      []Education{{ID: "edu.a", School: "Örnek Üniversitesi", SchoolEN: "Sample University", Degree: "Lisans", Start: "2010"}},
		Experience:     []Experience{{ID: "exp.a", Company: "Şehir Hastanesi", CompanyEN: "City Hospital", Role: "Hemşire", RoleEN: "Nurse", Start: "2015-02"}},
		Skills:         []SkillGroup{{Name: "x", Items: []Skill{{ID: "skill.a", Name: "Hasta bakımı", NameEN: "Patient care"}}}},
		Languages:      []Language{{ID: "lang.a", Language: "İngilizce", Level: "B2"}},
		Certifications: []Certification{{ID: "cert.a", Name: "Temel Yaşam Desteği", NameEN: "Basic Life Support"}},
	}
	cv := "Sample University, Bachelor, 2010\nNurse, City Hospital, 2015\nPatient care\nEnglish B2, Arabic\nBasic Life Support"
	p := r29cImport(t, cur, cv, `{
	 "education":[{"school":"Sample University","degree":"Bachelor","start":"2010","quote":"Sample University, Bachelor"}],
	 "experience":[{"company":"City Hospital","role":"Nurse","type":"full_time","start":"2015","quote":"Nurse, City Hospital"}],
	 "skills":[{"name":"Patient care","quote":"Patient care"}],
	 "languages":[{"language":"English","level":"B2","quote":"English B2"},{"language":"Arabic","quote":"Arabic"}],
	 "certifications":[{"name":"Basic Life Support","quote":"Basic Life Support"}]}`)
	if len(p.Changes) != 6 {
		t.Fatalf("%d changes, %d dropped", len(p.Changes), p.Dropped)
	}
	for _, c := range p.Changes {
		if want := c.Title != "Arabic"; c.Duplicate != want {
			t.Errorf("%s %q: duplicate = %v", c.Section, c.Title, c.Duplicate)
		}
	}
}

// A language level comes from the CV, not from the model's guess.
func TestBughuntR29CLanguageLevel(t *testing.T) {
	for _, c := range []struct{ line, level, want string }{
		{"İngilizce: iyi", "B2", ""},
		{"Türkçe, İngilizce", "native", ""},
		{"İngilizce: B2+", "B2", "B2"},
		{"English (c1)", "C1", "C1"},
		{"Türkçe (Ana Dili)", "native", "native"},
		{"Turkish: mother tongue", "Native", "native"},
	} {
		b, _ := json.Marshal(map[string]any{"languages": []any{map[string]string{"language": "X", "level": c.level, "quote": c.line}}})
		p := r29cImport(t, New(), c.line, string(b))
		var l Language
		if len(p.Changes) == 1 {
			_ = json.Unmarshal([]byte(p.Changes[0].Payload), &l)
		}
		if len(p.Changes) != 1 || l.Level != c.want {
			t.Errorf("%q with level %q: got %q, want %q", c.line, c.level, l.Level, c.want)
		}
	}
}

// LaTeX and Word divide words at the end of a line; the quote has them whole.
func TestBughuntR29CDividedWords(t *testing.T) {
	cv := "Teacher, Sample School\nPrepared the lesson plans and man-\naged two class-\n  rooms of the Yılmaz-\nÖztürk building"
	for q, want := range map[string]int{
		"Prepared the lesson plans and managed two classrooms":  1,
		"Prepared the lesson plans and man-\naged two class-\n": 1,
		"managed three classrooms":                              0,
		"of the YılmazÖztürk building":                          0,
	} {
		b, _ := json.Marshal(map[string]any{"experience": []any{map[string]any{"company": "Sample School", "role": "Teacher", "type": "unknown", "quote": "Teacher, Sample School",
			"bullets": []any{map[string]any{"text": "Planned lessons", "tech": []string{}, "quote": q}}}}})
		p := r29cImport(t, New(), cv, string(b))
		var x Experience
		_ = json.Unmarshal([]byte(p.Changes[0].Payload), &x)
		if len(x.Bullets) != want {
			t.Errorf("quote %q: %d bullets, want %d", q, len(x.Bullets), want)
		}
	}
}
