package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/webfetch"
)

func newEmailService(t *testing.T) (*EmailService, *store.Store, *llm.MemoryKeys) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	keys := &llm.MemoryKeys{}
	pipe := pipeline.New(st, llm.NewManager(llm.NewDeps(st), keys))
	// A nil-client fetcher must never be used: LinkedIn pages are not fetched.
	return NewEmailService(st, pipe, webfetch.New(nil), keys), st, keys
}

const linkedinAlert = "From: LinkedIn <jobalerts-noreply@linkedin.com>\nSubject: Alert\nDate: Mon, 14 Dec 2026 08:15:00 +0000\nContent-Type: text/plain\n\n" +
	"Data Intern\nInitech\nIzmir\nView job: https://www.linkedin.com/comm/jobs/view/3999999999/?trackingId=1\n"

func TestAddCandidatesLinkedInStoresEmailDataWithoutFetching(t *testing.T) {
	ctx := context.Background()
	s, st, _ := newEmailService(t)
	pv, err := s.ParseText(ctx, linkedinAlert)
	if err != nil || len(pv.Candidates) != 1 || pv.Candidates[0].Exists {
		t.Fatalf("preview: %+v %v", pv, err)
	}
	sum, err := s.AddCandidates(ctx, pv.Candidates)
	if err != nil || sum.Created != 1 || sum.Failed != 0 {
		t.Fatalf("add: %+v %v", sum, err)
	}
	j, err := st.GetJob(ctx, sum.Items[0].JobID)
	if err != nil {
		t.Fatal(err)
	}
	if j.Source != "email:linkedin" || j.Title != "Data Intern" || j.Company != "Initech" || j.URL != "https://www.linkedin.com/jobs/view/3999999999" {
		t.Errorf("job = %+v", j)
	}
	if !strings.Contains(j.DescriptionText, "Initech") || !strings.Contains(j.DescriptionText, "iş alarmı") {
		t.Errorf("description fallback missing: %q", j.DescriptionText)
	}
	if j.PostedAt != "2026-12-14T08:15:00Z" {
		t.Errorf("postedAt = %q", j.PostedAt)
	}
	// Second import: marked as existing and left alone.
	pv2, _ := s.ParseText(ctx, linkedinAlert)
	if !pv2.Candidates[0].Exists {
		t.Error("preview does not mark the existing job")
	}
	sum2, _ := s.AddCandidates(ctx, pv2.Candidates)
	if sum2.Created != 0 || sum2.Existing != 1 {
		t.Errorf("re-add: %+v", sum2)
	}
}

func TestAddCandidatesRejectsForeignLinks(t *testing.T) {
	s, st, _ := newEmailService(t)
	bad := emailimport.Candidate{URL: "https://evil.example/jobs/view/1234567890", Title: "x", Site: emailimport.SiteKariyerNet, FetchPage: true}
	sum, err := s.AddCandidates(context.Background(), []emailimport.Candidate{bad})
	if err != nil || sum.Failed != 1 || sum.Created != 0 {
		t.Fatalf("%+v %v", sum, err)
	}
	if l, _ := st.ListJobs(context.Background(), model.JobFilter{}, model.Page{}); l.Total != 0 {
		t.Error("a job was stored for a foreign link")
	}
}

func TestIMAPSettingsAndCheck(t *testing.T) {
	ctx := context.Background()
	s, _, keys := newEmailService(t)
	calls := 0
	s.fetchIMAP = func(_ context.Context, cfg emailimport.IMAPConfig, pw string, st emailimport.IMAPState) (emailimport.FetchResult, error) {
		calls++
		if pw != "app-pw" || cfg.Host != "imap.example.com" || cfg.Folder != "Alerts" {
			t.Errorf("fetch got cfg=%+v pw=%q", cfg, pw)
		}
		if calls == 2 && st.LastUID != 7 {
			t.Errorf("state not persisted: %+v", st)
		}
		return emailimport.FetchResult{Messages: [][]byte{[]byte(linkedinAlert)}, State: emailimport.IMAPState{UIDValidity: 1, LastUID: 7}}, nil
	}
	if _, err := s.CheckIMAP(ctx); err == nil {
		t.Fatal("check without settings must fail")
	}
	if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.example.com", Username: "me", Folder: "Alerts"}, "app-pw", false); err != nil {
		t.Fatal(err)
	}
	if pw, _ := keys.Get(keyIMAPPassword); pw != "app-pw" {
		t.Error("password not in the key store")
	}
	got, _ := s.GetIMAP(ctx)
	if !got.HasPassword || got.Config.Port != 993 || got.Config.Folder != "Alerts" {
		t.Errorf("settings = %+v", got)
	}
	for i := 0; i < 2; i++ {
		pv, err := s.CheckIMAP(ctx)
		if err != nil || pv.Messages != 1 || len(pv.Candidates) != 1 {
			t.Fatalf("check %d: %+v %v", i, pv, err)
		}
	}
	// Saving with an unchanged password keeps it; clearing removes it.
	if err := s.SaveIMAP(ctx, got.Config, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := keys.Get(keyIMAPPassword); err != nil {
		t.Error("blank password must keep the stored one")
	}
	if err := s.SaveIMAP(ctx, got.Config, "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckIMAP(ctx); err == nil {
		t.Error("check after clearing the password must fail")
	}
}

func responseFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "internal", "emailimport", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func serviceJob(t *testing.T, st *store.Store, slug, company, title string, state model.UserState) int64 {
	t.Helper()
	ctx := context.Background()
	src := model.ATSManual
	j := model.Job{
		CanonicalKey: slug + "|" + title + "|test",
		Source:       src,
		SourceID:     slug + "-" + title,
		URL:          "https://" + slug + ".example/" + strings.ReplaceAll(title, " ", "-"),
		Title:        title,
		Company:      company,
		CompanySlug:  slug,
		Postings:     []model.Posting{{Source: src, SourceID: slug + "-" + title, URL: "https://" + slug + ".example/" + strings.ReplaceAll(title, " ", "-")}},
	}
	if _, err := st.ApplyFetch(ctx, slug, "2026-01-01T00:00:00Z", []model.Job{j}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := st.DB().QueryRow(`SELECT id FROM jobs WHERE canonical_key = ?`, j.CanonicalKey).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if state != model.StateNew {
		if err := st.SetUserState(ctx, id, state); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

const ambiguousInterview = "From: Acme HR <hr@acme.com>\nSubject: Interview invitation\nContent-Type: text/plain\n\nWe invite you to an interview.\n"
const genericFriend = "From: Friend <friend@gmail.com>\nSubject: Selam\nContent-Type: text/plain\n\nYarın görüşelim mi?\n"

func TestCheckResponsesMatchesTransitionsDedupsAndLogs(t *testing.T) {
	ctx := context.Background()
	s, st, _ := newEmailService(t)
	acme := serviceJob(t, st, "acme-teknoloji", "Acme Teknoloji", "Yazılım Stajyeri", model.StateApplied)
	serviceJob(t, st, "acme-teknoloji", "Acme Teknoloji", "Veri Analisti", model.StateApplied)
	globex := serviceJob(t, st, "globex-yazilim", "Globex Yazılım", "Veri Bilimci", model.StateApplied)
	serviceJob(t, st, "initech", "Initech", "Data Analyst", model.StateSaved)

	msgs := [][]byte{
		responseFixture(t, "response_interview.eml"),
		responseFixture(t, "response_offer.eml"),
		responseFixture(t, "response_received.eml"),
		[]byte(ambiguousInterview),
		[]byte(genericFriend),
	}
	var lastState emailimport.IMAPState
	calls := 0
	s.fetchResponses = func(_ context.Context, cfg emailimport.IMAPConfig, pw string, state emailimport.IMAPState) (emailimport.FetchResult, error) {
		calls++
		if pw != "app-pw" || cfg.Host != "imap.example.com" {
			t.Errorf("fetch cfg=%+v pw=%q", cfg, pw)
		}
		if calls == 2 && state.LastUID != 12 {
			t.Errorf("response state not persisted: %+v", state)
		}
		lastState = emailimport.IMAPState{UIDValidity: 1, LastUID: 12}
		return emailimport.FetchResult{Messages: msgs, State: lastState}, nil
	}
	if _, err := s.CheckResponses(ctx); err == nil {
		t.Fatal("check without IMAP settings must fail")
	}
	if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.example.com", Username: "me"}, "app-pw", false); err != nil {
		t.Fatal(err)
	}
	sum, err := s.CheckResponses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := model.EmailResponseSummary{Scanned: 5, Detected: 4, Updated: 2, Unmatched: 2}
	if sum.Scanned != want.Scanned || sum.Detected != want.Detected || sum.Updated != want.Updated || sum.Unmatched != want.Unmatched || sum.Duplicates != 0 {
		t.Fatalf("summary = %+v, want %+v", sum, want)
	}
	if j, _ := st.GetJob(ctx, acme); j.UserState != model.StateInterview {
		t.Errorf("acme state = %q", j.UserState)
	}
	if j, _ := st.GetJob(ctx, globex); j.UserState != model.StateOffer {
		t.Errorf("globex state = %q", j.UserState)
	}
	// Saved jobs are never touched by responses.
	if l, _ := st.ListJobs(ctx, model.JobFilter{Companies: []string{"initech"}}, model.Page{}); len(l.Items) != 1 || l.Items[0].UserState != model.StateSaved {
		t.Errorf("initech = %+v", l.Items)
	}
	// History recorded for the applied -> interview transition.
	h, _ := st.StateHistory(ctx, acme)
	if len(h) != 2 || h[1].From != "applied" || h[1].To != "interview" {
		t.Errorf("acme history = %+v", h)
	}
	// Every detected message was logged; matched ones carry job title/company.
	log, err := s.ResponseLog(ctx, 20)
	if err != nil || len(log) != 4 {
		t.Fatalf("log = %+v err=%v", log, err)
	}
	byMsg := map[string]model.EmailResponse{}
	for _, r := range log {
		byMsg[r.MessageID] = r
		if r.MessageID == "" || r.ReceivedAt == "" || r.Excerpt == "" {
			t.Errorf("incomplete log row: %+v", r)
		}
	}
	if r := byMsg["resp-interview-1@acme.com"]; r.JobID != acme || r.JobTitle != "Yazılım Stajyeri" || r.Company != "Acme Teknoloji" || r.FromState != "applied" || r.ToState != "interview" {
		t.Errorf("interview row = %+v", r)
	}
	if r := byMsg["resp-offer-1@globex.com"]; r.JobID != globex || r.ToState != "offer" {
		t.Errorf("offer row = %+v", r)
	}
	if r := byMsg["resp-received-1@initech.com"]; r.JobID != 0 {
		t.Errorf("unmatched received row = %+v", r)
	}
	// Ambiguous company match is skipped and recorded with job_id 0.
	foundAmbiguous := false
	for _, r := range log {
		if r.Kind == "interview" && r.JobID == 0 && r.MessageID != "resp-interview-1@acme.com" {
			foundAmbiguous = true
		}
	}
	if !foundAmbiguous {
		t.Errorf("ambiguous response not logged with job_id 0: %+v", log)
	}

	// Re-scanning the same messages only counts duplicates and changes nothing.
	sum2, err := s.CheckResponses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum2.Detected != 0 || sum2.Updated != 0 || sum2.Unmatched != 0 || sum2.Duplicates != 4 || sum2.Scanned != 5 {
		t.Fatalf("second summary = %+v", sum2)
	}
	if l2, _ := s.ResponseLog(ctx, 20); len(l2) != 4 {
		t.Errorf("duplicates logged again: %d", len(l2))
	}
}

func TestCheckResponsesNeverDowngrades(t *testing.T) {
	ctx := context.Background()
	s, st, _ := newEmailService(t)
	globex := serviceJob(t, st, "globex", "Globex", "Analist", model.StateApplied)
	umbrella := serviceJob(t, st, "umbrella", "Umbrella Corp", "Backend Intern", model.StateInterview)
	hooli := serviceJob(t, st, "hooli", "Hooli", "Stajyer", model.StateSaved)

	rejectGlobex := []byte("From: Globex HR <hr@globex.com>\nSubject: Başvurunuz hakkında\nMessage-ID: <reject-globex@globex.com>\nContent-Type: text/plain\n\nMaalesef başvurunuzu değerlendiremedik.\n")
	interviewUmbrella := []byte("From: Umbrella HR <hr@umbrella.com>\nSubject: Interview invitation\nMessage-ID: <interview-umbrella@umbrella.com>\nContent-Type: text/plain\n\nWe invite you to an interview for the Backend Intern role.\n")
	rejectUmbrella := []byte("From: Umbrella HR <hr@umbrella.com>\nSubject: Başvurunuz hakkında\nMessage-ID: <reject-umbrella@umbrella.com>\nContent-Type: text/plain\n\nMaalesef başvurunuzu değerlendiremedik.\n")
	interviewHooli := []byte("From: Hooli HR <hr@hooli.com>\nSubject: Interview invitation\nMessage-ID: <interview-hooli@hooli.com>\nContent-Type: text/plain\n\nWe invite you to an interview.\n")

	s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		return emailimport.FetchResult{
			Messages: [][]byte{
				responseFixture(t, "response_offer.eml"), // applied -> offer
				rejectGlobex,                             // offer job is no longer a target
				interviewUmbrella,                        // interview -> interview (no-op)
				rejectUmbrella,                           // interview -> rejected
				interviewHooli,                           // saved job: untouched
			},
			State: emailimport.IMAPState{UIDValidity: 1, LastUID: 5},
		}, nil
	}
	if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.example.com", Username: "me"}, "pw", false); err != nil {
		t.Fatal(err)
	}
	sum, err := s.CheckResponses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Scanned != 5 || sum.Detected != 5 || sum.Updated != 2 || sum.Unmatched != 2 {
		t.Fatalf("summary = %+v", sum)
	}
	if j, _ := st.GetJob(ctx, globex); j.UserState != model.StateOffer {
		t.Errorf("offer downgraded to %q", j.UserState)
	}
	if j, _ := st.GetJob(ctx, umbrella); j.UserState != model.StateRejected {
		t.Errorf("umbrella = %q", j.UserState)
	}
	if j, _ := st.GetJob(ctx, hooli); j.UserState != model.StateSaved {
		t.Errorf("saved job touched: %q", j.UserState)
	}
	log, _ := s.ResponseLog(ctx, 20)
	var noop *model.EmailResponse
	for i := range log {
		if log[i].MessageID == "interview-umbrella@umbrella.com" {
			noop = &log[i]
		}
	}
	if noop == nil || noop.JobID != umbrella || noop.FromState != "interview" || noop.ToState != "interview" {
		t.Errorf("interview no-op row = %+v", noop)
	}
}

func TestNextResponseStateMonotonic(t *testing.T) {
	cases := []struct {
		kind emailimport.ResponseKind
		from model.UserState
		to   model.UserState
		ok   bool
	}{
		{emailimport.ResponseInterview, model.StateApplied, model.StateInterview, true},
		{emailimport.ResponseInterview, model.StateInterview, model.StateInterview, false},
		{emailimport.ResponseInterview, model.StateOffer, model.StateOffer, false},
		{emailimport.ResponseInterview, model.StateRejected, model.StateRejected, false},
		{emailimport.ResponseInterview, model.StateSaved, model.StateSaved, false},
		{emailimport.ResponseOffer, model.StateApplied, model.StateOffer, true},
		{emailimport.ResponseOffer, model.StateInterview, model.StateOffer, true},
		{emailimport.ResponseOffer, model.StateOffer, model.StateOffer, false},
		{emailimport.ResponseOffer, model.StateRejected, model.StateRejected, false},
		{emailimport.ResponseRejected, model.StateApplied, model.StateRejected, true},
		{emailimport.ResponseRejected, model.StateInterview, model.StateRejected, true},
		{emailimport.ResponseRejected, model.StateOffer, model.StateOffer, false},
		{emailimport.ResponseRejected, model.StateRejected, model.StateRejected, false},
		{emailimport.ResponseRejected, model.StatePreparing, model.StatePreparing, false},
		{emailimport.ResponseReceived, model.StateApplied, model.StateApplied, false},
		{emailimport.ResponseReceived, model.StateInterview, model.StateInterview, false},
	}
	for _, c := range cases {
		to, ok := nextResponseState(c.kind, c.from)
		if to != c.to || ok != c.ok {
			t.Errorf("%s %s -> %s, %v; want %s, %v", c.kind, c.from, to, ok, c.to, c.ok)
		}
	}
}

func TestMatchResponseTargetRequiresCompanyMatchAndHandlesAmbiguity(t *testing.T) {
	targets := []model.ResponseTarget{
		{JobID: 1, Title: "Yazılım Stajyeri", Company: "Acme Teknoloji", CompanySlug: "acme-teknoloji", State: "applied"},
		{JobID: 2, Title: "Veri Analisti", Company: "Acme Teknoloji", CompanySlug: "acme-teknoloji", State: "applied"},
		{JobID: 3, Title: "Backend Intern", Company: "Unrelated Ltd", CompanySlug: "unrelated", Website: "https://globex.com", State: "interview"},
	}
	m := emailimport.Message{From: "hr@acme.com"}
	// Wrong company must not match even when the title is similar.
	resp := emailimport.Response{Kind: emailimport.ResponseInterview, CompanyHints: []string{"Acme Teknoloji"}, Title: "Yazılım Stajyeri"}
	got, ok, ambiguous := emailimport.MatchResponseTarget(resp, m, targets)
	if !ok || ambiguous || got.JobID != 1 {
		t.Fatalf("title disambiguation: %+v ok=%v amb=%v", got, ok, ambiguous)
	}
	// No title hint: two Acme jobs are ambiguous.
	resp.Title = ""
	if _, ok, ambiguous := emailimport.MatchResponseTarget(resp, m, targets); ok || !ambiguous {
		t.Fatalf("expected ambiguous, got ok=%v ambiguous=%v", ok, ambiguous)
	}
	// Domain mismatch/unknown company: no match.
	resp = emailimport.Response{Kind: emailimport.ResponseInterview, CompanyHints: []string{"Acne"}, Title: "Yazılım Stajyeri"}
	if _, ok, _ := emailimport.MatchResponseTarget(resp, emailimport.Message{From: "hr@acne.com"}, targets); ok {
		t.Fatal("fuzzy company match accepted")
	}
	// Sender domain matching the job website is a valid company signal.
	resp = emailimport.Response{Kind: emailimport.ResponseOffer, CompanyHints: []string{"Globex"}, Title: ""}
	got, ok, _ = emailimport.MatchResponseTarget(resp, emailimport.Message{From: "hr@globex.com"}, targets)
	if !ok || got.JobID != 3 {
		t.Fatalf("domain match: %+v ok=%v", got, ok)
	}
}

func TestMatchResponseTargetMultiLabelPublicSuffixes(t *testing.T) {
	targets := []model.ResponseTarget{
		{JobID: 4, Title: "Stajyer", Company: "Acme Holding", CompanySlug: "acme-holding", Website: "https://www.acme.com.tr", State: "applied"},
		{JobID: 5, Title: "Analist", Company: "Globex Holding", CompanySlug: "globex-holding", Website: "https://www.globex.com.tr", State: "applied"},
	}
	// domaintest.com.tr vs domaintest.com.tr: unrelated companies must not collide.
	resp := emailimport.Response{Kind: emailimport.ResponseInterview}
	got, ok, ambiguous := emailimport.MatchResponseTarget(resp, emailimport.Message{From: "hr@globex.com.tr"}, targets)
	if !ok || ambiguous || got.JobID != 5 {
		t.Fatalf("globex.com.tr match = %+v ok=%v ambiguous=%v", got, ok, ambiguous)
	}
	if _, ok, _ := emailimport.MatchResponseTarget(resp, emailimport.Message{From: "hr@acme.com.tr"}, targets[:1]); !ok {
		t.Fatal("acme.com.tr should match acme.com.tr target")
	}
	// A subdomain sender matches the company's registrable acme.com.tr.
	got, ok, ambiguous = emailimport.MatchResponseTarget(resp, emailimport.Message{From: "hr@mail.acme.com.tr"}, targets)
	if !ok || ambiguous || got.JobID != 4 {
		t.Fatalf("mail.acme.com.tr match = %+v ok=%v ambiguous=%v", got, ok, ambiguous)
	}
	// Multi-label suffix isolation: globex.com.tr must not match acme.com.tr.
	if _, ok, _ := emailimport.MatchResponseTarget(resp, emailimport.Message{From: "hr@globex.com.tr"}, targets[:1]); ok {
		t.Fatal("globex.com.tr matched acme.com.tr target")
	}
}

func TestRegistrableDomain(t *testing.T) {
	cases := map[string]string{
		"acme.com":           "acme.com",
		"mail.acme.com":      "acme.com",
		"acme.com.tr":        "acme.com.tr",
		"mail.acme.com.tr":   "acme.com.tr",
		"globex.com.tr":      "globex.com.tr",
		"hr.acme.org.tr":     "acme.org.tr",
		"acme.net.tr":        "acme.net.tr",
		"acme.gov.tr":        "acme.gov.tr",
		"acme.edu.tr":        "acme.edu.tr",
		"careers.acme.co.uk": "acme.co.uk",
		"acme.org.uk":        "acme.org.uk",
		"jobs.acme.com.au":   "acme.com.au",
		"acme.com.de":        "acme.com.de",
		"acme.de":            "acme.de",
		"localhost":          "localhost",
		"ACME.COM.TR.":       "acme.com.tr",
	}
	for host, want := range cases {
		if got := emailimport.Registrable(host); got != want {
			t.Errorf("registrable(%q) = %q, want %q", host, got, want)
		}
	}
}
