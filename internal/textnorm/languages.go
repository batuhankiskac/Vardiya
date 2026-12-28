package textnorm

// languageNames are the spoken languages in Turkish and English.
var languageNames = [][2]string{
	{"Türkçe", "Turkish"}, {"İngilizce", "English"}, {"Almanca", "German"}, {"Fransızca", "French"}, {"İspanyolca", "Spanish"},
	{"İtalyanca", "Italian"}, {"Rusça", "Russian"}, {"Arapça", "Arabic"}, {"Farsça", "Persian"}, {"Kürtçe", "Kurdish"},
	{"Çince", "Chinese"}, {"Japonca", "Japanese"}, {"Korece", "Korean"}, {"Portekizce", "Portuguese"}, {"Felemenkçe", "Dutch"},
	{"Yunanca", "Greek"}, {"Bulgarca", "Bulgarian"}, {"Romence", "Romanian"}, {"Ukraynaca", "Ukrainian"}, {"Lehçe", "Polish"},
	{"Azerice", "Azerbaijani"}, {"Gürcüce", "Georgian"}, {"Ermenice", "Armenian"}, {"İbranice", "Hebrew"}, {"İsveççe", "Swedish"},
	{"Norveççe", "Norwegian"}, {"Danca", "Danish"}, {"Fince", "Finnish"}, {"Macarca", "Hungarian"}, {"Çekçe", "Czech"},
	{"Sırpça", "Serbian"}, {"Boşnakça", "Bosnian"}, {"Arnavutça", "Albanian"}, {"Hintçe", "Hindi"}, {"Urduca", "Urdu"},
	{"Hırvatça", "Croatian"}, {"Slovakça", "Slovak"}, {"Slovence", "Slovenian"}, {"Makedonca", "Macedonian"}, {"Kazakça", "Kazakh"}, {"Özbekçe", "Uzbek"},
	{"Türk İşaret Dili", "Turkish Sign Language"},
}

// languageAliases are further names of a language: Turkish or English, name, first name.
var languageAliases = [][3]string{
	{"tr", "Hollandaca", "Felemenkçe"}, {"tr", "Flamanca", "Felemenkçe"}, {"tr", "Azerbaycanca", "Azerice"},
	{"en", "Slovene", "Slovenian"}, {"en", "Mandarin", "Chinese"}, {"en", "Farsi", "Persian"},
}

// SpokenLanguage finds the spoken language a word names, in Turkish or English,
// and returns both names of it.
func SpokenLanguage(word string) (tr, en string, ok bool) {
	k := Key(word)
	for _, a := range languageAliases {
		if k == Key(a[1]) {
			k = Key(a[2])
		}
	}
	for _, n := range languageNames {
		if k == Key(n[0]) || k == Key(n[1]) {
			return n[0], n[1], true
		}
	}
	return "", "", false
}

// LanguageNames are all names of the language a word names in lang ("tr" or "en"), the
// first one first.
func LanguageNames(word, lang string) []string {
	tr, en, ok := SpokenLanguage(word)
	if !ok {
		return nil
	}
	first := en
	if lang == "tr" {
		first = tr
	}
	out := []string{first}
	for _, a := range languageAliases {
		if a[0] == lang && a[2] == first {
			out = append(out, a[1])
		}
	}
	return out
}
