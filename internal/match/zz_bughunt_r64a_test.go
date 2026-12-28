package match

import "testing"

// The posting prefers these students, and they are excluded.
func TestR64AThePreferredAreNotExcluded(t *testing.T) {
	for _, c := range []struct {
		req  string
		year int
		out  bool
	}{
		{"3. ve 4. sınıf öğrencileri, tercihen son sınıf", 1, true},             // control: R63A-5
		{"3. ve 4. sınıf öğrencileri, tercihen son sınıf", 4, false},            // control
		{"3. veya 4. sınıf (tercihen son sınıf)", 1, true},                      // control: R63A-5
		{"3. sınıf öğrencisi, 4. sınıf tercih sebebidir", 4, false},             // control: a number
		{"4. sınıf öğrencisi, tercihen yüksek lisans yapmayı düşünen", 1, true}, // control: R63A-5
		{"2. ve 3. sınıf öğrencileri", 4, true},                                 // control
		{"3. sınıf öğrencisi, son sınıf tercih sebebidir", 4, false},
		{"2. veya 3. sınıf (tercihen son sınıf)", 4, false},
		{"3. sınıf (son sınıf tercih edilir)", 4, false},
		{"3. ve 4. sınıf öğrencileri, tercihen 4. sınıf olmak üzere tüm lisans öğrencileri", 1, false},
	} {
		if got, why := r58bClass(c.req, c.year); (got == fail) != c.out {
			t.Errorf("%q, a student of year %d: verdict %v (%s), want excluded %v", c.req, c.year, got, why, c.out)
		}
	}
}
