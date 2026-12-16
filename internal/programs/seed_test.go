package programs

import (
	"strings"
	"testing"
)

func TestSeedIsValid(t *testing.T) {
	ps, err := Seed()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) < 10 {
		t.Fatalf("only %d seed programs", len(ps))
	}
	for _, p := range ps {
		if !strings.HasPrefix(p.URL, "https://www.youthall.com/tr/yetenek-programlari/") {
			t.Errorf("%s: seed URL must be a verified Youthall program page: %s", p.Key, p.URL)
		}
		for _, w := range p.Windows {
			if w.Confidence != Verified || w.Source == "" {
				t.Errorf("%s: seed windows need a stated source", p.Key)
			}
		}
	}
}

func TestParseSeedRejectsBadInput(t *testing.T) {
	for name, y := range map[string]string{
		"missing url": "- key: a\n  company: A\n  name: B\n  type: summer_internship\n",
		"bad type":    "- key: a\n  company: A\n  name: B\n  type: x\n  url: u\n",
		"dup key":     "- {key: a, company: A, name: B, type: new_grad, url: u}\n- {key: a, company: A, name: B, type: new_grad, url: u}\n",
		"bad month":   "- {key: a, company: A, name: B, type: new_grad, url: u, start_month: 13}\n",
	} {
		if _, err := parseSeed([]byte(y)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
