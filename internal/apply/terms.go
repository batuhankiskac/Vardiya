package apply

import "github.com/batuhankiskac/vardiya/internal/textnorm"

// termPairs is a small EN<->TR dictionary of words that appear capitalised in
// CVs and letters (job titles, degrees, fields, section headings). The proper-
// noun check uses it so that rephrasing a Turkish fact into English (or the
// reverse) does not flag plain translations as invented names:
//
//   - a word is accepted when ANY of its counterparts occurs in the cited
//     facts (e.g. "Engineering" is grounded by "Mühendisliği"), and
//   - words in genericCVWords are always accepted (section headings and
//     degree words carry no factual claim by themselves).
//
// Entries are folded (textnorm.Fold) and compared by 5-rune stem, like all
// word matching in this package. Company names, technologies and numbers are
// deliberately NOT here: those must come from the profile.
var termPairs = [][2]string{
	{"computer", "bilgisayar"}, {"engineering", "muhendis"}, {"engineer", "muhendis"}, {"software", "yazilim"},
	{"developer", "gelistirici"}, {"development", "gelistirme"}, {"freelance", "serbest"}, {"intern", "stajyer"},
	{"internship", "staj"}, {"summer", "yaz"}, {"university", "universite"}, {"science", "bilim"}, {"sciences", "bilim"},
	{"electrical", "elektrik"}, {"electronics", "elektronik"}, {"mechanical", "makine"}, {"industrial", "endustri"},
	{"mathematics", "matematik"}, {"statistics", "istatistik"}, {"physics", "fizik"}, {"data", "veri"},
	{"information", "bilgi"}, {"systems", "sistem"}, {"technology", "teknoloji"}, {"technologies", "teknoloji"},
	{"management", "yonetim"}, {"manager", "yonetici"}, {"assistant", "asistan"}, {"researcher", "arastirmaci"},
	{"research", "arastirma"}, {"project", "proje"}, {"projects", "proje"}, {"education", "egitim"},
	{"experience", "deneyim"}, {"skills", "beceri"}, {"languages", "dil"}, {"certificates", "sertifika"},
	{"certifications", "sertifika"}, {"volunteer", "gonullu"}, {"club", "kulup"}, {"community", "topluluk"},
	{"president", "baskan"}, {"member", "uye"}, {"team", "takim"}, {"web", "web"}, {"mobile", "mobil"},
	{"backend", "arka"}, {"frontend", "on"}, {"full", "tam"}, {"stack", "yigin"}, {"analyst", "analist"},
	{"analysis", "analiz"}, {"design", "tasarim"}, {"designer", "tasarimci"}, {"testing", "test"},
	{"security", "guvenlik"}, {"network", "ag"}, {"networks", "ag"}, {"artificial", "yapay"}, {"intelligence", "zeka"},
	{"learning", "ogrenme"}, {"machine", "makine"}, {"bachelor", "lisans"}, {"master", "yuksek"}, {"degree", "derece"},
	{"high", "lise"}, {"school", "okul"}, {"faculty", "fakulte"}, {"department", "bolum"}, {"engineering", "muhendisligi"},
}

// genericCVWords are capitalised words that only name a section or degree and
// make no factual claim. Folded.
var genericCVWords = map[string]bool{
	"education": true, "experience": true, "projects": true, "project": true, "skills": true, "languages": true, "summary": true,
	"profile": true, "certificates": true, "certifications": true, "references": true, "interests": true, "awards": true,
	"egitim": true, "deneyim": true, "projeler": true, "beceriler": true, "diller": true, "ozet": true, "sertifikalar": true,
	"referanslar": true, "ilgi": true, "oduller": true, "master": true, "msc": true, "bsc": true, "phd": true, "science": true,
	"sciences": true, "arts": true, "fakultesi": true, "fakulte": true, "bolumu": true, "bolum": true,
}

var termCounterparts = func() map[string][]string {
	m := map[string][]string{}
	for _, p := range termPairs {
		a, b := stem(textnorm.Fold(p[0])), stem(textnorm.Fold(p[1]))
		m[a] = append(m[a], b)
		m[b] = append(m[b], a)
	}
	return m
}()

// translatedIn reports whether a dictionary counterpart of the (stemmed,
// folded) word occurs in h.
func translatedIn(h *hay, st string) bool {
	for _, c := range termCounterparts[st] {
		if h.words[c] {
			return true
		}
	}
	return false
}
