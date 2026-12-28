package profile

import (
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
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
	add := func(sev, path, key string, a ...any) { // key is an i18n message key
		out = append(out, Issue{Path: path, Message: i18n.L(key, a...), Severity: sev})
	}
	date := func(path, v string) {
		if v != "" && !datePattern.MatchString(v) {
			add(SevError, path, "profile.val.dateMustBeYyyyYyyy", v)
		}
	}
	span := func(path, start, end string) {
		if start != "" && end != "" && datePattern.MatchString(start) && datePattern.MatchString(end) && endsBefore(start, end) {
			add(SevError, path+".end", "profile.val.theEndDateIsBefore")
		}
	}
	ids := map[string]string{}
	id := func(path, v string) {
		switch {
		case v == "":
			add(SevError, path, "profile.val.idIsEmpty")
		case !idPattern.MatchString(v):
			add(SevError, path, "profile.val.idMustConsistOfLowercase", v)
		default:
			if prev, dup := ids[v]; dup {
				add(SevError, path, "profile.val.idIsAlreadyUsedFor", v, prev)
			}
			ids[v] = path
		}
	}

	b := p.Basics
	if b.Name == "" {
		add(SevWarning, "basics.name", "profile.val.fullNameIsEmpty")
	}
	if b.Email != "" {
		if _, err := mail.ParseAddress(b.Email); err != nil {
			add(SevError, "basics.email", "profile.val.invalidEmailAddress", b.Email)
		}
	}
	for i, l := range b.Links {
		if u, err := url.Parse(l.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			add(SevError, fmt.Sprintf("basics.links[%d].url", i), "profile.val.linkMustBeAnHttp", l.URL)
		}
	}

	for i, e := range p.Education {
		path := fmt.Sprintf("education[%d]", i)
		id(path+".id", e.ID)
		if e.School == "" {
			add(SevError, path+".school", "profile.val.schoolNameIsEmpty")
		}
		date(path+".start", e.Start)
		date(path+".end", e.End)
		span(path, e.Start, e.End)
		scale := e.GPAScale
		if scale == 0 {
			scale = 4
		}
		if e.GPAScale < 0 || e.GPA < 0 || e.GPA > scale {
			add(SevError, path+".gpa", "profile.val.gpaMustBeBetween0", scale)
		}
		if e.ClassYear < 0 || e.ClassYear > 7 {
			add(SevError, path+".class_year", "profile.val.classYearMustBeBetween")
		}
	}
	for i, e := range p.Experience {
		path := fmt.Sprintf("experience[%d]", i)
		id(path+".id", e.ID)
		if e.Company == "" {
			add(SevError, path+".company", "profile.val.organisationNameIsEmpty")
		}
		if !expTypes[e.Type] {
			add(SevError, path+".type", "profile.val.typeMustBeOneOf", strings.Join(ExperienceTypes, ", "), e.Type)
		}
		date(path+".start", e.Start)
		date(path+".end", e.End)
		span(path, e.Start, e.End)
		bullets(&out, path, e.Bullets, ids)
	}
	for i, e := range p.Projects {
		path := fmt.Sprintf("projects[%d]", i)
		id(path+".id", e.ID)
		if e.Name == "" {
			add(SevError, path+".name", "profile.val.nameIsEmpty")
		}
		date(path+".start", e.Start)
		date(path+".end", e.End)
		span(path, e.Start, e.End)
		if e.URL != "" {
			if u, err := url.Parse(e.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				add(SevError, path+".url", "profile.val.linkMustBeAnHttp", e.URL)
			}
		}
		bullets(&out, path, e.Bullets, ids)
	}
	for gi, g := range p.Skills {
		if g.Name == "" {
			add(SevWarning, fmt.Sprintf("skills[%d].name", gi), "profile.val.skillGroupNameIsEmpty")
		}
		for i, s := range g.Items {
			path := fmt.Sprintf("skills[%d].items[%d]", gi, i)
			id(path+".id", s.ID)
			if s.Name == "" {
				add(SevError, path+".name", "profile.val.nameIsEmpty")
			}
			if !skillLevels[s.Level] {
				add(SevError, path+".level", "profile.val.levelMustBeBeginnerIntermediate", s.Level)
			}
		}
	}
	for i, e := range p.Languages {
		path := fmt.Sprintf("languages[%d]", i)
		id(path+".id", e.ID)
		if e.Language == "" {
			add(SevError, path+".language", "profile.val.nameIsEmpty")
		}
		if e.Level != "" && !cefr[e.Level] {
			add(SevError, path+".level", "profile.val.levelMustBeA1C2", e.Level)
		}
	}
	for i, e := range p.Certifications {
		path := fmt.Sprintf("certifications[%d]", i)
		id(path+".id", e.ID)
		if e.Name == "" {
			add(SevError, path+".name", "profile.val.nameIsEmpty")
		}
		date(path+".date", e.Date)
	}
	for i, e := range p.Licences {
		path := fmt.Sprintf("licences[%d]", i)
		id(path+".id", e.ID)
		if e.Name == "" {
			add(SevError, path+".name", "profile.val.licenceNameIsEmpty")
		}
		for _, f := range []struct{ key, v string }{{".date", e.Date}, {".expires", e.Expires}} {
			if f.v != "" && !monthPattern.MatchString(f.v) {
				add(SevError, path+f.key, "profile.val.dateMustBeYyyyOr", f.v)
			}
		}
		if e.Date != "" && e.Expires != "" && monthPattern.MatchString(e.Date) && monthPattern.MatchString(e.Expires) && endsBefore(e.Date, e.Expires) {
			add(SevError, path+".expires", "profile.val.theExpiryDateIsBefore")
		}
	}
	for i, e := range p.Answers {
		path := fmt.Sprintf("answer_bank[%d]", i)
		id(path+".id", e.ID)
		if e.Question == "" {
			add(SevError, path+".question", "profile.val.questionIsEmpty")
		}
	}

	if c := p.Basics.Country; c != "" && !model.IsCountry(c) {
		add(SevError, "basics.country", "profile.val.unknownCountry", c)
	}
	pr := p.Preferences
	if !careerStages[pr.CareerStage] {
		add(SevError, "preferences.career_stage", "profile.val.careerStageMustBeOne", strings.Join(CareerStages, ", "), pr.CareerStage)
	}
	for _, l := range pr.SeniorityLevels {
		if !slices.Contains(contract.SeniorityLevels, l) {
			add(SevError, "preferences.seniority_levels", "profile.val.unknownSeniorityLevelValid", l, strings.Join(contract.SeniorityLevels, ", "))
		}
	}
	for _, r := range pr.RoleCategories {
		if !roles.Valid(r) {
			add(SevError, "preferences.role_categories", i18n.L("profile.unknownRole", r))
		}
	}
	for _, t := range pr.EmploymentTypes {
		if !empTypes[t] {
			add(SevError, "preferences.employment_types", "profile.val.unknownEmploymentType", t)
		}
	}
	for _, l := range pr.ApplicationLanguages {
		if l != "tr" && l != "en" {
			add(SevError, "preferences.application_languages", "profile.val.applicationLanguageMustBeTr", l)
		}
	}
	date("preferences.earliest_start", pr.EarliestStart)
	if pr.InternshipMonthsMin < 0 || pr.InternshipMonthsMax < 0 || (pr.InternshipMonthsMax > 0 && pr.InternshipMonthsMin > pr.InternshipMonthsMax) {
		add(SevError, "preferences.internship_months_min", "profile.val.theInternshipLengthRangeIs")
	}
	if p.Empty() {
		add(SevWarning, "", "profile.val.theProfileIsEmptyAdd")
	}
	return out
}

func bullets(out *[]Issue, path string, bs []Bullet, ids map[string]string) {
	for i, b := range bs {
		bp := fmt.Sprintf("%s.bullets[%d]", path, i)
		if strings.TrimSpace(b.Text) == "" {
			*out = append(*out, Issue{Path: bp + ".text", Message: i18n.L("profile.val.bulletIsEmpty"), Severity: SevError})
		}
		switch {
		case b.ID == "" || !idPattern.MatchString(b.ID):
			*out = append(*out, Issue{Path: bp + ".id", Message: i18n.L("profile.invalidBulletId", b.ID), Severity: SevError})
		default:
			if prev, dup := ids[b.ID]; dup {
				*out = append(*out, Issue{Path: bp + ".id", Message: i18n.L("profile.idIsAlreadyUsedFor", b.ID, prev), Severity: SevError})
			}
			ids[b.ID] = bp
		}
	}
}

// endsBefore compares two dates of possibly different precision on what both
// state: "2022" does not end before "2022-05".
func endsBefore(start, end string) bool {
	n := min(len(start), len(end))
	return end[:n] < start[:n]
}
