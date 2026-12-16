package programs

import "testing"

func TestSimilarity(t *testing.T) {
	sky := Program{Company: "TUSAŞ - Türk Havacılık ve Uzay Sanayii", Name: "SKY Discover Yaz Stajı Programı", Type: TypeSummer}
	cases := []struct {
		company, title string
		linked         bool
	}{
		{"TUSAŞ", "SKY Discover Yaz Stajı", true},
		{"TUSAŞ - Türk Havacılık ve Uzay Sanayii", "SKY Discover Yaz Stajı Programı", true},
		{"TUSAŞ", "Yazılım Mühendisi", false},
		{"ASELSAN", "SKY Discover Yaz Stajı", false},
		{"TUSAŞ", "Yaz Stajı", false}, // generic internship posting, no program identity
	}
	for _, c := range cases {
		_, s, ok := BestMatch([]Program{sky}, c.company, c.title)
		if ok != c.linked {
			t.Errorf("%q / %q: linked=%v score=%.2f", c.company, c.title, ok, s)
		}
	}
}

func TestSameCompany(t *testing.T) {
	yes := [][2]string{{"ASELSAN", "ASELSAN A.Ş."}, {"Garanti BBVA Teknoloji", "Garanti BBVA"}, {"Şişecam", "ŞİŞECAM"}}
	for _, c := range yes {
		if !SameCompany(c[0], c[1]) {
			t.Errorf("%v should match", c)
		}
	}
	if SameCompany("Turkcell", "Türk Telekom") {
		t.Error("different companies matched")
	}
}
