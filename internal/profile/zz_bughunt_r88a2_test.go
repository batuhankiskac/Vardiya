package profile

import "testing"

func TestR88ALinkKey(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"https://www.linkedin.com/in/ada/", "linkedin.com/in/ada", true},
		{"https://www.linkedin.com/company/acme", "linkedin.com/in/acme", false},
		{"https://de.linkedin.com/in/ada?trk=x", "linkedin.com/in/ada", true},
		{"https://example.com/linkedin.com/in/ada", "linkedin.com/in/ada", false},
		{"https://example.com/?u=linkedin.com/in/ada", "linkedin.com/in/ada", false},
		{"https://www.linkedin.com/in/ada-%C3%B6rnek/", "linkedin.com/in/ada-örnek", true},
	} {
		if (linkKey(c.a) == linkKey(c.b)) != c.same {
			t.Errorf("%s / %s: same %v", c.a, c.b, !c.same)
		}
	}
}
