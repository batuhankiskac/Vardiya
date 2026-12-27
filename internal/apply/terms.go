package apply

import (
	"slices"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/grounding"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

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
	// general professions and workplaces (any field, not only software)
	{"nurse", "hemsire"}, {"nursing", "hemsirelik"}, {"hospital", "hastane"}, {"clinic", "klinik"}, {"patient", "hasta"},
	{"care", "bakim"}, {"intensive", "yogun"}, {"emergency", "acil"}, {"surgery", "cerrahi"}, {"pharmacy", "eczane"},
	{"pharmacist", "eczaci"}, {"doctor", "doktor"}, {"physician", "hekim"}, {"health", "saglik"}, {"healthcare", "saglik"},
	{"accounting", "muhasebe"}, {"accountant", "muhasebeci"}, {"finance", "finans"}, {"financial", "mali"}, {"audit", "denetim"},
	{"auditor", "denetci"}, {"tax", "vergi"}, {"payroll", "bordro"}, {"bank", "banka"}, {"banking", "bankacilik"},
	{"teacher", "ogretmen"}, {"teaching", "ogretmenlik"}, {"student", "ogrenci"}, {"students", "ogrenci"}, {"classroom", "sinif"},
	{"sales", "satis"}, {"marketing", "pazarlama"}, {"customer", "musteri"}, {"service", "hizmet"}, {"services", "hizmet"},
	{"store", "magaza"}, {"branch", "sube"}, {"cashier", "kasiyer"}, {"representative", "temsilci"}, {"consultant", "danisman"},
	{"warehouse", "depo"}, {"logistics", "lojistik"}, {"operations", "operasyon"}, {"operator", "operator"}, {"driver", "surucu"},
	{"production", "uretim"}, {"quality", "kalite"}, {"maintenance", "bakim"}, {"technician", "teknisyen"}, {"supervisor", "sorumlu"},
	{"chief", "sef"}, {"lawyer", "avukat"}, {"legal", "hukuk"}, {"law", "hukuk"}, {"court", "mahkeme"}, {"office", "ofis"},
	{"secretary", "sekreter"}, {"administrative", "idari"}, {"human", "insan"}, {"resources", "kaynaklari"}, {"recruitment", "ise alim"},
	{"cook", "asci"}, {"chef", "sef"}, {"kitchen", "mutfak"}, {"hotel", "otel"}, {"reception", "resepsiyon"}, {"tourism", "turizm"},
	{"municipality", "belediye"}, {"ministry", "bakanlik"}, {"public", "kamu"}, {"social", "sosyal"}, {"worker", "calisan"},
	{"apprentice", "cirak"}, {"apprenticeship", "ciraklik"}, {"seasonal", "sezonluk"}, {"self", "serbest"}, {"licence", "ehliyet"},
	{"license", "ehliyet"}, {"licence", "lisans"}, {"certificate", "sertifika"}, {"safety", "guvenlik"}, {"occupational", "is"},
	// regions and cities; countries are in countryForms
	{"europe", "avrupa"}, {"european", "avrupa"}, {"eu", "ab"}, {"eu", "avrupa"}, {"union", "birligi"}, {"asia", "asya"}, {"africa", "afrika"},
	{"middle", "orta"}, {"east", "dogu"}, {"balkans", "balkan"}, {"london", "londra"}, {"munich", "munih"}, {"vienna", "viyana"}, {"athens", "atina"},
	{"rome", "roma"}, {"moscow", "moskova"}, {"brussels", "bruksel"}, {"geneva", "cenevre"}, {"cairo", "kahire"}, {"baku", "baku"},
}

// genericCVWords are capitalised words that only name a section or degree and
// make no factual claim. Folded.
var genericCVWords = map[string]bool{
	"education": true, "experience": true, "projects": true, "project": true, "skills": true, "languages": true, "summary": true,
	"profile": true, "certificates": true, "certifications": true, "references": true, "interests": true, "awards": true,
	"egitim": true, "deneyim": true, "projeler": true, "beceriler": true, "diller": true, "ozet": true, "sertifikalar": true,
	"referanslar": true, "ilgi": true, "oduller": true, "master": true, "msc": true, "bsc": true, "phd": true, "science": true,
	"sciences": true, "arts": true, "fakultesi": true, "fakulte": true, "bolumu": true, "bolum": true,
	"licences": true, "licenses": true, "ehliyet": true, "lisanslar": true, "apprenticeship": true, "seasonal": true,
	"self-employed": true, "ciraklik": true, "sezonluk": true, "serbest": true, "meslek": true,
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

// countryForms are the folded names of one country in both languages.
var countryForms = [][]string{
	{"germany", "almanya"}, {"france", "fransa"}, {"netherlands", "holland", "hollanda"}, {"italy", "italya"}, {"spain", "ispanya"}, {"portugal", "portekiz"},
	{"united kingdom", "great britain", "britain", "england", "uk", "gb", "ingiltere", "birlesik krallik"}, {"scotland", "iskocya"}, {"ireland", "irlanda"},
	{"united states of america", "united states", "america", "usa", "us", "abd", "amerika birlesik devletleri", "amerika"}, {"canada", "kanada"}, {"mexico", "meksika"},
	{"brazil", "brezilya"}, {"argentina", "arjantin"}, {"greece", "yunanistan"}, {"russia", "rusya"}, {"ukraine", "ukrayna"}, {"poland", "polonya"},
	{"austria", "avusturya"}, {"switzerland", "isvicre"}, {"belgium", "belcika"}, {"sweden", "isvec"}, {"norway", "norvec"}, {"denmark", "danimarka"},
	{"finland", "finlandiya"}, {"romania", "romanya"}, {"bulgaria", "bulgaristan"}, {"hungary", "macaristan"}, {"czech republic", "czechia", "cekya", "cek cumhuriyeti"},
	{"serbia", "sirbistan"}, {"croatia", "hirvatistan"}, {"bosnia", "bosna"}, {"albania", "arnavutluk"}, {"macedonia", "makedonya"}, {"georgia", "gurcistan"},
	{"azerbaijan", "azerbaycan"}, {"armenia", "ermenistan"}, {"kazakhstan", "kazakistan"}, {"uzbekistan", "ozbekistan"}, {"turkmenistan"}, {"iraq", "irak"}, {"iran"},
	{"syria", "suriye"}, {"lebanon", "lubnan"}, {"jordan", "urdun"}, {"israel", "israil"}, {"egypt", "misir"}, {"libya"}, {"algeria", "cezayir"}, {"morocco", "fas"},
	{"tunisia", "tunus"}, {"saudi arabia", "suudi arabistan"}, {"united arab emirates", "uae", "birlesik arap emirlikleri", "bae"}, {"qatar", "katar"}, {"kuwait", "kuveyt"},
	{"china", "cin"}, {"japan", "japonya"}, {"south korea", "korea", "guney kore", "kore"}, {"india", "hindistan"}, {"pakistan"}, {"afghanistan", "afganistan"},
	{"cyprus", "kibris"}, {"australia", "avustralya"}, {"south africa", "guney afrika"}, {"nigeria", "nijerya"},
}

// countryWords are the words of text that name a country h names too.
func countryWords(text string, h *hay) map[string]bool {
	out := map[string]bool{}
	folded := textnorm.Fold(text)
	names := func(s, name string) bool {
		if len(name) < 5 { // "us" and "fas" stand alone
			return len(grounding.TermSpans(s, name)) > 0
		}
		return hasKeyword(s, []string{name})
	}
	for _, forms := range countryForms {
		if !slices.ContainsFunc(forms, func(f string) bool { return names(h.folded, f) }) {
			continue
		}
		for _, f := range forms {
			if names(folded, f) {
				for _, w := range strings.Fields(f) {
					out[w] = true
				}
			}
		}
	}
	return out
}
