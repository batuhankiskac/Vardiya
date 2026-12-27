package webfetch

import "testing"

func TestR42RobotsNonASCII(t *testing.T) {
	r := parseRobots("User-agent: *\nDisallow: /ilan/özel\nDisallow: /%c5%9f\n", "vardiya")
	for _, p := range []string{"/ilan/%C3%B6zel", "/%C5%9F"} {
		if r.allowed(p) {
			t.Errorf("%s allowed, want disallowed", p)
		}
	}
	if !r.allowed("/ilan/1") {
		t.Error("/ilan/1 disallowed")
	}
}

func TestR42IdentifierArray(t *testing.T) {
	for _, v := range []string{"1", "2"} {
		doc := `<script type="application/ld+json">{"@type":"JobPosting","title":"a","identifier":[{"@type":"PropertyValue","name":"Acme","value":"` + v + `"}]}</script>`
		if got := ParseJobPostings(doc)[0].Identifier; got != v {
			t.Errorf("identifier %q want %q", got, v)
		}
	}
}
