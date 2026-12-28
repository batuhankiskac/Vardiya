package i18n

import "testing"

// R70B-2: a stored text of the app is read in the language of today.
func TestRelocalize(t *testing.T) {
	was := Current()
	defer SetCurrent(was)
	for _, c := range []struct {
		key  string
		args [2][]any // tr, en
	}{
		{"match.filter.langUnknown", [2][]any{}},
		{"match.filter.finalYear", [2][]any{{3}, {3}}},
		{"match.filter.classFail", [2][]any{{"3-4", 2}, {"3-4", 2}}},
		{"match.filter.gpaFail", [2][]any{{3.0, 2.5}, {3.0, 2.5}}},
		{"match.filter.cityFail", [2][]any{{"İzmir (100%)"}, {"İzmir (100%)"}}},
		{"match.filter.employmentFail", [2][]any{{T(TR, KeyEmployment("internship"))}, {T(EN, KeyEmployment("internship"))}}},
	} {
		tr, en := T(TR, c.key, c.args[0]...), T(EN, c.key, c.args[1]...)
		for _, x := range []struct{ now, text, want string }{{EN, tr, en}, {TR, en, tr}, {TR, tr, tr}, {EN, en, en}} {
			SetCurrent(x.now)
			if got := Relocalize(x.text, "match.filter."); got != x.want {
				t.Errorf("%s in %s: %q gives %q, want %q", c.key, x.now, x.text, got, x.want)
			}
		}
	}
	SetCurrent(EN)
	for _, own := range []string{"", "a text of the user", T(TR, "apply.note.salaryMissing")} {
		if got := Relocalize(own, "match.filter."); got != own {
			t.Errorf("%q became %q", own, got)
		}
	}
}
