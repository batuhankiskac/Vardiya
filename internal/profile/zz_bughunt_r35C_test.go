package profile

import (
	"encoding/json"
	"testing"
)

// A name that only stands inside a word of another name is another thing: the
// lines of the project "Shop" must not go to "Workshop Planner".
func TestBughuntR35CNameInsideWord(t *testing.T) {
	const cv = "PROJELER\nShop\n- Ürün listesi ekranını yazdım\n"
	var res cvResult
	if err := json.Unmarshal([]byte(`{"projects":[{"name":"Shop","tech":[],"quote":"Shop","bullets":[{"text":"Ürün listesi ekranını yazdım","tech":[],"quote":"Ürün listesi ekranını yazdım"}]}]}`), &res); err != nil {
		t.Fatal(err)
	}
	cur := &Profile{Projects: []Project{{ID: "p1", Name: "Workshop Planner"}}}
	got := buildProposal(cur, res, cv).Changes
	if len(got) != 1 || got[0].Section != "projects" || got[0].Duplicate {
		t.Errorf("proposal: %+v", got)
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Shop", "Workshop Planner", false},
		{"ING", "Boeing", false},
		{"Ege Üniv.", "Ege Üniversitesi", true},
		{"Migros", "Migros Ticaret A.Ş.", true},
		{"Teknoloji", "Acme Teknoloji", true},
		{"IŞIK Üniversitesi", "Işık Üniversitesi", true},
		{"", "Acme", false},
	} {
		if sameName(c.a, c.b) != c.want || sameName(c.b, c.a) != c.want {
			t.Errorf("sameName(%q, %q) is not %v", c.a, c.b, c.want)
		}
	}
}
