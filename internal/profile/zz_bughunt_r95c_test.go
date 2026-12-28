package profile

import "testing"

func r95cDup(cs []ImportChange) (out []bool) {
	for _, c := range cs {
		out = append(out, c.Duplicate)
	}
	return out
}

func r95cEq(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Neighbours of the rules for a job and a bullet changed by hand.
func TestR95ImportNeighbours(t *testing.T) {
	job := func(role string, bullets ...string) Experience {
		e := Experience{ID: "exp.a", Company: "Örnek Lojistik", Role: role, Start: "2019-03", End: "2021-05"}
		for _, b := range bullets {
			e.Bullets = append(e.Bullets, Bullet{Text: b})
		}
		return e
	}
	two := func(a, b map[string]any) map[string]any {
		return map[string]any{"experience": append(a["experience"].([]any), b["experience"].([]any)...)}
	}
	cv := func(role string, bullets ...string) map[string]any {
		return r95bJob("Örnek Lojistik", role, "2019-03", "2021-05", bullets...)
	}
	for _, c := range []struct {
		name string
		have Experience
		cv   map[string]any
		want []bool
	}{
		{"two posts at once, one of them known", job("Lojistik Uzmanı"), two(cv("Lojistik Uzmanı"), cv("İş Güvenliği Temsilcisi")), []bool{true, false}},
		{"bullets built alike, the first is known", job("Şef", "Satış ekibinde 5 kişiyi yönetti ve eğitti"), cv("Şef", "Satış ekibinde 5 kişiyi yönetti ve eğitti", "Destek ekibinde 5 kişiyi yönetti ve eğitti"), []bool{true, true, false}},
		{"a CV in the other language", job("Şef", "Satış ekibini yönetti ve yeni çalışanları eğitti"), cv("Şef", "Led the sales team and trained the new staff"), []bool{true, true}},
		{"a job without bullets takes them", job("Şef"), cv("Şef", "Led the sales team and trained the new staff"), []bool{true, false}},
	} {
		if got := r95cDup(r95bPropose(t, &Profile{Experience: []Experience{c.have}}, c.cv)); !r95cEq(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"+49 555 000 00 01", "+90 555 000 00 01", false}, {"0090 555 000 00 01", "0555 000 00 01", true},
		{"+44 20 7946 0000", "020 7946 0000", true}, {"112", "0112", false}, {"", "", false},
	} {
		if got := samePhone(c.a, c.b); got != c.want {
			t.Errorf("%q and %q: %v", c.a, c.b, got)
		}
	}
	for name, want := range map[string]bool{"B Sınıfı Ehliyet": true, "Driver's License (Class C)": true, "Forklift ehliyeti": false, "Teaching licence": false, "SRC belgesi": false} {
		if drivingLicence(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}
