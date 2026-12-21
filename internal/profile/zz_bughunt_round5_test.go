package profile

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

type bhRunner string

func (r bhRunner) Run(context.Context, llm.Task, llm.Request) (llm.Response, error) {
	return llm.Response{JSON: json.RawMessage(r)}, nil
}

func bhImport(t *testing.T, cv, reply string) ([]Issue, *Profile, ImportProposal, error) {
	t.Helper()
	prop, err := ProposeFromCV(context.Background(), bhRunner(reply), New(), cv)
	if err != nil {
		t.Fatal(err)
	}
	var sel []ImportChange
	for _, c := range prop.Changes {
		if !c.Duplicate {
			sel = append(sel, c)
		}
	}
	next, err := ApplyImport(New(), sel)
	if err != nil {
		t.Fatal(err)
	}
	issues, err := File{Path: filepath.Join(t.TempDir(), FileName)}.Save(next)
	return issues, next, prop, err
}

func TestBughuntPR1(t *testing.T) {
	cv := "Deniz Ornek\ngithub.com/denizornek\nDeneyim: Ornek Market kasiyer 2020-2022 kasada satis yapti, stok saydi."
	reply := `{"basics":{"name":"Deniz Ornek","links":[{"label":"GitHub","url":"github.com/denizornek"}]}}`
	issues, _, _, err := bhImport(t, cv, reply)
	if err != nil {
		t.Fatalf("import with a scheme-less CV link cannot be saved: %v %+v", err, issues)
	}
}

func TestBughuntPR2(t *testing.T) {
	cv := "Deniz Ornek\nOrnek Universitesi Isletme Lisans 2018-2022, Not ortalamasi: 85\nBecerilerim: Excel, muhasebe."
	reply := `{"education":[{"school":"Ornek Universitesi","gpa":85,"gpa_scale":null,"quote":"Ornek Universitesi Isletme Lisans"}]}`
	issues, _, _, err := bhImport(t, cv, reply)
	if err != nil {
		t.Fatalf("100-point GPA blocks the whole import: %v %+v", err, issues)
	}
}

func TestBughuntPR3(t *testing.T) {
	cv := "Deniz Ornek yazilim gelistirici. Beceriler: C, C++, C# ve temel elektronik bilgisi, takim calismasi."
	reply := `{"skills":[{"name":"C","quote":"C"},{"name":"C++","quote":"C++"},{"name":"C#","quote":"C#"}]}`
	_, next, prop, err := bhImport(t, cv, reply)
	if err != nil {
		t.Fatal(err)
	}
	if next.SkillCount() != 3 {
		t.Fatalf("imported %d of 3 skills; proposal dup flags: %v %v %v", next.SkillCount(), prop.Changes[0].Duplicate, prop.Changes[1].Duplicate, prop.Changes[2].Duplicate)
	}
}

func TestBughuntPR4(t *testing.T) {
	cv := "Deniz Ornek\nProje: Depo Takip uygulamasi, stok sayimi icin gelistirildi ve ekipce kullanildi."
	reply := `{"projects":[{"name":"Depo Takip","url":"https://github.com/invented/depo","quote":"Proje: Depo Takip uygulamasi"}]}`
	_, next, _, err := bhImport(t, cv, reply)
	if err != nil {
		t.Fatal(err)
	}
	if u := next.Projects[0].URL; u != "" {
		t.Fatalf("project URL not in the CV was imported: %q", u)
	}
}

func TestBughuntPR2Scales(t *testing.T) {
	cv := "Deniz Ornek\nOrnek Universitesi Isletme Lisans 2018-2022, Not ortalamasi: 7.5 veya 3.2 veya 90\nBecerilerim: Excel, muhasebe."
	for _, c := range []struct {
		gpa, scale string
		want, of   float64
	}{{"7.5", "null", 0, 0}, {"7.5", "10", 7.5, 10}, {"3.2", "null", 3.2, 0}, {"90", "4", 0, 0}} {
		reply := `{"education":[{"school":"Ornek Universitesi","gpa":` + c.gpa + `,"gpa_scale":` + c.scale + `,"quote":"Ornek Universitesi Isletme Lisans"}]}`
		_, next, _, err := bhImport(t, cv, reply)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if e := next.Education[0]; e.GPA != c.want || e.GPAScale != c.of {
			t.Errorf("%+v: got %v/%v", c, e.GPA, e.GPAScale)
		}
	}
}

// "05/2022 - 2022" is a valid period, and a reversed one must not block the
// whole import.
func TestBughuntPR5(t *testing.T) {
	cv := "Deniz Ornek\nOrnek Market kasiyer 05/2022 - 2022\nOrnek Universitesi Isletme Lisans 2022 - 2018, takim calismasi."
	reply := `{"experience":[{"company":"Ornek Market","role":"kasiyer","type":"unknown","start":"2022-05","end":"2022","quote":"Ornek Market kasiyer","bullets":[]}],
		"education":[{"school":"Ornek Universitesi","start":"2022","end":"2018","quote":"Ornek Universitesi Isletme Lisans"}]}`
	issues, next, _, err := bhImport(t, cv, reply)
	if err != nil {
		t.Fatalf("import blocked: %+v", issues)
	}
	if e := next.Experience[0]; e.Start != "2022-05" || e.End != "2022" {
		t.Errorf("experience = %s – %s", e.Start, e.End)
	}
	if e := next.Education[0]; e.End != "" {
		t.Errorf("reversed period kept: %s – %s", e.Start, e.End)
	}
}
