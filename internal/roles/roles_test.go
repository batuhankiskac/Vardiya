package roles

import "testing"

func TestFromTitle(t *testing.T) {
	cases := []struct{ title, dept, want string }{
		{"Backend Developer Intern", "", Software},
		{"Yazılım Geliştirme Stajyeri", "", Software},
		{"Frontend Engineer", "", Software},
		{"Siber Güvenlik Stajyeri", "", Security},
		{"Application Security Engineer", "", Security},
		{"Gömülü Yazılım Mühendisi", "", Hardware},
		{"FPGA Design Intern", "", Hardware},
		{"DevOps Engineer", "", DevOps},
		{"IT Infrastructure Internship", "", DevOps},
		{"Data Scientist Intern", "", Data},
		{"Veri Analisti Stajyeri", "", Data},
		{"Machine Learning Engineer", "", Data},
		{"Product Manager", "", Product},
		{"UX Designer", "", Product},
		{"Uzun Dönem İnsan Kaynakları Stajyeri", "", Business},
		{"Pazarlama Stajyeri", "", Business},
		{"Finance Intern", "", Business},
		{"Product Specialist", "", Product},
		{"Product Operations Intern", "", Product},
		{"Growth Specialist", "", Business},
		{"Customer Success Specialist", "", Business},
		{"Talent Operations Intern", "", Business},
		{"Talent Partner", "", Business},
		{"Stajyer", "", Other},
		{"Stajyer", "Engineering", Software},
		{"Barista", "", Other},
	}
	for _, c := range cases {
		if got := FromTitle(c.title, c.dept); got != c.want {
			t.Errorf("FromTitle(%q,%q) = %q, want %q", c.title, c.dept, got, c.want)
		}
	}
}

func TestValid(t *testing.T) {
	if !Valid("software") || Valid("nonsense") || Valid("") {
		t.Fatal("Valid misbehaves")
	}
}
