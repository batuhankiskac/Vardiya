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
	"github.com/batuhankiskac/vardiya/internal/roles"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The model: a person's applications and the mails about them. The generator
// knows which application a mail is about, so a mail recorded for another one is
// a wrong match, whatever the wording.
type r37BEmployer struct {
	name, domain string
	tr           bool
}

var r37BEmployers = []r37BEmployer{
	{"Globex", "globex.com", false},
	{"Globex Medical", "globexmedical.com", false},
	{"Globex Logistics Ltd", "globex-logistics.co.uk", false},
	{"Initech", "initech.com", false},
	{"Hooli", "hooli.com", false},
	{"Hooli Foods", "hooli.com", false}, // a subsidiary on the domain of the parent
	{"Northwind Traders", "northwind.com", false},
	{"Leeds City Council", "leeds.gov.uk", false},
	{"Leeds Teaching Hospitals", "leedsth.nhs.uk", false},
	{"Yıldız Holding", "yildiz.com.tr", true},
	{"Yıldız Lojistik", "yildizlojistik.com.tr", true},
	{"Akçay Belediyesi", "akcay.bel.tr", true},
	{"Akçay Üniversitesi", "akcay.edu.tr", true},
	{"Akçay Üniversitesi Hastanesi", "hastane.akcay.edu.tr", true},
	{"Mavi Otel", "maviotel.com.tr", true},
	{"Deniz Market A.Ş.", "denizmarket.com.tr", true},
}

var (
	r37BTitlesEN = []string{"Nurse", "Nurse Manager", "Cook", "Kitchen Assistant", "Warehouse Operative", "Accountant", "Senior Accountant", "Teacher", "Electrician", "Data Analyst"}
	r37BTitlesTR = []string{"Hemşire", "Aşçı", "Garson", "Muhasebe Uzmanı", "Kasiyer", "Öğretmen", "Şoför", "Veri Analisti", "Elektrikçi", "Depo Sorumlusu"}
)

type r37BApp struct {
	id       int64
	emp      r37BEmployer
	title    string
	entered  bool
	platform string // "" or the platform the job came from
	state    model.UserState
	since    time.Time
}

type r37BMail struct {
	id, kind string
	app      *r37BApp // nil: about nothing of the person
	raw      []byte
	at       time.Time
	note     string
}

var r37BText = map[string][2]string{
	"received":  {"Thank you for applying for the %[1]s position at %[2]s. We have received your application and will review it.", "%[2]s firmasına yaptığınız %[1]s pozisyonu için başvurunuz alınmıştır. Teşekkür ederiz."},
	"interview": {"Thank you for applying for the %[1]s position at %[2]s. We would like to invite you to an interview next week.", "%[2]s firmasına %[1]s pozisyonu için yaptığınız başvuru değerlendirildi. Sizi mülakata davet etmek istiyoruz."},
	"rejected":  {"Thank you for applying for the %[1]s position at %[2]s. Unfortunately, we will not be moving forward with your application.", "%[2]s firmasına %[1]s pozisyonu için yaptığınız başvurunuz olumsuz değerlendirilmiştir."},
	"offer":     {"Thank you for your time in the interviews for the %[1]s position at %[2]s. We are pleased to offer you the job.", "%[2]s firmasında %[1]s pozisyonu için size iş teklifi yapmaktan mutluluk duyuyoruz."},
}

func r37BRaw(from, name, id, subject, body string, at time.Time) []byte {
	return fmt.Appendf(nil, "From: \"%s\" <%s>\nTo: me@example.org\nSubject: %s\nMessage-ID: <%s@mail.example>\nDate: %s\nContent-Type: text/plain; charset=utf-8\n\n%s\n",
		name, from, subject, id, at.Format(time.RFC1123Z), body)
}

func r37BJob(t *testing.T, st *store.Store, r *rand.Rand, n int, a *r37BApp) {
	t.Helper()
	ctx := context.Background()
	host := "https://careers." + a.emp.domain
	j := model.Job{Title: a.title, Company: a.emp.name, CanonicalKey: fmt.Sprintf("r37b|%d", n), SourceID: strconv.Itoa(n), City: "Leeds"}
	switch r.Intn(5) {
	case 0: // link added by hand
		j.Source, j.CompanySlug = model.ATSManual, "manual-"+store.EmployerSlug(a.emp.name)
	case 1:
		j.Source, j.CompanySlug, host, a.platform = model.ATSSecretCV, "secretcv", "https://www.secretcv.com", "secretcv.com"
	case 2:
		j.Source, j.CompanySlug, host, a.platform = "email:linkedin", "email-"+strings.ReplaceAll(a.emp.name, " ", "-"), "https://www.linkedin.com", "linkedin.com"
	case 3:
		j.Source, j.CompanySlug, host, a.platform = model.ATSManual, "manual-"+store.EmployerSlug(a.emp.name), "https://www.eleman.net", "eleman.net"
	default:
		j.Source, j.CompanySlug, host = model.ATSGreenhouse, store.EmployerSlug(a.emp.name), "https://boards.greenhouse.io/x"
		if err := st.SyncCompanies(ctx, []model.Company{{Slug: j.CompanySlug, Name: a.emp.name, ATS: j.Source, Board: j.CompanySlug, Website: "https://www." + a.emp.domain}}); err != nil {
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
	if err := st.SetUserState(ctx, a.id, model.StateApplied); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE job_state_history SET at = ? WHERE job_id = ?`, model.FormatTime(a.since), a.id); err != nil {
		t.Fatal(err)
	}
}

func r37BMailFor(r *rand.Rand, n int, a *r37BApp, kind string) r37BMail {
	at := a.since.Add(time.Duration(24+r.Intn(24*60)) * time.Hour)
	m := r37BMail{id: strconv.Itoa(n), kind: kind, app: a, at: at}
	lang := 0
	if a.emp.tr {
		lang = 1
	}
	body := fmt.Sprintf(r37BText[kind][lang], a.title, a.emp.name)
	from, name := "hr@"+a.emp.domain, a.emp.name+" HR"
	switch r.Intn(6) {
	case 0:
		from, name = "no-reply@us.greenhouse-mail.io", a.emp.name
	case 1:
		from, name = "notifications@bamboohr.com", a.emp.name+" Recruiting"
	case 2:
		from, name = "bilgi@secretcv.com", "SecretCV"
	case 3:
		from, name = "jobs-noreply@linkedin.com", "LinkedIn"
	case 4:
		name = "Dana Reed" // a person of the employer
	}
	subject := []string{"Your application", "Başvurunuz hakkında"}[lang]
	switch r.Intn(4) {
	case 0:
		subject = "Re: " + subject
		body += "\n\nOn Mon, 5 Jan 2026 at 10:00, me <me@example.org> wrote:\n> I would like to apply for the job at Initech.\n"
	case 1:
		subject += " - " + a.title
	}
	m.note = from + " / " + name + " / " + subject + " / " + strings.ReplaceAll(body, "\n", " ")
	m.raw = r37BRaw(from, name, m.id, subject, body, at)
	return m
}

var r37BNoise = [][4]string{
	{"news@globex.com", "Globex", "Our spring newsletter", "New products and offers for you. Unsubscribe here."},
	{"jobalerts-noreply@linkedin.com", "LinkedIn", "New jobs for you", "Nurse\nGlobex\nLeeds\nhttps://www.linkedin.com/jobs/view/4000000001\n\nCook\nInitech\nYork\nhttps://www.linkedin.com/jobs/view/4000000002"},
	{"hr@initech.com", "Initech HR", "Reminder: your interview tomorrow", "This is a reminder of your interview tomorrow at 10:00."},
	{"survey@hooli.com", "Hooli", "How was your experience?", "Please take two minutes to answer our survey about the application process."},
	{"no-reply@globex.com", "Globex Careers", "Confirm your e-mail address", "Please confirm your e-mail address to activate your account."},
	{"friend@gmail.com", "Sam", "Dinner", "Are you free on Friday?"},
}

func TestBughuntR37BModel(t *testing.T) {
	runs := 40
	if v, err := strconv.Atoi(os.Getenv("R37B_RUNS")); err == nil {
		runs = v // more seeds by hand
	}
	stats := map[string]int{}
	for seed := 1; seed <= runs; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		s, st, _ := newEmailService(t)
		base := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
		var apps []*r37BApp
		used := map[string]bool{}
		for n := range 5 + r.Intn(36) {
			e := r37BEmployers[r.Intn(len(r37BEmployers))]
			titles := r37BTitlesEN
			if e.tr {
				titles = r37BTitlesTR
			}
			a := &r37BApp{emp: e, title: titles[r.Intn(len(titles))], entered: r.Intn(8) > 0, state: model.StateApplied, since: base.AddDate(0, 0, r.Intn(60))}
			if used[e.name+a.title] {
				continue
			}
			used[e.name+a.title] = true
			if a.entered {
				r37BJob(t, st, r, n, a)
			}
			apps = append(apps, a)
		}
		// Nothing tells a job that was never entered from one in the same field at
		// the same employer, or one of the same title at a namesake.
		apps = slices.DeleteFunc(apps, func(a *r37BApp) bool {
			return !a.entered && slices.ContainsFunc(apps, func(b *r37BApp) bool {
				wa, wb := strings.Fields(a.emp.name)[0], strings.Fields(b.emp.name)[0]
				return b.entered && wa == wb && roles.FromTitle(a.title, "") == roles.FromTitle(b.title, "")
			})
		})
		var mails []r37BMail
		for n := range 10 + r.Intn(60) {
			if r.Intn(5) == 0 {
				x := r37BNoise[r.Intn(len(r37BNoise))]
				at := base.AddDate(0, 0, r.Intn(90))
				mails = append(mails, r37BMail{id: strconv.Itoa(n), note: x[2], at: at, raw: r37BRaw(x[0], x[1], strconv.Itoa(n), x[2], x[3], at)})
				continue
			}
			m := r37BMailFor(r, n, apps[r.Intn(len(apps))], []string{"received", "interview", "rejected", "offer"}[r.Intn(4)])
			mails = append(mails, m)
		}
		if r.Intn(2) == 0 {
			sort.Slice(mails, func(i, j int) bool { return mails[i].at.Before(mails[j].at) })
		}
		byID := map[string]r37BMail{}
		for _, m := range mails {
			byID[m.id+"@mail.example"] = m
		}
		for len(mails) > 0 {
			k := min(len(mails), 1+r.Intn(8))
			var raws [][]byte
			for _, m := range mails[:k] {
				raws = append(raws, m.raw)
				if r.Intn(6) == 0 {
					raws = append(raws, m.raw)
				}
			}
			r35CScan(t, s, raws...)
			mails = mails[k:]
			// The user corrects a job by hand: what is decided stays decided.
			if a := apps[r.Intn(len(apps))]; a.entered && r.Intn(3) == 0 {
				a.state = []model.UserState{model.StateRejected, model.StateOffer, model.StateSaved, model.StateHidden}[r.Intn(4)]
				if err := st.SetUserState(context.Background(), a.id, a.state); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, a := range apps {
			if a.state != model.StateApplied && r35CState(t, st, a.id) != a.state {
				t.Errorf("seed %d: %s / %s was set to %s by hand and is %s", seed, a.emp.name, a.title, a.state, r35CState(t, st, a.id))
			}
		}
		log, err := s.ResponseLog(context.Background(), 200)
		if err != nil {
			t.Fatal(err)
		}
		logged := map[string]bool{}
		for _, l := range log {
			m := byID[l.MessageID]
			logged[l.MessageID] = true
			if m.app == nil {
				if l.JobID != 0 && l.FromState != l.ToState {
					t.Errorf("seed %d: noise %q moved a job", seed, m.note)
				}
				continue
			}
			if l.Kind != m.kind {
				t.Errorf("seed %d: %s read as %s: %s", seed, m.kind, l.Kind, m.note)
			}
			switch {
			case l.JobID == 0:
				stats["unmatched"]++
				if m.app.entered {
					t.Errorf("seed %d: no job found for %s", seed, m.note)
				}
			case l.JobID == m.app.id:
				stats["right"]++
			default:
				stats["wrong"]++
				var o r37BApp
				for _, a := range apps {
					if a.id == l.JobID {
						o = *a
					}
				}
				if stats["wrong"] < 40 {
					t.Errorf("seed %d: mail about %s / %s (entered %v) recorded for %s / %s (%s->%s): %s", seed, m.app.emp.name, m.app.title, m.app.entered, o.emp.name, o.title, l.FromState, l.ToState, m.note)
				}
			}
		}
		for id, m := range byID {
			if m.app != nil && !logged[id] {
				stats["lost"]++
				if stats["lost"] < 10 {
					t.Errorf("seed %d: nothing shown for %s", seed, m.note)
				}
			}
		}
	}
	t.Log(stats)
}

func r37BScan(t *testing.T, jobs [][3]string, user string, mails ...[]byte) (map[string]string, []model.EmailResponse) {
	t.Helper()
	ctx := context.Background()
	s, st, _ := newEmailService(t)
	ids := map[string]int64{}
	for i, j := range jobs {
		id := serviceJob(t, st, fmt.Sprintf("e%d", i), j[0], j[1], model.StateApplied)
		if err := st.SetUserState(ctx, id, model.UserState(j[2])); err != nil {
			t.Fatal(err)
		}
		ids[j[0]+"/"+j[1]] = id
	}
	s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		return emailimport.FetchResult{Messages: mails, State: emailimport.IMAPState{UIDValidity: 1, LastUID: 9}}, nil
	}
	if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.example.com", Username: user}, "pw", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckResponses(ctx); err != nil {
		t.Fatal(err)
	}
	log, err := s.ResponseLog(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for k, id := range ids {
		got[k] = string(r35CState(t, st, id))
	}
	return got, log
}

// Which of the person's jobs a mail is about: the closed ones, the namesakes and
// the title in a signature count too.
func TestBughuntR37BWhichJob(t *testing.T) {
	const no = "Unfortunately, we will not be moving forward with your application."
	for _, c := range []struct {
		name                      string
		jobs                      [][3]string
		from, sender, subject, by string
		job, want                 string // state of job after the mail
	}{
		{"thread about the closed job", [][3]string{{"Globex", "Nurse", "rejected"}, {"Globex", "Cook", "applied"}},
			"dana@globex.com", "Dana Reed", "Re: Nurse application", "Thank you for your message. " + no, "Globex/Cook", "applied"},
		{"longer title closed", [][3]string{{"Globex", "Nurse Manager", "rejected"}, {"Globex", "Nurse", "applied"}},
			"hr@globex.com", "Globex", "Your application", "Thank you for applying for the Nurse Manager position at Globex. " + no, "Globex/Nurse", "applied"},
		{"shorter title closed", [][3]string{{"Globex", "Nurse", "rejected"}, {"Globex", "Nurse Manager", "applied"}},
			"hr@globex.com", "Globex", "Your application", "Thank you for applying for the Nurse position at Globex. " + no, "Globex/Nurse Manager", "applied"},
		{"namesake closed", [][3]string{{"Globex Foods", "Cook", "rejected"}, {"Globex", "Nurse", "applied"}},
			"no-reply@us.greenhouse-mail.io", "Globex Foods", "Your application", "Thank you for your interest in Globex Foods. " + no, "Globex/Nurse", "applied"},
		{"namesake open", [][3]string{{"Globex Foods", "Cook", "applied"}, {"Globex", "Nurse", "applied"}},
			"no-reply@us.greenhouse-mail.io", "Globex Foods", "Your application", "Thank you for your interest in Globex Foods. " + no, "Globex Foods/Cook", "rejected"},
		{"job never entered", [][3]string{{"Globex", "Nurse", "applied"}},
			"hr@globex.com", "Globex", "Your application", "Thank you for applying for the Electrician position at Globex. " + no, "Globex/Nurse", "applied"},
		{"job never entered, Turkish", [][3]string{{"Mavi Otel", "Muhasebe Uzmanı", "applied"}},
			"ik@maviotel.com.tr", "Mavi Otel", "Başvurunuz hakkında", "Mavi Otel firmasına Garson pozisyonu için yaptığınız başvurunuz olumsuz değerlendirilmiştir.", "Mavi Otel/Muhasebe Uzmanı", "applied"},
		{"job called otherwise", [][3]string{{"Mavi Otel", "Aşçı", "applied"}},
			"hr@maviotel.com.tr", "Mavi Otel", "Your application", "Thank you for applying for the Cook position at Mavi Otel. " + no, "Mavi Otel/Aşçı", "rejected"},
		{"title of the writer, closed job", [][3]string{{"Globex", "HR Manager", "rejected"}, {"Globex", "Cook", "applied"}},
			"dana@globex.com", "Dana Reed", "Your application", "We would like to invite you to an interview.\n\nKind regards\nDana Reed\nHR Manager\nGlobex", "Globex/Cook", "interview"},
		{"title of the writer, two open", [][3]string{{"Globex", "HR Manager", "applied"}, {"Globex", "Cook", "applied"}},
			"dana@globex.com", "Dana Reed", "Your application", no + "\n\nKind regards\nDana Reed\nHR Manager\nGlobex", "Globex/HR Manager", "applied"},
		{"title in bold", [][3]string{{"Globex", "HR Manager", "applied"}, {"Globex", "Cook", "applied"}},
			"dana@globex.com", "Dana Reed", "Your application", "Thank you for your application for the\nHR Manager\nposition. " + no, "Globex/HR Manager", "rejected"},
		{"platform as the employer", [][3]string{{"Kariyer.net", "Garson", "applied"}},
			"bilgi@kariyer.net", "Kariyer.net", "Başvurunuz hakkında", "Mavi Otel firmasına yaptığınız başvurunuz olumsuz değerlendirilmiştir.", "Kariyer.net/Garson", "applied"},
		{"subject runs into the name", [][3]string{{"Akçay Hastanesi", "Garson", "applied"}, {"Akçay Belediyesi", "Garson", "applied"}},
			"ik@akcay.example", "Dana Reed", "Başvurunuz hakkında - Garson", "Akçay Hastanesi firmasına Garson pozisyonu için yaptığınız başvurunuz olumsuz değerlendirilmiştir.", "Akçay Belediyesi/Garson", "applied"},
	} {
		got, log := r37BScan(t, c.jobs, "me@example.org", r35CMail(c.from, c.sender, "1", c.subject, c.by))
		if got[c.job] != c.want {
			t.Errorf("%s: %s is %s, want %s", c.name, c.job, got[c.job], c.want)
		}
		if len(log) != 1 {
			t.Errorf("%s: %d mails shown", c.name, len(log))
		}
	}
	// The log names the job of a second mail, also when its state stays.
	_, log := r37BScan(t, [][3]string{{"Globex", "Nurse", "rejected"}}, "me@example.org", r35CMail("hr@globex.com", "Globex", "1", "Your application for Nurse", no))
	if len(log) != 1 || log[0].JobTitle != "Nurse" || log[0].ToState != "rejected" {
		t.Errorf("log: %+v", log)
	}
}

// A folder with all mails also holds what the person wrote; a forward to oneself
// is still news.
func TestBughuntR37BOwnMail(t *testing.T) {
	jobs := [][3]string{{"Mavi Otel", "Garson", "applied"}}
	for _, c := range []struct{ from, subject, text, want string }{
		{"Me@example.org", "Garson başvurusu", "Merhaba,\n\nMavi Otel firmasındaki garson pozisyonuna başvurmak istiyorum. Mülakat davetinizi bekliyorum.", "applied"},
		{"me@example.org", "Re: Offer", "Dear Dana,\n\nThank you for offering me the Garson position at Mavi Otel. I am pleased to accept the offer.", "applied"},
		{"me@example.org", "Fwd: Mülakat", "Mavi Otel firmasındaki garson pozisyonu için sizi mülakata davet etmek istiyoruz.", "interview"},
		{"ik@maviotel.com.tr", "Mülakat", "Garson pozisyonu için sizi mülakata davet etmek istiyoruz.", "interview"},
	} {
		if got, _ := r37BScan(t, jobs, "me@example.org", r35CMail(c.from, "Me", "1", c.subject, c.text)); got["Mavi Otel/Garson"] != c.want {
			t.Errorf("%s %s: %s, want %s", c.from, c.subject, got["Mavi Otel/Garson"], c.want)
		}
	}
}

// The link of a portal does not say who the employer is.
func TestBughuntR37BPortalLink(t *testing.T) {
	for _, c := range []struct{ link, from string }{
		{"https://apps.trac.jobs/job-advert/1", "noreply@trac.jobs"},
		{"https://kariyerkapisi.gov.tr/isealim/1", "bilgi@kariyerkapisi.gov.tr"},
	} {
		s, st, _ := newEmailService(t)
		id := serviceJob(t, st, "kent", "Kent Hospital", "Nurse", model.StateApplied)
		if _, err := st.DB().Exec(`UPDATE jobs SET url = ? WHERE id = ?`, c.link, id); err != nil {
			t.Fatal(err)
		}
		mail := func(id, at string) []byte {
			return r35CMail(c.from, "Portal", id, "Your application", "Thank you for applying for the Nurse position at "+at+". Unfortunately, we will not be moving forward with your application.")
		}
		r35CScan(t, s, mail("1", "Leeds Hospital"))
		if got := r35CState(t, st, id); got != model.StateApplied {
			t.Errorf("%s: a mail about another employer made the job %s", c.link, got)
		}
		r35CScan(t, s, mail("2", "Kent Hospital"))
		if got := r35CState(t, st, id); got != model.StateRejected {
			t.Errorf("%s: the job is %s", c.link, got)
		}
	}
}

// Every posting of an alert becomes a job with its own link, employer and place;
// one the person applied to keeps its text, link and state.
func TestBughuntR37BAlertJobs(t *testing.T) {
	ctx := context.Background()
	for seed := range 30 {
		r := rand.New(rand.NewSource(int64(seed)))
		s, st, _ := newEmailService(t)
		type card struct{ url, title, company, place string }
		var cards []card
		places := []string{"Leeds, England", "York, England", "Ankara, Türkiye", "İstanbul, Türkiye"}
		at := time.Now().AddDate(0, 0, -2)
		var first card
		var id int64
		for m := range 4 {
			html := r.Intn(2) == 0
			var b strings.Builder
			for n := range 2 + r.Intn(5) {
				e := r37BEmployers[r.Intn(4)]
				c := card{fmt.Sprintf("https://www.linkedin.com/jobs/view/40000%d%02d", 10+m, n), r37BTitlesEN[r.Intn(3)], e.name, places[r.Intn(len(places))]}
				if r.Intn(2) == 0 {
					c.url = fmt.Sprintf("https://www.indeed.com/viewjob?jk=abcdef00%02d%02d", 10+m, n)
				}
				cards = append(cards, c)
				if html {
					fmt.Fprintf(&b, "<table><tr><td><a href=\"%s&amp;x=1\">%s</a></td></tr><tr><td>%s</td></tr><tr><td>%s</td></tr></table>\n",
						c.url+map[bool]string{true: "", false: "?a=1"}[strings.Contains(c.url, "?")], c.title, c.company, c.place)
				} else {
					fmt.Fprintf(&b, "%s\n%s\n%s\nView job: %s\n\n---------\n\n", c.title, c.company, c.place, c.url)
				}
			}
			kind := "plain"
			if html {
				kind = "html"
			}
			text := fmt.Sprintf("From: LinkedIn <jobalerts-noreply@linkedin.com>\nSubject: New jobs\nDate: %s\nContent-Type: text/%s; charset=utf-8\n\n%s", at.Format(time.RFC1123Z), kind, b.String())
			for range 1 + r.Intn(2) { // the same mail read twice
				pv, err := s.ParseText(ctx, text)
				if err != nil {
					t.Fatal(err)
				}
				if sum, err := s.AddCandidates(ctx, pv.Candidates); err != nil || sum.Failed > 0 {
					t.Fatalf("%+v %v", sum, err)
				}
			}
			if m == 0 {
				first = cards[0]
				if err := st.DB().QueryRow(`SELECT id FROM jobs WHERE url = ?`, first.url).Scan(&id); err != nil {
					t.Fatal(err)
				}
				if _, err := st.DB().Exec(`UPDATE jobs SET description_text = 'the full text' WHERE id = ?`, id); err != nil {
					t.Fatal(err)
				}
				if err := st.SetUserState(ctx, id, model.StateApplied); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, c := range cards {
			var title, company, place string
			if err := st.DB().QueryRow(`SELECT title, company, location_text FROM jobs WHERE url = ?`, c.url).Scan(&title, &company, &place); err != nil {
				t.Errorf("seed %d: no job for %+v: %v", seed, c, err)
			} else if title != c.title || company != c.company || place != c.place {
				t.Errorf("seed %d: %s | %s | %s for %+v", seed, title, company, place, c)
			}
		}
		if j, err := st.GetJob(ctx, id); err != nil || j.URL != first.url || j.DescriptionText != "the full text" || j.UserState != model.StateApplied {
			t.Errorf("seed %d: the job applied to became %s %q %s (%v)", seed, j.URL, j.DescriptionText, j.UserState, err)
		}
	}
}
