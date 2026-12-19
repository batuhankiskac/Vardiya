package profile

import (
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/roles"
)

// Issue severities.
const (
	SevError   = "error"   // the profile cannot be saved
	SevWarning = "warning" // saved, but worth fixing
)

// Issue is one validation finding; Path points into the profile
// ("experience[0].bullets[1].text").
type Issue struct {
	Path     string `json:"path"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
}

var (
	datePattern = regexp.MustCompile(`^\d{4}(-(0[1-9]|1[0-2])(-(0[1-9]|[12]\d|3[01]))?)?$`)
	cefr        = map[string]bool{"A1": true, "A2": true, "B1": true, "B2": true, "C1": true, "C2": true, "native": true}
	skillLevels = map[string]bool{"": true, "beginner": true, "intermediate": true, "advanced": true}
	empTypes    = map[string]bool{"internship": true, "new_grad": true, "full_time": true, "part_time": true, "contract": true}
	expTypes    = map[string]bool{"": true, "internship": true, "part_time": true, "full_time": true, "freelance": true, "volunteer": true,
		"apprenticeship": true, "seasonal": true, "self_employed": true}
	careerStages = map[string]bool{"": true, StageStudent: true, StageNewGrad: true, StageExperienced: true, StageCareerChange: true}
	// monthPattern is YYYY or YYYY-MM (licence dates carry no day).
	monthPattern = regexp.MustCompile(`^\d{4}(-(0[1-9]|1[0-2]))?$`)
)

// ExperienceTypes lists the valid Experience.Type values ("" = not stated).
var ExperienceTypes = []string{"full_time", "part_time", "internship", "apprenticeship", "seasonal", "freelance", "self_employed", "volunteer"}

// CareerStages lists the valid Preferences.CareerStage values ("" = derive).
var CareerStages = []string{StageStudent, StageNewGrad, StageExperienced, StageCareerChange}

// HasErrors reports whether any issue is an error.
func HasErrors(issues []Issue) bool {
	for _, i := range issues {
		if i.Severity == SevError {
			return true
		}
	}
	return false
}

// Validate checks a normalized profile. It never mutates p.
func Validate(p *Profile) []Issue {
	var out []Issue
	add := func(sev, path, format string, a ...any) {
		out = append(out, Issue{Path: path, Message: fmt.Sprintf(format, a...), Severity: sev})
	}
	date := func(path, v string) {
		if v != "" && !datePattern.MatchString(v) {
			add(SevError, path, "tarih YYYY, YYYY-AA veya YYYY-AA-GG biçiminde olmalı: %q", v)
		}
	}
	span := func(path, start, end string) {
		if start != "" && end != "" && datePattern.MatchString(start) && datePattern.MatchString(end) && end < start {
			add(SevError, path+".end", "bitiş tarihi başlangıçtan önce")
		}
	}
	ids := map[string]string{}
	id := func(path, v string) {
		switch {
		case v == "":
			add(SevError, path, "kimlik boş")
		case !idPattern.MatchString(v):
			add(SevError, path, "kimlik küçük harf/rakam/tire ve noktalardan oluşmalı: %q", v)
		default:
			if prev, dup := ids[v]; dup {
				add(SevError, path, "kimlik %q zaten %s için kullanılıyor", v, prev)
			}
			ids[v] = path
		}
	}

	b := p.Basics
	if b.Name == "" {
		add(SevWarning, "basics.name", "ad soyad boş")
	}
	if b.Email != "" {
		if _, err := mail.ParseAddress(b.Email); err != nil {
			add(SevError, "basics.email", "e-posta adresi geçersiz: %q", b.Email)
		}
	}
	for i, l := range b.Links {
		if u, err := url.Parse(l.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			add(SevError, fmt.Sprintf("basics.links[%d].url", i), "bağlantı http(s) adresi olmalı: %q", l.URL)
		}
	}

	for i, e := range p.Education {
		path := fmt.Sprintf("education[%d]", i)
		id(path+".id", e.ID)
		if e.School == "" {
			add(SevError, path+".school", "okul adı boş")
		}
		date(path+".start", e.Start)
		date(path+".end", e.End)
		span(path, e.Start, e.End)
		scale := e.GPAScale
		if scale == 0 {
			scale = 4
		}
		if e.GPAScale < 0 || e.GPA < 0 || e.GPA > scale {
			add(SevError, path+".gpa", "not ortalaması 0 ile ölçek (%.4g) arasında olmalı", scale)
		}
		if e.ClassYear < 0 || e.ClassYear > 7 {
			add(SevError, path+".class_year", "sınıf 1 ile 7 arasında olmalı")
		}
	}
	for i, e := range p.Experience {
		path := fmt.Sprintf("experience[%d]", i)
		id(path+".id", e.ID)
		if e.Company == "" {
			add(SevError, path+".company", "kurum adı boş")
		}
		if !expTypes[e.Type] {
			add(SevError, path+".type", "tür şunlardan biri olmalı: %s; verilen: %q", strings.Join(ExperienceTypes, ", "), e.Type)
		}
		date(path+".start", e.Start)
		date(path+".end", e.End)
		span(path, e.Start, e.End)
		bullets(&out, path, e.Bullets, ids)
	}
	for i, e := range p.Projects {
		path := fmt.Sprintf("projects[%d]", i)
		id(path+".id", e.ID)
		date(path+".start", e.Start)
		date(path+".end", e.End)
		span(path, e.Start, e.End)
		if e.URL != "" {
			if u, err := url.Parse(e.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				add(SevError, path+".url", "bağlantı http(s) adresi olmalı: %q", e.URL)
			}
		}
		bullets(&out, path, e.Bullets, ids)
	}
	for gi, g := range p.Skills {
		if g.Name == "" {
			add(SevWarning, fmt.Sprintf("skills[%d].name", gi), "beceri grubunun adı boş")
		}
		for i, s := range g.Items {
			path := fmt.Sprintf("skills[%d].items[%d]", gi, i)
			id(path+".id", s.ID)
			if !skillLevels[s.Level] {
				add(SevError, path+".level", "seviye beginner, intermediate veya advanced olmalı: %q", s.Level)
			}
		}
	}
	for i, e := range p.Languages {
		path := fmt.Sprintf("languages[%d]", i)
		id(path+".id", e.ID)
		if e.Level != "" && !cefr[e.Level] {
			add(SevError, path+".level", "seviye A1-C2 veya native olmalı: %q", e.Level)
		}
	}
	for i, e := range p.Certifications {
		path := fmt.Sprintf("certifications[%d]", i)
		id(path+".id", e.ID)
		date(path+".date", e.Date)
	}
	for i, e := range p.Licences {
		path := fmt.Sprintf("licences[%d]", i)
		id(path+".id", e.ID)
		if e.Name == "" {
			add(SevError, path+".name", "ehliyet/lisans adı boş")
		}
		for _, f := range []struct{ key, v string }{{".date", e.Date}, {".expires", e.Expires}} {
			if f.v != "" && !monthPattern.MatchString(f.v) {
				add(SevError, path+f.key, "tarih YYYY veya YYYY-AA biçiminde olmalı: %q", f.v)
			}
		}
		if e.Date != "" && e.Expires != "" && monthPattern.MatchString(e.Date) && monthPattern.MatchString(e.Expires) && e.Expires < e.Date {
			add(SevError, path+".expires", "geçerlilik bitişi veriliş tarihinden önce")
		}
	}
	for i, e := range p.Answers {
		path := fmt.Sprintf("answer_bank[%d]", i)
		id(path+".id", e.ID)
		if e.Question == "" {
			add(SevError, path+".question", "soru boş")
		}
	}

	pr := p.Preferences
	if !careerStages[pr.CareerStage] {
		add(SevError, "preferences.career_stage", "kariyer aşaması şunlardan biri olmalı: %s; verilen: %q", strings.Join(CareerStages, ", "), pr.CareerStage)
	}
	for _, l := range pr.SeniorityLevels {
		if !slices.Contains(SeniorityLevels, l) {
			add(SevError, "preferences.seniority_levels", "bilinmeyen kıdem düzeyi: %q (geçerli: %s)", l, strings.Join(SeniorityLevels, ", "))
		}
	}
	for _, r := range pr.RoleCategories {
		if !roles.Valid(r) {
			add(SevError, "preferences.role_categories", "bilinmeyen rol kategorisi: %q", r)
		}
	}
	for _, t := range pr.EmploymentTypes {
		if !empTypes[t] {
			add(SevError, "preferences.employment_types", "bilinmeyen çalışma türü: %q", t)
		}
	}
	for _, l := range pr.ApplicationLanguages {
		if l != "tr" && l != "en" {
			add(SevError, "preferences.application_languages", "başvuru dili tr veya en olmalı: %q", l)
		}
	}
	date("preferences.earliest_start", pr.EarliestStart)
	if pr.InternshipMonthsMin < 0 || pr.InternshipMonthsMax < 0 || (pr.InternshipMonthsMax > 0 && pr.InternshipMonthsMin > pr.InternshipMonthsMax) {
		add(SevError, "preferences.internship_months_min", "staj süresi aralığı tutarsız")
	}
	if p.Empty() {
		add(SevWarning, "", "profil boş: eğitim, deneyim, proje veya beceri ekleyin")
	}
	return out
}

func bullets(out *[]Issue, path string, bs []Bullet, ids map[string]string) {
	for i, b := range bs {
		bp := fmt.Sprintf("%s.bullets[%d]", path, i)
		switch {
		case b.ID == "" || !idPattern.MatchString(b.ID):
			*out = append(*out, Issue{Path: bp + ".id", Message: fmt.Sprintf("madde kimliği geçersiz: %q", b.ID), Severity: SevError})
		default:
			if prev, dup := ids[b.ID]; dup {
				*out = append(*out, Issue{Path: bp + ".id", Message: fmt.Sprintf("kimlik %q zaten %s için kullanılıyor", b.ID, prev), Severity: SevError})
			}
			ids[b.ID] = bp
		}
	}
}
