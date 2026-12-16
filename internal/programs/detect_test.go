package programs

import (
	"os"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDetectOpen(t *testing.T) {
	now := time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)
	const page = "https://www.youthall.com/tr/yetenek-programlari/aselsan-test"
	cases := []struct {
		file     string
		status   string
		applyURL string
	}{
		{"youthall_closed.html", StatusClosed, ""},
		{"youthall_open.html", StatusOpen, "https://www.youthall.com/tr/aselsan/a-yetenek-3_10/"},
		{"official_validthrough.html", StatusOpen, "https://kariyer.example.com/apply/1"},
		// validThrough in the past wins over an apply button left on the page.
		{"official_validthrough_past.html", StatusClosed, ""},
	}
	for _, c := range cases {
		d := DetectOpen(fixture(t, c.file), page, now)
		if d.Status != c.status || d.ApplyURL != c.applyURL {
			t.Errorf("%s: got %+v want status=%q apply=%q", c.file, d, c.status, c.applyURL)
		}
	}
}

func TestDetectOpenNavLinkIsNotAnApplyButton(t *testing.T) {
	doc := `<html><body><a href="/basvuru-sureci">Başvuru süreci</a><p>Merhaba</p></body></html>`
	if d := DetectOpen(doc, "https://x.example/", time.Now()); d.Status != StatusUnknown {
		t.Fatalf("got %+v", d)
	}
}

func TestDetectOpenRelativeApplyLink(t *testing.T) {
	doc := `<html><body><a href="/tr/apply/9">Başvur</a></body></html>`
	d := DetectOpen(doc, "https://x.example/tr/programs/a", time.Now())
	if d.Status != StatusOpen || d.ApplyURL != "https://x.example/tr/apply/9" {
		t.Fatalf("got %+v", d)
	}
}

func TestParseYouthall(t *testing.T) {
	p, ok := ParseYouthall(fixture(t, "youthall_closed.html"), "https://www.youthall.com/tr/yetenek-programlari/aselsan-test")
	if !ok {
		t.Fatal("no program")
	}
	if p.Company != "ASELSAN" || p.Name != "A Yetenek Yaz Stajı Programı" || p.Type != TypeSummer ||
		p.StartMonth != 3 || p.Location != "Ankara" || len(p.Classes) != 2 || p.Classes[0] != 3 || p.Key != "youthall-aselsan-test" || p.Source != SourceYouthall {
		t.Fatalf("got %+v", p)
	}
	if _, ok := ParseYouthall("<html><body>nothing</body></html>", "https://x"); ok {
		t.Fatal("page without Course must not parse")
	}
}
