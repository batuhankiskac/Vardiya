package apply

import "testing"

func TestR45NoticeWords(t *testing.T) {
	for _, c := range [][3]string{
		{"iki hafta", "en", "My notice period is 2 weeks."}, {"bir ay", "en", "My notice period is 1 month."},
		{"15 iş günü", "en", "My notice period is 15 working days."}, {"15 iş günü", "tr", "İhbar sürem: 15 iş günü."},
		{"görüşülür", "en", ""}, {"4-6 weeks", "en", "My notice period is 4-6 weeks."},
	} {
		if got := noticeSentence(c[0], c[1]); got != c[2] {
			t.Errorf("%q in %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestR45OtherClassAndNumbers(t *testing.T) {
	apxClean(t, [][2]string{
		{"2 yıl 6 ay çalıştı", "Worked for 2 years and 6 months."},
		{"Bu yüzden fazla mesai yaptı", "Worked overtime."},
		{"Yüzden fazla öğrenciye ders verdi", "Taught more than 100 students."},
	})
	apxFlagged(t, [][2]string{
		{"Öğrencilere ders verdi", "İlkokul 3. sınıf öğrencilerine ders verdi."},
	})
}
