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
	{"Türk İşaret Dili", "Turkish Sign Language"},
}

// SpokenLanguage finds the spoken language a word names, in Turkish or English,
// and returns both names of it.
func SpokenLanguage(word string) (tr, en string, ok bool) {
	k := Key(word)
	for _, n := range languageNames {
		if k == Key(n[0]) || k == Key(n[1]) {
			return n[0], n[1], true
		}
	}
	return "", "", false
}
