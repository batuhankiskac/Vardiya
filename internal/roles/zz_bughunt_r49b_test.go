// file: internal/roles/zz_bughunt_r49b_test.go
package roles

import "testing"

// Words of the technology rules that mean something else in these titles.
func TestR49NotTechnology(t *testing.T) {
	for _, c := range []struct{ title, not string }{
		{"Sosyal Güvenlik Uzmanı", Security},
		{"Social Security Specialist", Security},
		{"Altyapı İnşaat Mühendisi", DevOps},
		{"Food Scientist", Data},
		{"Mobile Plant Fitter", Software},
		{"Hardware Store Assistant", Hardware},
		{"Network Marketing Uzmanı", DevOps},
	} {
		if got := FromTitle(c.title, ""); got == c.not {
			t.Errorf("%s is %s", c.title, got)
		}
	}
	for title, want := range map[string]string{
		"Kalıp Tasarım Mühendisi": Engineering, "Mechanical Design Engineer": Engineering,
		// controls
		"Siber Güvenlik Uzmanı": Security, "Altyapı Uzmanı": DevOps, "IT Infrastructure Engineer": DevOps, "Data Scientist": Data, "Network Engineer": DevOps,
		"Mobile Developer": Software, "Hardware Engineer": Hardware, "İnşaat Mühendisi": Engineering, "Grafik Tasarımcı": Product, "FPGA Design Engineer": Hardware,
	} {
		if got := FromTitle(title, ""); got != want {
			t.Errorf("%s is %s, want %s", title, got, want)
		}
	}
}
