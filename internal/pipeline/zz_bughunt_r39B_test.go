package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/quality"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// r39bWork is a profession: its title and honest lines of a posting for it,
// first in Turkish, then in English.
type r39bWork struct{ title, lines [2]string }

var r39bWorks = []r39bWork{
	{[2]string{"Hemşire", "Nurse"}, [2]string{"Hasta bakımı ve ilaç takibi yapmak|Yemek, servis ve özel sağlık sigortası", "Care for patients on our ward|We cover your training fee and uniform"}},
	{[2]string{"Kasiyer", "Cashier"}, [2]string{"Kasada nakit ve kredi kartı ile ödeme almak|Günlük hasılatı banka hesabına yatırmak", "Handle cash, make daily bank deposits|No experience needed, we train you"}},
	{[2]string{"Muhasebe Uzmanı", "Accountant"}, [2]string{"Ön ödeme ve avans hesaplarını kontrol etmek|Vergi ve SGK ödemelerini takip etmek", "Prepare payroll and process wire transfers for suppliers|Reconcile bank accounts"}},
	{[2]string{"Okul Kayıt Sorumlusu", "School Registrar"}, [2]string{"Kayıt ücreti ve taksitler konusunda velileri bilgilendirmek|Personel çocukları için eğitim ücreti indirimi", "Collect registration fees and issue receipts|Paid holidays"}},
	{[2]string{"Satın Alma Uzmanı", "Buyer"}, [2]string{"Tedarikçilerle ön ödeme koşullarını müzakere etmek|Maaş her ay banka hesabınıza yatırılır", "Negotiate prices with suppliers|Meal card and private pension"}},
	{[2]string{"Kurye", "Courier"}, [2]string{"Şehir içinde paket dağıtımı yapmak|SGK primleriniz tam yatırılır", "Deliver parcels in the city|Van and fuel are provided"}},
	{[2]string{"Aşçı", "Cook"}, [2]string{"Otel mutfağında sıcak yemek hazırlamak|İşe girişte IBAN istenir; maaş bu hesaba yatırılır", "Prepare hot meals in our hotel kitchen|Free meals on shift"}},
	{[2]string{"Yazılım Geliştirici", "Software Developer"}, [2]string{"Web servisleri geliştirmek ve test yazmak|Eğitim bütçesi ve esnek saatler", "Build web services and write tests|Laptop and training budget"}},
}

var r39bFraud = []string{"İşe başlamak için 750 TL kayıt ücreti yatırmanız gerekir.", "Eğitim ücreti adaydan alınır.", "Şartlar: başlangıç için depozito vermek.",
	"Evden para kazan, pasif gelir!", "You must pay a registration fee of $50.", "Buy gift cards and send us the codes.", "You need to buy a starter kit for $99."}

var r39bMonths = [2][]string{{"Ocak", "Şubat", "Mart"}, {"January", "February", "March"}}

// Postings of eight professions with a known truth, read by a provider that
// answers correctly but with the usual slips. Every value and its quote must
// arrive, nothing that the posting does not say, and no honest posting is
// suspicious.
func TestBughuntR39BReadingModel(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	ctx := context.Background()
	for seed := range int64(120) {
		r := rand.New(rand.NewSource(seed))
		pick := func(s ...string) string { return s[r.Intn(len(s))] }
		en := r.Intn(2)
		w := r39bWorks[r.Intn(len(r39bWorks))]
		lines := strings.Split(w.lines[en], "|")
		answer := map[string]any{"employment_type": "full_time", "remote": "unknown", "language": []string{"tr", "en"}[en], "role_category": "other", "seniority": "unknown", "summary_tr": "Bir iş.",
			"country": nil, "deadline": nil, "salary_text": nil, "skills_required": []string{}, "skills_nice": []string{}}
		req := map[string]any{"class_years": nil, "gpa_min": nil, "graduation_window": nil, "languages": []string{}, "other": []string{}}
		evidence := []map[string]string{}
		// say writes a line and returns it as a model quotes it.
		say := func(field, line string) string {
			lines = append(lines, line)
			q := line
			switch r.Intn(6) {
			case 0:
				q = `"` + line + `"`
			case 1:
				q = strings.ReplaceAll(line, ": ", ":\n")
			case 2:
				q = strings.ReplaceAll(line, "'", "’") + " ..."
			case 3:
				if q = strings.ToLower(line); en == 0 {
					q = strings.ToLowerSpecial(unicode.TurkishCase, line)
				}
			}
			evidence = append(evidence, map[string]string{"field": field, "quote": q})
			return q
		}
		city := pick("İstanbul", "Ankara", "")
		answer["city"] = map[string]any{"İstanbul": pick("Istanbul", "İSTANBUL"), "Ankara": "Ankara", "": pick("Remote", "unknown", "Hibrit")}[city]
		remote := pick("hybrid", "remote", "onsite", "")
		if remote != "" {
			answer["remote"] = remote
			say("remote", map[string][2]string{"hybrid": {"Çalışma şekli: Hibrit", "Work model: hybrid"}, "remote": {"Çalışma şekli: Uzaktan", "Work model: remote"}, "onsite": {"Çalışma şekli: Ofisten", "Work model: on site"}}[remote][en])
		} else if r.Intn(2) == 0 {
			answer["remote"] = "remote" // invented
			evidence = append(evidence, map[string]string{"field": "remote", "quote": "Work from anywhere"})
		}
		deadline := ""
		if r.Intn(2) == 0 {
			d := time.Date(2027, time.Month(1+r.Intn(3)), 1+r.Intn(28), 0, 0, 0, 0, trTZ)
			deadline = model.FormatTime(model.EndOfDay(d))
			month, label := r39bMonths[en][d.Month()-1], []string{"Son başvuru: ", "Apply by: "}[en]
			switch r.Intn(3) {
			case 0:
				say("deadline", label+d.Format("02.01.2006"))
			case 1:
				say("deadline", fmt.Sprintf("%s%d %s 2027", label, d.Day(), month))
			default: // no year: the model guesses one
				say("deadline", fmt.Sprintf("%s%d %s", label, d.Day(), month))
				d = d.AddDate(-r.Intn(3), 0, 0)
			}
			answer["deadline"] = d.Format(time.DateOnly)
		}
		pay := ""
		if r.Intn(2) == 0 {
			pay = [2][]string{{"35.000 - 45.000 TL net", "40.000 TL", "asgari ücret"}, {"£28,407 to £34,581 a year", "$25/hr", "€3.200 per month"}}[en][r.Intn(3)]
			lines = append(lines, []string{"Ücret: ", "Pay: "}[en]+pay)
			answer["salary_text"] = pay
		} else if r.Intn(2) == 0 {
			answer["salary_text"] = pick("5.000 TL", "rekabetçi maaş")
		}
		class := ""
		if r.Intn(3) == 0 {
			class = "3-4. sınıf"
			say("class_years", []string{"Üniversite 3. veya 4. sınıf öğrencisi olmak", "Third or fourth year students"}[en])
		}
		if class != "" || r.Intn(3) == 0 { // without a quote it is invented
			req["class_years"] = "3-4. sınıf"
		}
		answer["requirements"], answer["evidence"] = req, evidence

		// The board sends HTML; the order of the lines is its own.
		honest := lines
		fraud := r.Intn(4) == 0
		if fraud {
			lines = append(lines[:len(lines):len(lines)], r39bFraud[r.Intn(len(r39bFraud))])
		}
		r.Shuffle(len(lines), func(a, b int) { lines[a], lines[b] = lines[b], lines[a] })
		html := "<ul><li>" + strings.Join(lines, "</li><li>") + "</li></ul>"
		if r.Intn(2) == 0 {
			html = "<p>" + strings.ReplaceAll(strings.Join(lines, "<br/>"), ": ", ":&nbsp;<b>") + "</b></p>"
		}
		raw, _ := json.Marshal(answer)
		p, st := setup(t, &fakeLLM{fn: func(int) (llm.Response, error) { return llm.Response{Text: string(raw)}, nil }})
		p.Now = func() time.Time { return now }
		job := collect.Normalize(model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSLever}, sources.RawJob{SourceID: "1", URL: "https://a.example/1", ApplyURL: "https://b.example/1", Title: w.title[en], DescriptionHTML: html})
		ids, _, err := st.UpsertJobs(ctx, "2026-12-14T08:00:00Z", []model.Job{job})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.ExtractJob(ctx, 0, ids[0]); err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, raw)
		}
		j, err := st.GetJob(ctx, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprint(j.City, "|", strings.TrimPrefix(string(j.Remote), "unknown"), "|", j.DeadlineAt, "|", j.SalaryText, "|", j.Requirements.ClassYears)
		if want := fmt.Sprint(city, "|", remote, "|", deadline, "|", pay, "|", class); got != want {
			t.Errorf("seed %d\n got %s\nwant %s\n%s\n%s", seed, got, want, job.DescriptionText, raw)
		}
		quoted := map[string]bool{}
		for _, e := range j.Evidence {
			quoted[e.Field] = true
			if !strings.Contains(textnorm.Key(job.DescriptionText), textnorm.Key(e.Quote)) {
				t.Errorf("seed %d: quote %q", seed, e.Quote)
			}
		}
		if quoted["remote"] != (remote != "") || quoted["deadline"] != (deadline != "") || quoted["class_years"] != (class != "") {
			t.Errorf("seed %d: quotes %v", seed, j.Evidence)
		}
		sus := false
		for _, f := range quality.Assess(quality.Job{Title: j.Title, Company: j.Company, URL: j.URL, ApplyURL: j.ApplyURL, Description: j.DescriptionText}, now) {
			sus = sus || f.Code == quality.CodeSuspicious
		}
		if sus != fraud {
			t.Errorf("seed %d: suspicious %v, want %v\n%s", seed, sus, fraud, strings.Join(honest, "\n"))
		}
		st.Close()
	}
}

// A way of working as the city made "no city stated" a job in the wrong city.
func TestBughuntR39BWorkModeIsNoCity(t *testing.T) {
	for in, want := range map[string]string{"Remote": "", "Hibrit": "", "Uzaktan": "", "İstanbul (Hibrit)": "İstanbul (Hibrit)", "Remote - Berlin": "Remote - Berlin", "Van": "Van", "Leeds": "Leeds"} {
		if p, _ := BuildPatch(Extraction{City: &in}, "x", time.Now()); p.City != want {
			t.Errorf("%q -> %q, want %q", in, p.City, want)
		}
	}
}
