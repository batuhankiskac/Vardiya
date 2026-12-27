package apply

import "testing"

func TestBughuntR48ChangeFromANumberInTen(t *testing.T) {
	apxClean(t, [][2]string{
		{"Ekibi 6'dan 12'ye çıkardı", "Ekibi iki katına çıkardı."}, // control
		{"Ekibi 5'ten 10'a çıkardı", "Ekibi iki katına çıkardı."},
		{"Şube sayısını 3'ten 6'ya çıkardı", "Doubled the number of branches."},
		{"Günlük siparişi 40'tan 80'e, kurye sayısını 4'ten 12'ye çıkardı", "Kurye sayısını üç katına çıkardı."},
	})
	apxFlagged(t, [][2]string{{"Managed 5 cooks and often 10 waiters", "Doubled sales."}}) // control
}

func TestBughuntR48PolishBesideASign(t *testing.T) {
	apxClean(t, [][2]string{
		{"Served Polish customers", "Served customers in Poland."}, // control
		{"• Polish customers and suppliers", "Served customers in Poland."},
		{"German/Polish customers", "Served customers in Germany and Poland."},
		{"German & Polish customers", "Served customers in Germany and Poland."},
	})
	apxFlagged(t, [][2]string{{"Polished floors and silverware", "Worked at a hotel in Poland."}}) // control
}
