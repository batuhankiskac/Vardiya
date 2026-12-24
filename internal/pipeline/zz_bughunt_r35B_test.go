package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Postings often give the last day without a year. The model does not know
// today's date and writes a year of its own.
func TestBughuntR35BDeadlineWithoutYear(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct{ text, quote, answer, want string }{
		{"Hemşire alınacaktır. Son başvuru tarihi: 15 Ocak", "Son başvuru tarihi: 15 Ocak", "2026-01-15", "2027-01-15"},
		{"Hemşire alınacaktır. Son başvuru tarihi: 15 Ocak", "Son başvuru tarihi: 15 Ocak", "2025-01-15", "2027-01-15"},
		{"Apply by January 5th.", "Apply by January 5th", "2024-01-05", "2027-01-05"},
		{"Son başvuru 30.12", "Son başvuru 30.12", "2025-12-30", "2026-12-30"},
		{"Son başvuru 20 Aralık", "Son başvuru 20 Aralık", "2026-12-20", "2026-12-20"}, // passed four days ago
		{"Son başvuru 20 Aralık", "Son başvuru 20 Aralık", "2027-12-20", "2026-12-20"},
		// A stated year stays, wherever it is written.
		{"Son başvuru: 15 Ocak 2026", "Son başvuru: 15 Ocak 2026", "2026-01-15", "2026-01-15"},
		{"Son başvuru: 15.01.26", "Son başvuru: 15.01.26", "2026-01-15", "2026-01-15"},
		{"Son başvuru: 5.1.26", "Son başvuru: 5.1.26", "2026-01-05", "2026-01-05"},
		{"2026 yaz stajı. Son başvuru: 15 Mart", "Son başvuru: 15 Mart", "2026-03-15", "2026-03-15"},
		{"Son başvuru: 15 Kasım 2027", "Son başvuru: 15 Kasım", "2027-11-15", "2027-11-15"},
		// No day in the quote: nothing to correct.
		{"Başvurular ay sonuna kadar alınır", "Başvurular ay sonuna kadar alınır", "2024-10-31", ""},
	} {
		e := Extraction{Summary: "x", Deadline: &c.answer}
		e.Evidence = append(e.Evidence, struct {
			Field string `json:"field"`
			Quote string `json:"quote"`
		}{"deadline", c.quote})
		p, _ := BuildPatch(e, c.text, now)
		got := ""
		if p.DeadlineAt != "" {
			got = model.ParseTime(p.DeadlineAt).In(trTZ).Format("2006-01-02")
		}
		if got != c.want {
			t.Errorf("%q answered %s: deadline %q, want %q", c.text, c.answer, got, c.want)
		}
	}
}

// The city list and its filter compare the stored name: "Istanbul" of an
// English posting was a second city next to "İstanbul".
func TestBughuntR35BCitySpelling(t *testing.T) {
	for in, want := range map[string]string{
		"Istanbul": "İstanbul", "izmir": "İzmir", "Eskisehir": "Eskişehir", "München": "Munich",
		"Muğla": "Muğla", "İstanbul, Ankara": "İstanbul, Ankara", "Kadıköy": "Kadıköy", "unknown": "",
	} {
		p, _ := BuildPatch(Extraction{Summary: "x", City: &in}, "x", time.Now())
		if p.City != want {
			t.Errorf("city %q stored as %q, want %q", in, p.City, want)
		}
	}
}

// The employer extends the deadline and rewrites work mode and pay in the text.
func TestBughuntR35BRewrittenPosting(t *testing.T) {
	ctx := context.Background()
	read := func(text, deadline, quoteD, remote, quoteR, pay string) (*Extraction, string) {
		e := &Extraction{Summary: "x", Remote: remote, Deadline: &deadline, SalaryText: &pay}
		for _, q := range [][2]string{{"deadline", quoteD}, {"remote", quoteR}} {
			e.Evidence = append(e.Evidence, struct {
				Field string `json:"field"`
				Quote string `json:"quote"`
			}{q[0], q[1]})
		}
		return e, text
	}
	const intro = "Mağazamıza satış danışmanı arıyoruz. "
	const old = intro + "Hibrit çalışma. Maaş 35.000 TL net. Son başvuru: 31 Aralık 2026."
	for _, c := range []struct {
		name, text                string
		deadline, remote, payText string
	}{
		{"rewritten", intro + "Ofiste çalışma. Maaş 45.000 TL net. Son başvuru: 15 Ocak 2027.", "", "unknown", ""},
		{"other part edited", old + " Servis vardır.", "2026-12-31T20:59:59Z", "hybrid", "35.000 TL net"},
		{"same words, other spacing", intro + "\n\nHİBRİT ÇALIŞMA.\nMaaş: 35.000 TL net\nSon başvuru - 31 Aralık 2026", "2026-12-31T20:59:59Z", "hybrid", "35.000 TL net"},
		{"no text in the listing", "", "2026-12-31T20:59:59Z", "hybrid", "35.000 TL net"},
	} {
		_, st := setup(t, &fakeLLM{})
		job := func(text string) model.Job {
			return model.Job{CanonicalKey: "acme|1", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: "Satış Danışmanı", Company: "Acme", CompanySlug: "acme",
				Remote: model.RemoteUnknown, EmploymentType: model.EmploymentUnknown, DescriptionText: text, RoleCategory: "other"}
		}
		ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{job(old)})
		if err != nil {
			t.Fatal(err)
		}
		e, text := read(old, "2026-12-31", "Son başvuru: 31 Aralık 2026", "hybrid", "Hibrit çalışma", "35.000 TL net")
		p, _ := BuildPatch(*e, text, time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC))
		if err := st.ApplyExtraction(ctx, ids[0], p, "2026-12-16T11:00:00Z"); err != nil {
			t.Fatal(err)
		}
		if _, err := st.ApplyFetch(ctx, "acme", "2026-12-24T10:00:00Z", []model.Job{job(c.text)}); err != nil {
			t.Fatal(err)
		}
		j, err := st.GetJob(ctx, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		if j.DeadlineAt != c.deadline || string(j.Remote) != c.remote || j.SalaryText != c.payText {
			t.Errorf("%s: deadline %q remote %q pay %q, want %q %q %q", c.name, j.DeadlineAt, j.Remote, j.SalaryText, c.deadline, c.remote, c.payText)
		}
		if c.deadline == "" && (len(j.Evidence) != 0 || j.SalaryMin != nil || j.Summary == "") {
			t.Errorf("%s: evidence %v, pay %v, summary %q", c.name, j.Evidence, j.SalaryMin, j.Summary)
		}
	}

	// What the user set by hand stays.
	_, st := setup(t, &fakeLLM{})
	id := addJob(t, st, "1", "Dev")
	if err := st.SetUserField(ctx, id, "deadline", "2026-12-31T20:59:59Z"); err != nil {
		t.Fatal(err)
	}
	next := model.Job{CanonicalKey: "acme|1", Source: model.ATSLever, SourceID: "1", URL: "https://x/1", Title: "Dev", Company: "Acme", CompanySlug: "acme", DescriptionText: "Everything is new here."}
	if _, err := st.ApplyFetch(ctx, "acme", "2026-12-24T10:00:00Z", []model.Job{next}); err != nil {
		t.Fatal(err)
	}
	if j, _ := st.GetJob(ctx, id); j.DeadlineAt != "2026-12-31T20:59:59Z" {
		t.Errorf("deadline of the user = %q", j.DeadlineAt)
	}
}
