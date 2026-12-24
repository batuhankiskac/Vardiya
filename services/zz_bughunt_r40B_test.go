package services

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The model: some months of a normal person's applications, most of them in one
// field of work, and the mails the employers send. It knows which application a
// mail is about, and what a careful person could tell from the mail and the list.
type r40BEmployer struct {
	brand, legal, domain string
	family               string // of parent, subsidiaries and namesakes
	tr, agency           bool
}

var r40BEmployers = []r40BEmployer{
	{"Globex", "Globex Ltd", "globex.com", "globex", false, false},
	{"Globex Medical", "Globex Medical Ltd", "globexmedical.com", "globex", false, false},
	{"Initech", "Initech Inc", "initech.com", "", false, false},
	{"Hooli", "Hooli Group plc", "hooli.com", "hooli", false, false},
	{"Hooli Foods", "Hooli Foods Ltd", "hooli.com", "hooli", false, false}, // on the domain of the parent
	{"Northwind Traders", "Northwind Traders Ltd", "northwind.com", "", false, false},
	{"Leeds City Council", "Leeds City Council", "leeds.gov.uk", "", false, false},
	{"Kent Hospital", "Kent Hospital NHS Trust", "kenthospital.nhs.uk", "", false, false},
	{"Umbrella", "Umbrella GmbH", "umbrella.de", "", false, false},
	{"Stark Industries", "Stark Industries LLC", "stark.com", "", false, false},
	{"Wonka", "Wonka Ltd", "wonka.co.uk", "", false, false},
	{"Oakfield School", "Oakfield School", "oakfield.sch.uk", "", false, false},
	{"Blue Harbour Hotel", "Blue Harbour Hotel Ltd", "blueharbour.co.uk", "", false, false},
	{"Brightpath Recruitment", "Brightpath Recruitment Ltd", "brightpath.co.uk", "", false, true},
	{"Yıldız Holding", "Yıldız Holding A.Ş.", "yildiz.com.tr", "yildiz", true, false},
	{"Yıldız Lojistik", "Yıldız Lojistik A.Ş.", "yildizlojistik.com.tr", "yildiz", true, false},
	{"Akçay Üniversitesi", "Akçay Üniversitesi", "akcay.edu.tr", "akcay", true, false},
	{"Akçay Üniversitesi Hastanesi", "Akçay Üniversitesi Hastanesi", "hastane.akcay.edu.tr", "akcay", true, false},
	{"Mavi Otel", "Mavi Otel Turizm A.Ş.", "maviotel.com.tr", "", true, false},
	{"Deniz Market", "Deniz Market Mağazacılık Ticaret A.Ş.", "denizmarket.com.tr", "", true, false},
	{"Çınar Koleji", "Çınar Koleji", "cinarkoleji.k12.tr", "", true, false},
	{"Doruk Yazılım", "Doruk Yazılım Ltd. Şti.", "doruk.com.tr", "", true, false},
	{"Anka Tekstil", "Anka Tekstil San. ve Tic. A.Ş.", "ankatekstil.com", "", true, false},
	{"Poyraz Enerji", "Poyraz Enerji A.Ş.", "poyraz.com.tr", "", true, false},
	{"Kuzey Kargo", "Kuzey Kargo A.Ş.", "kuzeykargo.com.tr", "", true, false},
	{"Pınar İK Danışmanlık", "Pınar İK Danışmanlık Ltd. Şti.", "pinarik.com.tr", "", true, true},
}

// Turkish, English, and how an employer may call the same job in its mails.
type r40BWork [4]string

var r40BFields = [][]r40BWork{
	{{"Hemşire", "Nurse", "Klinik Hemşiresi", "Registered Nurse"}, {"Yoğun Bakım Hemşiresi", "Intensive Care Nurse", "Hemşire", "Nurse"}, {"Ameliyathane Hemşiresi", "Theatre Nurse", "Hemşire", "Nurse"}, {"Sorumlu Hemşire", "Nurse Manager", "Servis Sorumlu Hemşiresi", "Ward Nurse Manager"}, {"Hasta Bakıcı", "Healthcare Assistant", "Hasta Bakım Personeli", "Care Assistant"}},
	{{"Aşçı", "Cook", "Sıcak Aşçısı", "Line Cook"}, {"Aşçı Yardımcısı", "Assistant Cook", "Mutfak Personeli", "Kitchen Staff"}, {"Garson", "Waiter", "Servis Personeli", "Waiting Staff"}, {"Barista", "Barista", "Barista", "Barista"}, {"Mutfak Şefi", "Head Chef", "Aşçıbaşı", "Kitchen Manager"}},
	{{"Muhasebe Uzmanı", "Accountant", "Genel Muhasebe Uzmanı", "Staff Accountant"}, {"Muhasebe Elemanı", "Accounting Clerk", "Ön Muhasebe Elemanı", "Accounts Clerk"}, {"Kıdemli Muhasebe Uzmanı", "Senior Accountant", "Muhasebe Uzmanı", "Accountant"}, {"Finans Analisti", "Financial Analyst", "Finansal Analist", "Finance Analyst"}, {"Bordro Uzmanı", "Payroll Specialist", "Bordro ve Özlük Uzmanı", "Payroll Officer"}},
	{{"Satış Danışmanı", "Sales Advisor", "Mağaza Satış Danışmanı", "Retail Sales Advisor"}, {"Kasiyer", "Cashier", "Kasa Görevlisi", "Checkout Assistant"}, {"Mağaza Müdürü", "Store Manager", "Mağaza Yöneticisi", "Shop Manager"}, {"Mağaza Müdür Yardımcısı", "Assistant Store Manager", "Müdür Yardımcısı", "Assistant Manager"}, {"Müşteri Temsilcisi", "Customer Service Representative", "Müşteri Hizmetleri Temsilcisi", "Customer Advisor"}},
	{{"Yazılım Mühendisi", "Software Engineer", "Yazılım Geliştirme Mühendisi", "Software Development Engineer"}, {"Kıdemli Yazılım Mühendisi", "Senior Software Engineer", "Yazılım Mühendisi", "Software Engineer"}, {"Backend Geliştirici", "Backend Developer", "Backend Yazılım Geliştirici", "Backend Engineer"}, {"Veri Analisti", "Data Analyst", "Veri Analitiği Uzmanı", "Product Data Analyst"}, {"Yazılım Stajyeri", "Software Engineering Intern", "Stajyer", "Intern"}},
	{{"Depo Elemanı", "Warehouse Operative", "Depo Personeli", "Warehouse Worker"}, {"Depo Sorumlusu", "Warehouse Supervisor", "Depo Vardiya Sorumlusu", "Warehouse Shift Supervisor"}, {"Şoför", "Driver", "Dağıtım Şoförü", "Delivery Driver"}, {"Forklift Operatörü", "Forklift Operator", "Forklift Operatörü", "Forklift Driver"}, {"Lojistik Uzmanı", "Logistics Specialist", "Lojistik Operasyon Uzmanı", "Logistics Coordinator"}},
	{{"Öğretmen", "Teacher", "Sınıf Öğretmeni", "Class Teacher"}, {"İngilizce Öğretmeni", "English Teacher", "Öğretmen", "Teacher"}, {"Matematik Öğretmeni", "Maths Teacher", "Öğretmen", "Teacher"}, {"Öğretmen Yardımcısı", "Teaching Assistant", "Yardımcı Öğretmen", "Classroom Assistant"}},
	{{"İnsan Kaynakları Uzmanı", "HR Specialist", "İK Uzmanı", "HR Officer"}, {"İşe Alım Uzmanı", "Recruiter", "Yetenek Kazanım Uzmanı", "Talent Acquisition Specialist"}, {"İnsan Kaynakları Müdürü", "HR Manager", "İK Müdürü", "Head of HR"}, {"Ofis Asistanı", "Office Assistant", "İdari Asistan", "Administrative Assistant"}},
	{{"Elektrikçi", "Electrician", "Bakım Elektrikçisi", "Maintenance Electrician"}, {"Elektrik Teknisyeni", "Electrical Technician", "Teknisyen", "Technician"}, {"Bakım Teknisyeni", "Maintenance Technician", "Teknisyen", "Technician"}, {"Kaynakçı", "Welder", "Gazaltı Kaynakçısı", "MIG Welder"}},
}

var r40BEnds = [2][]string{
	{" - Kadıköy", " - Ankara", " (İzmir)", " (Yarı Zamanlı)", " - Tam Zamanlı", " (Uzaktan)", " / Bursa", " - 48213"},
	{" - Leeds", " (York)", ", Kent", " (Part Time)", " - Full Time", " (Remote)", " (m/f/d)", " - REF4821"},
}

// Bodies with a title, bodies without, by kind and language. T title, C employer.
var r40BBodies = map[string][2][2][]string{
	"received": {
		{{"{C} firmasına yaptığınız {T} pozisyonu için başvurunuz alınmıştır. Teşekkür ederiz.", "{T} pozisyonu için başvurunuz bize ulaştı. Başvurunuzu inceleyip size dönüş yapacağız.", "Sayın aday,\n\n{C} bünyesindeki {T} ilanımıza yaptığınız başvuru için teşekkür ederiz. Başvurunuz alınmıştır."},
			{"{C} firmasına yaptığınız başvurunuz alınmıştır. Teşekkür ederiz.", "Başvurunuz bize ulaştı. Başvurunuzu inceleyip size dönüş yapacağız."}},
		{{"Thank you for applying for the {T} position at {C}. We have received your application and will review it.", "Thank you for your application to {C}. We have received your application for {T} and will be in touch.", "Hi Dan,\n\nThanks for applying to {C}! We received your application for the {T} role and our team is reviewing it."},
			{"Thank you for applying to {C}. We have received your application and will review it.", "We have received your application and will be in touch soon."}},
	},
	"interview": {
		{{"{C} firmasına {T} pozisyonu için yaptığınız başvuru değerlendirildi. Sizi mülakata davet etmek istiyoruz.", "{T} pozisyonu için sizi mülakata davet etmek istiyoruz. Uygun olduğunuz saatleri iletir misiniz?"},
			{"Başvurunuzla ilgili olarak sizi mülakata davet etmek istiyoruz. Uygun olduğunuz saatleri iletir misiniz?"}},
		{{"Thank you for applying for the {T} position at {C}. We would like to invite you to an interview next week.", "We would like to invite you to an interview for the {T} role. Please let us know when you are free."},
			{"Thank you for your application to {C}. We would like to invite you to an interview next week.", "We would like to invite you to an interview. Please let us know when you are free."}},
	},
	"rejected": {
		{{"{C} firmasına {T} pozisyonu için yaptığınız başvurunuz olumsuz değerlendirilmiştir.", "{T} pozisyonu için yaptığınız başvuruyu inceledik. Maalesef başvurunuz olumsuz değerlendirilmiştir.", "{C} olarak {T} ilanımıza gösterdiğiniz ilgi için teşekkür ederiz. Maalesef başvurunuz olumsuz değerlendirilmiştir."},
			{"{C} firmasına yaptığınız başvurunuz olumsuz değerlendirilmiştir.", "Gösterdiğiniz ilgi için teşekkür ederiz. Maalesef başvurunuz olumsuz değerlendirilmiştir."}},
		{{"Thank you for applying for the {T} position at {C}. Unfortunately, we will not be moving forward with your application.", "Thank you for your interest in the {T} role. Unfortunately, we will not be moving forward with your application.", "Thank you for your interest in {C}. After careful review of your application for {T}, we have decided to move forward with other candidates."},
			{"Thank you for your interest in {C}. Unfortunately, we will not be moving forward with your application.", "Thank you for your application. Unfortunately, we have decided to move forward with other candidates."}},
	},
	"offer": {
		{{"{C} firmasında {T} pozisyonu için size iş teklifi yapmaktan mutluluk duyuyoruz."}, {"Size iş teklifi yapmaktan mutluluk duyuyoruz."}},
		{{"Thank you for your time in the interviews for the {T} position at {C}. We are pleased to offer you the job."}, {"We are pleased to offer you the job at {C}."}},
	},
}

var r40BSigns = [2][]string{
	{"Saygılarımızla,\n{C} İnsan Kaynakları", "Saygılarımla,\nDeniz Örnek\nİnsan Kaynakları Müdürü\n{C}", "İyi günler,\nDeniz Örnek\nİşe Alım Uzmanı"},
	{"Kind regards,\n{C} Recruiting Team", "Kind regards\nDana Reed\nHR Manager\n{C}", "Best regards,\nDana Reed\nRecruiter"},
}

type r40BApp struct {
	id       int64 // 0: the app does not know the job
	emp      *r40BEmployer
	field    int
	work     int
	lang     int // of the posting
	end      string
	stored   string // the employer as the board writes it
	entered  bool
	since    time.Time
	platform string
}

func (a *r40BApp) title() string { return r40BFields[a.field][a.work][a.lang] + a.end }

type r40BMail struct {
	id, kind, note string
	app            *r40BApp
	form           string // of the title: full, base, none, other name, translated
	says           string // the title in the mail
	raw            []byte
	at             time.Time
}

func r40BPick[T any](r *rand.Rand, s []T) T { return s[r.Intn(len(s))] }

func r40BEnter(t *testing.T, st *store.Store, r *rand.Rand, n int, a *r40BApp, state model.UserState) {
	t.Helper()
	ctx := context.Background()
	j := model.Job{Title: a.title(), Company: a.stored, CanonicalKey: fmt.Sprintf("r40b|%d", n), SourceID: strconv.Itoa(n)}
	host := "https://www." + a.emp.domain
	manual := "manual-" + store.EmployerSlug(a.stored)
	switch {
	case a.platform == "linkedin.com":
		j.Source, j.CompanySlug, host = "email:linkedin", "email-"+strings.ReplaceAll(a.stored, " ", "-"), "https://www.linkedin.com"
	case a.platform == "secretcv.com":
		j.Source, j.CompanySlug, host = model.ATSSecretCV, "secretcv", "https://www.secretcv.com"
	case a.platform != "":
		j.Source, j.CompanySlug, host = model.ATSManual, manual, "https://www."+a.platform
	case r.Intn(2) == 0:
		j.Source, j.CompanySlug = model.ATSManual, manual
	default:
		j.Source, j.CompanySlug, host = model.ATSGreenhouse, store.EmployerSlug(a.stored), "https://boards.greenhouse.io/x"
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: j.CompanySlug, Name: a.stored, ATS: j.Source, Board: j.CompanySlug, Website: "https://www." + a.emp.domain}}); err != nil {
			t.Fatal(err)
		}
	}
	j.URL = fmt.Sprintf("%s/job/%d", host, n)
	j.Postings = []model.Posting{{Source: j.Source, SourceID: j.SourceID, URL: j.URL}}
	ids, _, err := st.UpsertJobs(ctx, "2026-01-01T00:00:00Z", []model.Job{j})
	if err != nil {
		t.Fatal(err)
	}
	a.id = ids[0]
	if state == model.StateNew {
		return
	}
	if err := st.SetUserState(ctx, a.id, state); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE job_state_history SET at = ? WHERE job_id = ?`, model.FormatTime(a.since), a.id); err != nil {
		t.Fatal(err)
	}
}

func r40BWrite(r *rand.Rand, id, kind string, a *r40BApp, at time.Time) r40BMail {
	m := r40BMail{id: id, kind: kind, app: a, at: at, form: "full", says: a.title()}
	lang := a.lang
	w := r40BFields[a.field][a.work]
	switch x := r.Intn(100); {
	case x < 20:
		m.form, m.says = "none", ""
	case x < 40 && a.end != "":
		m.form, m.says = "base", w[lang]
	case x >= 92 && x < 95:
		m.form, m.says = "other name", w[2+lang]
	case x >= 95:
		m.form, m.says, lang = "translated", w[1-lang], 1-lang
	}
	company := a.emp.brand
	if r.Intn(4) == 0 {
		company = a.emp.legal
	}
	k := 0
	if m.form == "none" {
		k = 1
	}
	fill := strings.NewReplacer("{T}", m.says, "{C}", company)
	body := r40BPick(r, r40BBodies[kind][lang][k])
	from, name := "hr@"+a.emp.domain, a.emp.brand+r40BPick(r, []string{" HR", "", " Careers", " İnsan Kaynakları"})
	switch x := r.Intn(100); {
	case a.platform != "" && x < 40:
		from, name = "no-reply@"+a.platform, map[string]string{"linkedin.com": "LinkedIn", "secretcv.com": "SecretCV", "eleman.net": "Eleman.net"}[a.platform]
		if !strings.Contains(body, "{C}") { // a platform says for whom it writes
			body = []string{"{C} firmasına yaptığınız başvuru hakkında.\n\n", "About your application at {C}.\n\n"}[lang] + body
		}
	case x < 65:
		from = r40BPick(r, []string{"no-reply@us.greenhouse-mail.io", "notifications@bamboohr.com", "no-reply@hire.lever.co"})
	case x < 75:
		name = []string{"Deniz Örnek", "Dana Reed"}[lang]
	}
	body = fill.Replace(body)
	if r.Intn(10) < 6 {
		body += "\n\n" + fill.Replace(r40BPick(r, r40BSigns[lang]))
	}
	subject := [][]string{{"Başvurunuz hakkında", company + " başvurunuz", "Başvurunuz"}, {"Your application", "Your application to " + company, "Thank you for applying"}}[lang][r.Intn(3)]
	if m.says != "" && r.Intn(3) == 0 {
		subject = []string{"Başvurunuz hakkında - " + m.says, "Your application for " + m.says}[lang]
	}
	if r.Intn(8) == 0 {
		subject = "Re: " + subject
		body += "\n\nOn Mon, 5 Jan 2026 at 10:00, me <me@example.org> wrote:\n> I would like to apply for the job at Initech.\n"
	}
	m.note = name + " <" + from + "> | " + subject + " | " + strings.ReplaceAll(body, "\n", " ")
	m.raw = r37BRaw(from, name, id, subject, body, at)
	return m
}

// r40BHuman is what a careful person could tell: the application, "none" (it is
// not in the list) or "unclear". open: the ids that wait for an answer.
func r40BHuman(m r40BMail, list []*r40BApp, open map[int64]bool) (*r40BApp, string) {
	var same, kin []*r40BApp
	for _, a := range list {
		fits := a.field == m.app.field && a.work == m.app.work && (m.form != "full" || a.end == "" || m.app.end == "" || a.end == m.app.end)
		if m.form == "none" {
			fits = open[a.id]
		} else if m.form == "other name" && !fits { // the mail may call that one so as well
			w := r40BFields[a.field][a.work]
			fits = a.field == m.app.field && (w[0] == m.says || w[1] == m.says)
		}
		switch {
		case !fits:
		case a.emp == m.app.emp:
			same = append(same, a)
		case a.emp.family != "" && a.emp.family == m.app.emp.family:
			kin = append(kin, a)
		}
	}
	if len(same) > 1 && m.form == "full" {
		if exact := slices.DeleteFunc(slices.Clone(same), func(a *r40BApp) bool { return a.title() != m.says }); len(exact) == 1 {
			same = exact
		}
	}
	switch {
	case len(same) == 1:
		return same[0], "one"
	case len(same)+len(kin) > 0:
		return nil, "unclear"
	}
	return nil, "none"
}

// r40BRun returns counts by "human / app" and by kind of error.
func r40BRun(t *testing.T, runs int, show func(string, ...any)) (table, kinds map[string]int) {
	table, kinds = map[string]int{}, map[string]int{}
	for seed := 1; seed <= runs; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		s, st, _ := newEmailService(t)
		base := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
		var apps []*r40BApp
		field, tr := r.Intn(len(r40BFields)), r.Intn(2) == 0
		for range 5 + r.Intn(36) {
			a := &r40BApp{field: field, entered: r.Intn(100) < 88, since: base.Add(time.Duration(r.Intn(90*24)) * time.Hour)}
			if r.Intn(8) == 0 {
				a.field = r.Intn(len(r40BFields))
			}
			a.work = r.Intn(len(r40BFields[a.field]))
			for a.emp == nil || a.emp.tr != tr {
				a.emp = &r40BEmployers[r.Intn(len(r40BEmployers))]
			}
			if !tr || r.Intn(8) == 0 {
				a.lang = 1
			}
			if r.Intn(3) == 0 {
				a.end = r40BPick(r, r40BEnds[a.lang])
			}
			a.stored = a.emp.brand
			if r.Intn(4) == 0 {
				a.stored = a.emp.legal
			}
			if r.Intn(2) == 0 {
				a.platform = map[bool][]string{true: {"secretcv.com", "eleman.net", "linkedin.com"}, false: {"linkedin.com"}}[tr][r.Intn(map[bool]int{true: 3, false: 1}[tr])]
			}
			apps = append(apps, a)
		}
		// One posting is applied to once.
		seen := map[string]bool{}
		apps = slices.DeleteFunc(apps, func(a *r40BApp) bool {
			k := a.emp.brand + "|" + a.title()
			defer func() { seen[k] = true }()
			return seen[k]
		})
		type event struct {
			at    time.Time
			enter *r40BApp
			close *r40BApp
			mail  *r40BMail
		}
		var events []event
		n := 0
		send := func(a *r40BApp, kind string, at time.Time) {
			n++
			m := r40BWrite(r, strconv.Itoa(n), kind, a, at)
			events = append(events, event{at: at, mail: &m})
		}
		for _, a := range apps {
			events = append(events, event{at: a.since, enter: a})
			if r.Intn(10) < 7 {
				send(a, "received", a.since.Add(time.Hour))
			}
			at := a.since.Add(time.Duration(48+r.Intn(40*24)) * time.Hour)
			switch x := r.Intn(100); {
			case x < 40:
				send(a, "rejected", at)
			case x < 55:
				send(a, "interview", at)
				if y := r.Intn(4); y > 0 {
					send(a, []string{"", "offer", "rejected", "rejected"}[y], at.Add(10*24*time.Hour))
				}
			case x < 62: // no answer: closed by hand
				events = append(events, event{at: at.Add(20 * 24 * time.Hour), close: a})
			}
		}
		sort.SliceStable(events, func(i, j int) bool { return events[i].at.Before(events[j].at) })
		var list []*r40BApp
		for i, e := range events {
			switch {
			case e.enter != nil:
				if e.enter.entered {
					r40BEnter(t, st, r, i, e.enter, model.StateApplied)
					list = append(list, e.enter)
				} else if r.Intn(2) == 0 {
					r40BEnter(t, st, r, i, e.enter, model.StateNew) // in the inbox, never marked
				}
				continue
			case e.close != nil:
				if e.close.entered && emailimport.OpenTarget(model.ResponseTarget{State: string(r35CState(t, st, e.close.id))}) {
					if err := st.SetUserState(context.Background(), e.close.id, model.StateRejected); err != nil {
						t.Fatal(err)
					}
				}
				continue
			}
			m := *e.mail
			open := map[int64]bool{}
			for _, a := range list {
				open[a.id] = emailimport.OpenTarget(model.ResponseTarget{State: string(r35CState(t, st, a.id))})
			}
			human, verdict := r40BHuman(m, list, open)
			r35CScan(t, s, m.raw)
			var job int64
			var kind, from, to string
			if err := st.DB().QueryRow(`SELECT job_id, kind, applied_state, new_state FROM email_responses WHERE message_id = ?`, m.id+"@mail.example").Scan(&job, &kind, &from, &to); err != nil {
				kinds["lost"]++
				show("seed %d: nothing recorded: %s", seed, m.note)
				continue
			}
			if kind != m.kind {
				kinds["read as another kind"]++
				show("seed %d: %s read as %s: %s", seed, m.kind, kind, m.note)
			}
			got := "wrong"
			switch {
			case job == 0:
				got = "unassigned"
			case job == m.app.id && m.app.entered:
				got = "right"
			case human != nil && human.id == job:
				got = "wrong, as a person would"
			}
			if verdict == "one" && human != m.app {
				verdict = "misled"
			}
			table[verdict+" / "+got]++
			table["all / "+got]++
			if from != to && got[0] == 'w' {
				table["all / wrong and moved"]++
			}
			if got != "wrong" && !(got == "unassigned" && verdict == "one") {
				continue
			}
			var other *r40BApp
			for _, a := range list {
				if a.id == job {
					other = a
				}
			}
			why := got + " | person: " + verdict + " | title " + m.form
			if got == "wrong" {
				switch {
				case other.emp != m.app.emp:
					why += " | another employer"
				case m.form == "none":
					why += " | same employer"
				case other.work == m.app.work && other.field == m.app.field:
					why += " | same work, other end"
				case other.field == m.app.field:
					why += " | other work, same field"
				default:
					why += " | other field"
				}
				if !m.app.entered {
					why += " | never entered"
				}
			}
			kinds[why]++
			show("%s: seed %d: %s / %s: %s", why, seed, m.app.stored, m.app.title(), m.note)
			if other != nil {
				show("    recorded for %s / %s (%s->%s)", other.stored, other.title(), from, to)
			}
		}
	}
	return table, kinds
}

func r40BPrint(m map[string]int) string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%7d  %s\n", m[k], k)
	}
	return b.String()
}

func TestBughuntR40BModel(t *testing.T) {
	runs := 20
	show := func(string, ...any) {}
	if v, err := strconv.Atoi(os.Getenv("R40B_RUNS")); err == nil {
		runs = v // more seeds by hand
	}
	if p := os.Getenv("R40B_OUT"); p != "" {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		show = func(s string, a ...any) { fmt.Fprintf(f, s+"\n", a...) }
	}
	table, kinds := r40BRun(t, runs, show)
	t.Logf("\n%s\n%s", r40BPrint(table), r40BPrint(kinds))
	if n := table["one / wrong"]; n*100 > table["one / right"] {
		t.Errorf("%d mails that a person can place went to the wrong job, %d to the right one", n, table["one / right"])
	}
	// EM-142 regression locks (default 20 seeds; measured after the matching
	// fix: none/unclear wrong 6, wrong and moved 5). A mail that names no job
	// of the list, or fits two, must not move an application.
	if n := table["none / wrong"] + table["unclear / wrong"]; n > 8 {
		t.Errorf("%d mails that name no listed job or fit two went to a wrong job (lock: 8)", n)
	}
	if n := table["all / wrong and moved"]; n > 7 {
		t.Errorf("%d wrong assignments changed an application state (lock: 7)", n)
	}
}

// The mail names a job word for word, kept under the longer name of the employer.
func TestBughuntR40BLongerEmployerName(t *testing.T) {
	const long = "Acme Tekstil San. ve Tic. A.Ş."
	r38ARun(t, []r38ACase{
		{"title with a place", "Başvurunuz", "Öğretmen - Ankara pozisyonu için yaptığınız başvuruyu inceledik. Maalesef başvurunuz olumsuz değerlendirilmiştir.",
			[][3]string{{"Acme", "Öğretmen", "applied"}, {long, "Öğretmen - Ankara", "applied"}}, []string{"applied", "rejected"}},
		{"other work", "Başvurunuz", "Acme olarak Hemşire ilanımıza gösterdiğiniz ilgi için teşekkür ederiz. Maalesef başvurunuz olumsuz değerlendirilmiştir.",
			[][3]string{{"Acme", "Finans Analisti", "applied"}, {long, "Hemşire", "applied"}}, []string{"applied", "rejected"}},
		{"title begins like the other", "Your application", r38AApplied("Nurse Manager", "Acme"),
			[][3]string{{"Acme", "Nurse", "applied"}, {long, "Nurse Manager", "applied"}}, []string{"applied", "rejected"}},
		// The employer the mail names goes first, and a namesake is another one.
		{"same title at both", "Başvurunuz", "Acme olarak Hemşire ilanımıza gösterdiğiniz ilgi için teşekkür ederiz. Maalesef başvurunuz olumsuz değerlendirilmiştir.",
			[][3]string{{"Acme", "Hemşire", "applied"}, {long, "Hemşire", "applied"}}, []string{"rejected", "applied"}},
		{"no title", "Your application", r38ANo,
			[][3]string{{"Acme", "Nurse", "applied"}, {long, "Cook", "applied"}}, []string{"rejected", "applied"}},
	})
}
