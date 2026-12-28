package profile

import (
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// Bilingual labels: school, field, degree, role, company, project name,
// skill names, certification and licence names may carry an optional "<x>_en" and
// "<x>_tr" variant next to the base value (the language the user typed it
// in). Only labels are translated, never facts: bullets stay as written and
// are reworded per application by internal/apply.

// Pick returns the label for lang ("en" or "tr"): the variant of that
// language when set, else the base value.
func Pick(lang, base, en, tr string) string {
	switch lang {
	case "en":
		if en != "" {
			return en
		}
	case "tr":
		if tr != "" {
			return tr
		}
	}
	return base
}

// Label is one translatable label of the profile.
type Label struct {
	Key  string `json:"key"`  // path such as "education[0].school"
	Item string `json:"item"` // ID of the education/experience/project/skill/certification it belongs to ("" for skill groups")
	Kind string `json:"kind"` // Turkish description for the review UI: "Okul", "Rol" ...
	Base string `json:"base"`
	EN   string `json:"en"`
	TR   string `json:"tr"`
}

type labelSlot struct {
	key, kind, item string
	base            *string
	en, tr          *string
}

func (s labelSlot) label() Label {
	return Label{Key: s.key, Kind: s.kind, Item: s.item, Base: *s.base, EN: *s.en, TR: *s.tr}
}

func idx(prefix string, i int, field string) string {
	return prefix + "[" + itoa(i) + "]." + field
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// slots lists pointers to every label and its variants (empty base values
// are skipped).
func slots(p *Profile) []labelSlot {
	return slices.DeleteFunc(allSlots(p), func(s labelSlot) bool { return strings.TrimSpace(*s.base) == "" })
}

// allSlots is slots with the empty base values.
func allSlots(p *Profile) []labelSlot {
	var out []labelSlot
	add := func(key, kind, item string, base, en, tr *string) {
		out = append(out, labelSlot{key, kind, item, base, en, tr})
	}
	for i := range p.Education {
		e := &p.Education[i]
		add(idx("education", i, "school"), "Okul", e.ID, &e.School, &e.SchoolEN, &e.SchoolTR)
		add(idx("education", i, "field"), "Bölüm", e.ID, &e.Field, &e.FieldEN, &e.FieldTR)
		add(idx("education", i, "degree"), "Derece", e.ID, &e.Degree, &e.DegreeEN, &e.DegreeTR)
	}
	for i := range p.Experience {
		e := &p.Experience[i]
		add(idx("experience", i, "role"), "Rol", e.ID, &e.Role, &e.RoleEN, &e.RoleTR)
		add(idx("experience", i, "company"), "Şirket", e.ID, &e.Company, &e.CompanyEN, &e.CompanyTR)
	}
	for i := range p.Projects {
		e := &p.Projects[i]
		add(idx("projects", i, "name"), "Proje", e.ID, &e.Name, &e.NameEN, &e.NameTR)
	}
	for gi := range p.Skills {
		g := &p.Skills[gi]
		add(idx("skills", gi, "name"), "Beceri grubu", "", &g.Name, &g.NameEN, &g.NameTR)
		for si := range g.Items {
			s := &g.Items[si]
			add("skills["+itoa(gi)+"].items["+itoa(si)+"].name", "Beceri", s.ID, &s.Name, &s.NameEN, &s.NameTR)
		}
	}
	for i := range p.Certifications {
		e := &p.Certifications[i]
		add(idx("certifications", i, "name"), "Sertifika", e.ID, &e.Name, &e.NameEN, &e.NameTR)
	}
	for i := range p.Licences {
		e := &p.Licences[i]
		add(idx("licences", i, "name"), "Ehliyet/lisans", e.ID, &e.Name, &e.NameEN, &e.NameTR)
	}
	return out
}

// Labels lists every translatable label with its variants.
func Labels(p *Profile) []Label {
	var out []Label
	for _, s := range slots(p) {
		out = append(out, s.label())
	}
	return out
}

// MissingLabels lists the labels that have no variant for lang.
func MissingLabels(p *Profile, lang string) []Label {
	var out []Label
	for _, s := range slots(p) {
		if (lang == "en" && *s.en == "") || (lang == "tr" && *s.tr == "") {
			out = append(out, s.label())
		}
	}
	return out
}

// LabelVariantsFor is LabelVariants restricted to the labels of the given
// items (education, experience, project, skill or certification IDs): the
// header text of a cited item may be written in either language.
func LabelVariantsFor(p *Profile, items map[string]bool) []string {
	var out []string
	for _, s := range slots(p) {
		if !items[s.item] {
			continue
		}
		for _, v := range []string{*s.base, *s.en, *s.tr} {
			if v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

// LabelVariants returns every label text (base and variants): a confirmed
// translation is the same fact as the original, so the fabrication validator
// counts all of them as source text.
func LabelVariants(p *Profile) []string {
	var out []string
	for _, s := range slots(p) {
		for _, v := range []string{*s.base, *s.en, *s.tr} {
			if v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

// LabelEdit sets one variant.
type LabelEdit struct {
	Key  string `json:"key"`
	Text string `json:"text"`
	// Base is the text that was translated; the key is only a position and
	// may meanwhile name another entry ("" is not checked).
	Base string `json:"base"`
	// Missing: there was no translation when this one was proposed. One the user has
	// written since stays.
	Missing bool `json:"missing"`
}

// SetLabels stores confirmed translations for lang. Edits whose key is
// unknown or whose text is empty or equal to the base value are skipped; it
// returns how many were stored.
func SetLabels(p *Profile, lang string, edits []LabelEdit) int {
	if lang != "en" && lang != "tr" {
		return 0
	}
	by := map[string]labelSlot{}
	for _, s := range slots(p) {
		by[s.key] = s
	}
	n := 0
	for _, e := range edits {
		s, ok := by[e.Key]
		text := strings.TrimSpace(e.Text)
		if !ok || text == "" || text == *s.base || e.Base != "" && e.Base != *s.base {
			continue
		}
		slot := s.en
		if lang == "tr" {
			slot = s.tr
		}
		if e.Missing && *slot != "" {
			continue
		}
		*slot = text
		n++
	}
	return n
}

// DropStaleLabels removes from next the translations of labels whose text was
// changed or cleared since prev: the CV in the other language would go on showing the old
// job title or school. A translation that was changed too stays, and so does one
// whose label only got its spelling (case, accents, punctuation) corrected.
func DropStaleLabels(prev, next *Profile) {
	type variant struct{ kind, item, lang, text string }
	was := map[variant][]string{}
	for _, s := range slots(prev) {
		for lang, v := range map[string]string{"en": *s.en, "tr": *s.tr} {
			if v != "" {
				k := variant{s.kind, s.item, lang, v}
				was[k] = append(was[k], textnorm.SignedKey(*s.base))
			}
		}
	}
	for _, s := range allSlots(next) { // a cleared label too: the CV would show its translation
		now := textnorm.SignedKey(*s.base)
		for lang, v := range map[string]*string{"en": s.en, "tr": s.tr} {
			if old := was[variant{s.kind, s.item, lang, *v}]; len(old) > 0 && !slices.Contains(old, now) {
				*v = ""
			}
		}
	}
}

// trimLabels trims every variant (called by Normalize).
func trimLabels(p *Profile) {
	for _, s := range slots(p) {
		*s.en, *s.tr = strings.TrimSpace(*s.en), strings.TrimSpace(*s.tr)
	}
}

// languageNames are the spoken languages in Turkish and English.
var languageNames = [][2]string{
	{"Türkçe", "Turkish"}, {"İngilizce", "English"}, {"Almanca", "German"}, {"Fransızca", "French"}, {"İspanyolca", "Spanish"},
	{"İtalyanca", "Italian"}, {"Rusça", "Russian"}, {"Arapça", "Arabic"}, {"Farsça", "Persian"}, {"Kürtçe", "Kurdish"},
	{"Çince", "Chinese"}, {"Japonca", "Japanese"}, {"Korece", "Korean"}, {"Portekizce", "Portuguese"}, {"Felemenkçe", "Dutch"},
	{"Yunanca", "Greek"}, {"Bulgarca", "Bulgarian"}, {"Romence", "Romanian"}, {"Ukraynaca", "Ukrainian"}, {"Lehçe", "Polish"},
	{"Azerice", "Azerbaijani"}, {"Gürcüce", "Georgian"}, {"Ermenice", "Armenian"}, {"İbranice", "Hebrew"}, {"İsveççe", "Swedish"},
	{"Norveççe", "Norwegian"}, {"Danca", "Danish"}, {"Fince", "Finnish"}, {"Macarca", "Hungarian"}, {"Çekçe", "Czech"},
	{"Sırpça", "Serbian"}, {"Boşnakça", "Bosnian"}, {"Arnavutça", "Albanian"}, {"Hintçe", "Hindi"}, {"Urduca", "Urdu"},
	{"Türk İşaret Dili", "Turkish Sign Language"},
}

// SpokenLanguage finds the spoken language a word names, in Turkish or English,
// and returns both names of it.
func SpokenLanguage(word string) (tr, en string, ok bool) {
	k := textnorm.Key(word)
	for _, n := range languageNames {
		if k == textnorm.Key(n[0]) || k == textnorm.Key(n[1]) {
			return n[0], n[1], true
		}
	}
	return "", "", false
}

// LanguageName is the name of a spoken language in lang ("tr" or "en"), or
// name itself when it is not in the table.
func LanguageName(name, lang string) string {
	tr, en, ok := SpokenLanguage(name)
	switch {
	case !ok:
		return name
	case lang == "tr":
		return tr
	}
	return en
}
