// Package profile is the master profile: everything the user is willing to
// say about themselves, stored as YAML in the app data dir (profile.yaml).
//
// Invariants:
//   - Every fact (item, bullet, skill, language ...) has a stable ID such as
//     "proj.webserv" or "proj.webserv.b2". IDs are assigned once by Normalize
//     and never renumbered, because match results and (later) generated
//     CVs cite them. Editing text keeps the ID; deleting frees nothing: new
//     bullets always get max+1.
//   - Generated text may only select and rephrase facts; the profile is the
//     only source of claims (see docs/SPEC.md ground rules).
//   - The file is user data and never part of the repository; the example
//     in docs/profile.example.yaml is fictional.
package profile

// SchemaVersion is written to profile.yaml; bump on incompatible changes.
const SchemaVersion = 1

// Profile is the whole master profile. YAML keys are snake_case (what the
// user edits), JSON keys camelCase (what the UI receives).
type Profile struct {
	SchemaVersion  int             `yaml:"schema_version" json:"schemaVersion"`
	Basics         Basics          `yaml:"basics" json:"basics"`
	Education      []Education     `yaml:"education,omitempty" json:"education"`
	Experience     []Experience    `yaml:"experience,omitempty" json:"experience"`
	Projects       []Project       `yaml:"projects,omitempty" json:"projects"`
	Skills         []SkillGroup    `yaml:"skills,omitempty" json:"skills"`
	Languages      []Language      `yaml:"languages,omitempty" json:"languages"`
	Certifications []Certification `yaml:"certifications,omitempty" json:"certifications"`
	// Licences are professional or driving licences (ehliyet, hemşirelik
	// lisansı, SMMM, SRC, forklift ...). Unlike certifications they are often
	// hard requirements in postings, so matching treats them as such.
	Licences    []Licence   `yaml:"licences,omitempty" json:"licences"`
	Preferences Preferences `yaml:"preferences" json:"preferences"`
	Answers     []Answer    `yaml:"answer_bank,omitempty" json:"answerBank"`
}

// Basics are contact details. They never reach a matching prompt.
type Basics struct {
	Name  string `yaml:"name" json:"name"`
	Email string `yaml:"email,omitempty" json:"email"`
	Phone string `yaml:"phone,omitempty" json:"phone"`
	City  string `yaml:"city,omitempty" json:"city"`
	// Country is the ISO-3166 alpha-2 home country (default "TR" when empty).
	// Matching uses it to tell "remote, but only for another country" apart.
	Country string `yaml:"country,omitempty" json:"country"`
	// Summary is an optional 2-3 sentence profile paragraph for the CV top.
	// It is user-written text and a citable fact ("basics.summary").
	Summary string `yaml:"summary,omitempty" json:"summary"`
	// MilitaryStatus is free text common in Turkish applications
	// ("tamamlandı", "muaf", "tecilli"); empty means not stated.
	MilitaryStatus string `yaml:"military_status,omitempty" json:"militaryStatus"`
	Links          []Link `yaml:"links,omitempty" json:"links"`
}

// Licence is a professional or driving licence.
type Licence struct {
	ID      string `yaml:"id,omitempty" json:"id"`
	Name    string `yaml:"name" json:"name"` // "Sürücü belgesi", "Hemşirelik diploması"
	NameEN  string `yaml:"name_en,omitempty" json:"nameEn,omitempty"`
	NameTR  string `yaml:"name_tr,omitempty" json:"nameTr,omitempty"`
	Class   string `yaml:"class,omitempty" json:"class"` // "B", "C", "SRC-2"
	Issuer  string `yaml:"issuer,omitempty" json:"issuer"`
	Date    string `yaml:"date,omitempty" json:"date"`       // issued, YYYY or YYYY-MM
	Expires string `yaml:"expires,omitempty" json:"expires"` // YYYY or YYYY-MM, empty = no expiry
}

// Link is a labelled URL (GitHub, LinkedIn, portfolio).
type Link struct {
	Label string `yaml:"label" json:"label"`
	URL   string `yaml:"url" json:"url"`
}

// Bullet is one citable statement. Tech lists technologies that may be named
// when this bullet is rephrased.
type Bullet struct {
	ID   string   `yaml:"id,omitempty" json:"id"`
	Text string   `yaml:"text" json:"text"`
	Tech []string `yaml:"tech,omitempty" json:"tech"`
	// Evidence is the user's own typed answers a strengthened bullet was
	// written from (see Strengthen); it grounds the numbers in Text.
	Evidence string `yaml:"evidence,omitempty" json:"evidence,omitempty"`
	// Supersedes is the ID of the older bullet this one replaces (set by
	// "Maddeleri güçlendir"). The old bullet stays in the profile for
	// history but is no longer offered for selection or rendered next to
	// its replacement.
	Supersedes string `yaml:"supersedes,omitempty" json:"supersedes,omitempty"`
}

// SupersededBy maps each superseded bullet ID to the ID of the bullet that
// replaces it.
func SupersededBy(p *Profile) map[string]string {
	m := map[string]string{}
	add := func(bs []Bullet) {
		for _, b := range bs {
			if b.Supersedes != "" && b.ID != "" {
				m[b.Supersedes] = b.ID
			}
		}
	}
	for _, e := range p.Experience {
		add(e.Bullets)
	}
	for _, e := range p.Projects {
		add(e.Bullets)
	}
	return m
}

// Education is one school entry. Dates are YYYY, YYYY-MM or YYYY-MM-DD; an
// empty End (or "present") means ongoing.
type Education struct {
	ID       string  `yaml:"id,omitempty" json:"id"`
	School   string  `yaml:"school" json:"school"`
	SchoolEN string  `yaml:"school_en,omitempty" json:"schoolEn,omitempty"`
	SchoolTR string  `yaml:"school_tr,omitempty" json:"schoolTr,omitempty"`
	Degree   string  `yaml:"degree,omitempty" json:"degree"` // "Lisans", "Yüksek lisans", "Bachelor" ...
	DegreeEN string  `yaml:"degree_en,omitempty" json:"degreeEn,omitempty"`
	DegreeTR string  `yaml:"degree_tr,omitempty" json:"degreeTr,omitempty"`
	Field    string  `yaml:"field,omitempty" json:"field"`
	FieldEN  string  `yaml:"field_en,omitempty" json:"fieldEn,omitempty"`
	FieldTR  string  `yaml:"field_tr,omitempty" json:"fieldTr,omitempty"`
	Start    string  `yaml:"start,omitempty" json:"start"`
	End      string  `yaml:"end,omitempty" json:"end"`
	GPA      float64 `yaml:"gpa,omitempty" json:"gpa"`
	GPAScale float64 `yaml:"gpa_scale,omitempty" json:"gpaScale"` // default 4
	// ClassYear overrides the class year derived from Start (1-7).
	ClassYear int    `yaml:"class_year,omitempty" json:"classYear"`
	Notes     string `yaml:"notes,omitempty" json:"notes"`
}

// Experience is a job, internship or volunteering entry.
type Experience struct {
	ID        string   `yaml:"id,omitempty" json:"id"`
	Company   string   `yaml:"company" json:"company"`
	CompanyEN string   `yaml:"company_en,omitempty" json:"companyEn,omitempty"`
	CompanyTR string   `yaml:"company_tr,omitempty" json:"companyTr,omitempty"`
	Role      string   `yaml:"role" json:"role"`
	RoleEN    string   `yaml:"role_en,omitempty" json:"roleEn,omitempty"`
	RoleTR    string   `yaml:"role_tr,omitempty" json:"roleTr,omitempty"`
	Type      string   `yaml:"type,omitempty" json:"type"` // internship | part_time | full_time | freelance | volunteer | apprenticeship | seasonal | self_employed
	Location  string   `yaml:"location,omitempty" json:"location"`
	Start     string   `yaml:"start,omitempty" json:"start"`
	End       string   `yaml:"end,omitempty" json:"end"`
	Bullets   []Bullet `yaml:"bullets,omitempty" json:"bullets"`
}

// Project is a personal, course or open-source project.
type Project struct {
	ID      string   `yaml:"id,omitempty" json:"id"`
	Name    string   `yaml:"name" json:"name"`
	URL     string   `yaml:"url,omitempty" json:"url"`
	NameEN  string   `yaml:"name_en,omitempty" json:"nameEn,omitempty"`
	NameTR  string   `yaml:"name_tr,omitempty" json:"nameTr,omitempty"`
	Start   string   `yaml:"start,omitempty" json:"start"`
	End     string   `yaml:"end,omitempty" json:"end"`
	Tech    []string `yaml:"tech,omitempty" json:"tech"`
	Bullets []Bullet `yaml:"bullets,omitempty" json:"bullets"`
}

// SkillGroup groups skills ("Diller", "Araçlar" ...).
type SkillGroup struct {
	Name   string  `yaml:"name" json:"name"`
	NameEN string  `yaml:"name_en,omitempty" json:"nameEn,omitempty"`
	NameTR string  `yaml:"name_tr,omitempty" json:"nameTr,omitempty"`
	Items  []Skill `yaml:"items,omitempty" json:"items"`
}

// Skill is one skill with a self-assessed level.
type Skill struct {
	ID      string   `yaml:"id,omitempty" json:"id"`
	Name    string   `yaml:"name" json:"name"`
	NameEN  string   `yaml:"name_en,omitempty" json:"nameEn,omitempty"`
	NameTR  string   `yaml:"name_tr,omitempty" json:"nameTr,omitempty"`
	Level   string   `yaml:"level,omitempty" json:"level"` // beginner | intermediate | advanced
	Aliases []string `yaml:"aliases,omitempty" json:"aliases"`
}

// Language is a spoken language with a CEFR level (A1..C2) or "native".
type Language struct {
	ID       string `yaml:"id,omitempty" json:"id"`
	Language string `yaml:"language" json:"language"`
	Level    string `yaml:"level,omitempty" json:"level"`
	Note     string `yaml:"note,omitempty" json:"note"`
}

// Certification is a certificate or course.
type Certification struct {
	ID     string `yaml:"id,omitempty" json:"id"`
	Name   string `yaml:"name" json:"name"`
	NameEN string `yaml:"name_en,omitempty" json:"nameEn,omitempty"`
	NameTR string `yaml:"name_tr,omitempty" json:"nameTr,omitempty"`
	Issuer string `yaml:"issuer,omitempty" json:"issuer"`
	Date   string `yaml:"date,omitempty" json:"date"`
	URL    string `yaml:"url,omitempty" json:"url"`
}

// Career stages (Preferences.CareerStage). Empty means "derive": a profile
// with an education entry still in progress counts as a student.
const (
	StageStudent      = "student"
	StageNewGrad      = "new_grad"
	StageExperienced  = "experienced"
	StageCareerChange = "career_change"
)

// Seniority levels (Preferences.SeniorityLevels), same slugs as the job
// model's seniority field.
var SeniorityLevels = []string{"intern", "junior", "mid", "senior", "lead", "manager", "director"}

// Preferences drive the hard filters and the application defaults.
type Preferences struct {
	// CareerStage: student | new_grad | experienced | career_change ("" = derive).
	CareerStage string `yaml:"career_stage,omitempty" json:"careerStage"`
	// SeniorityLevels the user wants to see; empty = derived from CareerStage
	// (see WantedSeniority).
	SeniorityLevels []string `yaml:"seniority_levels,omitempty" json:"seniorityLevels"`
	TargetRoles     []string `yaml:"target_roles,omitempty" json:"targetRoles"`
	RoleCategories  []string `yaml:"role_categories,omitempty" json:"roleCategories"`   // see internal/roles
	EmploymentTypes []string `yaml:"employment_types,omitempty" json:"employmentTypes"` // internship | new_grad | full_time | part_time | contract
	Cities          []string `yaml:"cities,omitempty" json:"cities"`
	RemoteOK        bool     `yaml:"remote_ok,omitempty" json:"remoteOk"`
	// EarliestStart is YYYY-MM or YYYY-MM-DD.
	EarliestStart       string `yaml:"earliest_start,omitempty" json:"earliestStart"`
	InternshipMonthsMin int    `yaml:"internship_months_min,omitempty" json:"internshipMonthsMin"`
	InternshipMonthsMax int    `yaml:"internship_months_max,omitempty" json:"internshipMonthsMax"`
	// MandatoryInternship: the school requires an internship (zorunlu staj).
	MandatoryInternship  bool     `yaml:"mandatory_internship,omitempty" json:"mandatoryInternship"`
	ApplicationLanguages []string `yaml:"application_languages,omitempty" json:"applicationLanguages"` // tr | en
	// Free-text application facts for form answers (never invented):
	SalaryExpectation string `yaml:"salary_expectation,omitempty" json:"salaryExpectation"`
	NoticePeriod      string `yaml:"notice_period,omitempty" json:"noticePeriod"` // "2 hafta", "hemen"
	WillingToRelocate bool   `yaml:"willing_to_relocate,omitempty" json:"willingToRelocate"`
	WillingToTravel   bool   `yaml:"willing_to_travel,omitempty" json:"willingToTravel"`
	ShiftWorkOK       bool   `yaml:"shift_work_ok,omitempty" json:"shiftWorkOk"`
}

// Answer is one answer-bank entry: a recurring question and the user's answer.
type Answer struct {
	ID       string `yaml:"id,omitempty" json:"id"`
	Question string `yaml:"question" json:"question"`
	Answer   string `yaml:"answer" json:"answer"`
}

// New returns an empty profile with every slice non-nil (the UI relies on it).
func New() *Profile {
	p := &Profile{SchemaVersion: SchemaVersion}
	Normalize(p)
	return p
}

// Empty reports whether the profile holds nothing a matcher could use.
func (p *Profile) Empty() bool {
	return len(p.Education) == 0 && len(p.Experience) == 0 && len(p.Projects) == 0 && p.SkillCount() == 0
}

// SkillCount counts skills over all groups.
func (p *Profile) SkillCount() int {
	n := 0
	for _, g := range p.Skills {
		n += len(g.Items)
	}
	return n
}
