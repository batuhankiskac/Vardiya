package quality

import "testing"

func TestBughuntR6cCppCsharpDuplicate(t *testing.T) {
	g := FindDuplicates([]Job{
		{ID: 1, Source: "lever", Company: "Acme", Title: "C++ Developer", City: "Ankara"},
		{ID: 2, Source: "kariyer", Company: "Acme", Title: "C# Developer", City: "Ankara"},
	})
	if len(g) != 0 {
		t.Errorf("C++ and C# flagged as duplicates: %v", g)
	}
}

func TestBughuntR6cTuitionBenefitSuspicious(t *testing.T) {
	for _, d := range []string{
		"Yan haklar: yemek kartı, servis, yüksek lisans eğitim ücreti desteği.",
		"Sertifika programlarında eğitim bedeli şirketimiz tarafından karşılanır.",
		"Adaylardan hiçbir aşamada kayıt ücreti talep edilmez.",
		"We will never ask you to pay an application fee.",
	} {
		if f, ok := suspicious(Job{Company: "Acme", Title: "Uzman", Description: d, URL: "https://x"}); ok {
			t.Errorf("%q => %s", d, f.Detail)
		}
	}
}

func TestBughuntR6cStillSuspicious(t *testing.T) {
	for _, d := range []string{
		"Eğitim ücreti 5.000 TL olup işe başlamadan alınır.",
		"Başvuru için kayıt ücreti yatırmanız gerekir. Yol ücreti şirketimiz tarafından karşılanır.",
		"You pay a registration fee of $50 before the first day.",
	} {
		if _, ok := suspicious(Job{Company: "Acme", Title: "Uzman", Description: d, URL: "https://x"}); !ok {
			t.Errorf("%q not flagged", d)
		}
	}
}
