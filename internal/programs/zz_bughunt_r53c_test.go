// file: internal/programs/zz_bughunt_r53c_test.go
package programs

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/profile"
)

// The class years of a programme are years of a bachelor's degree. The first
// year of a master's is no "class 1": the page of the shipped entry even names it.
func TestR53MasterStudentIsNotAFirstYear(t *testing.T) {
	seed, err := Seed()
	if err != nil {
		t.Fatal(err)
	}
	var borusan Program // notes: "lisans 3-4. sınıf ve yüksek lisans 1. sınıf"
	for _, p := range seed {
		if p.Key == "borusan-alpha-internship" {
			borusan = p
		}
	}
	if borusan.Key == "" {
		t.Fatal("seed entry is gone")
	}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	who := func(degree, start, end string) Person {
		pr := profile.New()
		pr.Education = []profile.Education{{School: "İTÜ", Degree: degree, Field: "Endüstri Mühendisliği", Start: start, End: end}}
		return PersonFrom(pr, now)
	}
	// Controls: a first-year bachelor's student is out, a third-year one is in.
	if v := Check(borusan, who("Lisans", "2026-09", "2030-06")).Verdict; v != Ineligible {
		t.Fatalf("control: first year = %s", v)
	}
	if v := Check(borusan, who("Lisans", "2024-09", "2028-06")).Verdict; v != Eligible {
		t.Fatalf("control: third year = %s", v)
	}
	if e := Check(borusan, who("Yüksek Lisans", "2026-09", "2028-06")); e.Verdict == Ineligible {
		t.Errorf("master's student, first year: %s %v, want yes or unknown", e.Verdict, e.Reasons)
	}
}

// The address of a programme of the shipped list, pasted into "add programme",
// is that programme and not a second one.
func TestR53AddingAListedPageMakesNoSecondProgram(t *testing.T) {
	r := newRepo(t)
	ctx, now := context.Background(), time.Now()
	seed, err := Seed()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SyncSeed(ctx, seed, now); err != nil {
		t.Fatal(err)
	}
	add := func(name, url string) int64 {
		doc := fmt.Sprintf(`<script type="application/ld+json">{"@type":"Course","name":%q,"provider":{"@type":"Organization","name":"ASELSAN"}}</script>`, name)
		p, ok := ParseYouthall(doc, url)
		if !ok {
			t.Fatal("control: page not read")
		}
		id, err := r.Add(ctx, p, now)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	count := func() int {
		ps, err := r.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return len(ps)
	}
	// Control: a page that is not listed is added, once.
	const other = "https://www.youthall.com/tr/yetenek-programlari/baska-bir-program"
	if a, b := add("Başka", other), add("Başka", other); a != b || count() != len(seed)+1 {
		t.Fatalf("control: ids %d %d, %d programmes", a, b, count())
	}
	add("A Yetenek Yaz Stajı Programı", "https://www.youthall.com/tr/yetenek-programlari/aselsan-a-yetenek-yaz-staji-programi")
	if n := count(); n != len(seed)+1 {
		t.Errorf("%d programmes, want %d: ASELSAN A Yetenek is listed twice", n, len(seed)+1)
	}
}
