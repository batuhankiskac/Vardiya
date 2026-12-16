package profile

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

const cvText = `Ayşe Örnek
ayse.ornek@example.com · +90 555 000 00 00 · İstanbul
EĞİTİM
Örnek Teknik Üniversitesi, Bilgisayar Mühendisliği (Lisans), 2023 - 2027. GNO 3.30/4.00
DENEYİM
Atölye Yazılım - Yaz Stajyeri (Temmuz 2025 - Ağustos 2025)
- Go ile yazılmış REST servisine sayfalama uç noktaları ekledim.
- Servis için birim testleri yazdım.
PROJELER
Kuyruk - Redis tabanlı iş kuyruğu (Go, Redis)
- Redis ile gecikmeli iş kuyruğu geliştirdim.
BECERİLER
Go, Python, Redis, Docker
DİLLER
İngilizce - B2
`

type fakeRunner struct{ answer string }

func (f fakeRunner) Run(context.Context, llm.Task, llm.Request) (llm.Response, error) {
	return llm.Response{JSON: json.RawMessage(f.answer)}, nil
}

const cvAnswer = `{
 "basics":{"name":"Ayşe Örnek","email":"ayse.ornek@example.com","phone":"+90 555 000 00 00","city":"İstanbul","links":[]},
 "education":[
  {"school":"Örnek Teknik Üniversitesi","degree":"Lisans","field":"Bilgisayar Mühendisliği","start":"2023","end":"2027","gpa":3.3,"gpa_scale":4,"notes":null,"quote":"Örnek Teknik Üniversitesi, Bilgisayar Mühendisliği (Lisans)"},
  {"school":"Uydurma Koleji","degree":null,"field":null,"start":null,"end":null,"gpa":null,"gpa_scale":null,"notes":null,"quote":"Uydurma Koleji 2019"}],
 "experience":[{"company":"Atölye Yazılım","role":"Yaz Stajyeri","type":"internship","location":null,"start":"2025-07","end":"2025-08","quote":"Atölye Yazılım - Yaz Stajyeri",
  "bullets":[
   {"text":"Go ile yazılmış REST servisine sayfalama uç noktaları ekledi.","tech":["Go","REST"],"quote":"Go ile yazılmış REST servisine sayfalama uç noktaları ekledim."},
   {"text":"Servisi 40 kat hızlandırdı.","tech":[],"quote":"Servis için birim testleri yazdım."},
   {"text":"Kubernetes kümesini yönetti.","tech":["Kubernetes"],"quote":"Kubernetes kümesini yönettim."}]}],
 "projects":[{"name":"Kuyruk","url":null,"start":null,"end":null,"tech":["Go","Redis","Kafka"],"quote":"Kuyruk - Redis tabanlı iş kuyruğu",
  "bullets":[{"text":"Redis ile gecikmeli iş kuyruğu geliştirdi.","tech":["Redis"],"quote":"Redis ile gecikmeli iş kuyruğu geliştirdim."}]}],
 "skills":[{"name":"Go","group":null,"quote":"Go, Python"},{"name":"Redis","group":null,"quote":"Redis"},{"name":"Rust","group":null,"quote":"Rust"}],
 "languages":[{"language":"İngilizce","level":"B2","quote":"İngilizce - B2"}],
 "certifications":[]}`

func TestImportProposalVerifiesAndDiffs(t *testing.T) {
	cur := New()
	cur.Basics.City = "Ankara" // differs -> update
	prop, err := ProposeFromCV(context.Background(), fakeRunner{cvAnswer}, cur, cvText)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]ImportChange{}
	for _, c := range prop.Changes {
		by[c.Section+"/"+c.Title] = c
	}
	// Invented school, the bullet with an invented number, the Kubernetes bullet and the Rust skill are all dropped.
	if _, ok := by["education/Uydurma Koleji"]; ok {
		t.Error("unverified education kept")
	}
	if _, ok := by["skills/Rust"]; ok {
		t.Error("unverified skill kept")
	}
	if prop.Dropped != 4 {
		t.Errorf("dropped = %d, want 4", prop.Dropped)
	}
	exp := by["experience/Yaz Stajyeri @ Atölye Yazılım"]
	var ex Experience
	_ = json.Unmarshal([]byte(exp.Payload), &ex)
	if len(ex.Bullets) != 1 || !strings.Contains(ex.Bullets[0].Text, "sayfalama") {
		t.Errorf("experience bullets = %+v", ex.Bullets)
	}
	proj := by["projects/Kuyruk"]
	var pr Project
	_ = json.Unmarshal([]byte(proj.Payload), &pr)
	for _, tch := range pr.Tech {
		if tch == "Kafka" {
			t.Error("technology not in the CV must be dropped")
		}
	}
	if c := by["basics/Şehir"]; c.Op != OpUpdate || c.Old != "Ankara" {
		t.Errorf("city change = %+v", c)
	}
	if c := by["basics/Ad soyad"]; c.Op != OpFill {
		t.Errorf("name change = %+v", c)
	}

	// Accept everything except the city update, then apply.
	var accepted []ImportChange
	for _, c := range prop.Changes {
		if c.Title != "Şehir" {
			accepted = append(accepted, c)
		}
	}
	out, err := ApplyImport(cur, accepted)
	if err != nil {
		t.Fatal(err)
	}
	if out.Basics.City != "Ankara" || out.Basics.Name != "Ayşe Örnek" {
		t.Errorf("basics = %+v", out.Basics)
	}
	if out.Experience[0].ID != "exp.atolye" || out.Experience[0].Bullets[0].ID != "exp.atolye.b1" || out.Projects[0].ID != "proj.kuyruk" {
		t.Errorf("ids not assigned: %+v %+v", out.Experience, out.Projects)
	}
	if out.SkillCount() != 2 || out.Skills[0].Name != "Beceriler" {
		t.Errorf("skills = %+v", out.Skills)
	}
	if HasErrors(Validate(out)) {
		t.Errorf("result invalid: %+v", Validate(out))
	}
	if cur.Basics.Name != "" || len(cur.Experience) != 0 {
		t.Error("ApplyImport must not modify its input")
	}

	// Importing the same CV into the result flags everything as duplicate.
	prop2, err := ProposeFromCV(context.Background(), fakeRunner{cvAnswer}, out, cvText)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range prop2.Changes {
		if !c.Duplicate && c.Section != "basics" {
			t.Errorf("second import not a duplicate: %+v", c)
		}
	}
}
