package services

import (
	"context"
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
	pipe := pipeline.New(st, llm.NewManager(st, keys))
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
