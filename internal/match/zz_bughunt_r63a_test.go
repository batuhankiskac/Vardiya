package match

import "testing"

// A preference that is only a part of who may apply opens the posting to nobody else.
func TestR63APreferenceInsideTheGroup(t *testing.T) {
	for _, c := range []struct {
		req  string
		year int
		out  bool
	}{
		{"3. ve 4. sınıf öğrencileri", 1, true},                      // control
		{"3. ve 4. sınıf öğrencileri, tercihen 4. sınıf", 1, true},   // control
		{"3. ve 4. sınıf öğrencileri, tercihen son sınıf", 4, false}, // control
		{"4. sınıf (tercihen), 3. sınıf", 3, false},                  // control: R62A-1
		{"3. sınıf (tercihen), son sınıf", 4, false},                 // control
		{"Tüm sınıflar, tercihen 3, 4. sınıf", 1, false},             // control: R61A-1
		{"Son sınıf (tercihen mühendislik), 3. sınıf", 3, false},     // control: R62A-1
		{"3. ve 4. sınıf öğrencileri, tercihen son sınıf", 1, true},
		{"3. veya 4. sınıf (tercihen son sınıf)", 1, true},
		{"4. sınıf öğrencisi, tercihen yüksek lisans yapmayı düşünen", 1, true},
		{"3. veya 4. sınıf, tercihen her gün ofise gelebilen", 1, true},
		{"3. veya 4. sınıf öğrencisi, tercihen tüm yaz çalışabilecek", 1, true},
	} {
		if got, why := r58bClass(c.req, c.year); (got == fail) != c.out {
			t.Errorf("%q, a student of year %d: verdict %v (%s), want excluded %v", c.req, c.year, got, why, c.out)
		}
	}
}
