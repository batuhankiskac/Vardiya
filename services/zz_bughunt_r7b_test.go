package services

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/remind"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

type r7bBoard struct {
	offline atomic.Bool
	calls   atomic.Int32
}

func (b *r7bBoard) ATS() model.ATS { return model.ATSLever }
func (b *r7bBoard) Fetch(context.Context, sources.Doer, sources.Request) (sources.Result, error) {
	b.calls.Add(1)
	if b.offline.Load() {
		return sources.Result{}, errors.New("dial tcp: no such host")
	}
	return sources.Result{Jobs: []sources.RawJob{{SourceID: "1", URL: "https://x/1", Title: "Backend Intern"}}}, nil
}

// The first-launch fetch runs offline; every source fails. The run is still
// recorded as a full fetch, so the onboarding skips its own.
func TestBughuntR7BOfflineFetchCountsAsFresh(t *testing.T) {
	ctx := context.Background()
	st := openWatchStore(t)
	co := model.Company{Slug: "u-acme", Name: "Acme", ATS: model.ATSLever, Board: "acme", UserAdded: true}
	if err := st.AddUserCompany(ctx, co); err != nil {
		t.Fatal(err)
	}
	b := &r7bBoard{}
	b.offline.Store(true)
	src := NewSourceService(st, collect.New(st, sources.Registry{model.ATSLever: b}, collect.Options{}), nil)
	done := make(chan struct{}, 4)
	src.AfterRun = func(string) { done <- struct{}{} }
	if err := src.FetchAll(); err != nil {
		t.Fatal(err)
	}
	<-done
	if p := src.Progress(); p.Failed != 1 || p.Total != 1 {
		t.Fatalf("setup: %+v", p)
	}
	b.offline.Store(false) // the network is back
	ob := NewOnboardingService(src, NewMatchService(nil, st, profileFileR7B(t)))
	ob.poll = time.Millisecond
	if err := ob.StartFirstJobs(0); err != nil {
		t.Fatal(err)
	}
	for i := 0; ob.FirstJobs().Active && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	s, _ := st.Stats(ctx)
	if s.Jobs == 0 {
		t.Errorf("onboarding ended with %+v but no job was ever fetched (board calls: %d)", ob.FirstJobs(), b.calls.Load())
	}
}

// A rejection older than the application must not reject it.
func TestBughuntR7BOldRejectionHitsNewApplication(t *testing.T) {
	ctx := context.Background()
	s, st, _ := newEmailService(t)
	id := serviceJob(t, st, "globex", "Globex", "Veri Analisti", model.StateApplied) // applied now
	old := time.Now().AddDate(0, 0, -20).Format(time.RFC1123Z)
	raw := []byte("From: Globex HR <hr@globex.com>\nSubject: Başvurunuz hakkında\nDate: " + old +
		"\nMessage-ID: <old@globex.com>\nContent-Type: text/plain\n\nMaalesef başvurunuzu değerlendiremedik.\n")
	s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		return emailimport.FetchResult{Messages: [][]byte{raw}, State: emailimport.IMAPState{UIDValidity: 1, LastUID: 1}}, nil
	}
	if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.example.com", Username: "me"}, "pw", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckResponses(ctx); err != nil {
		t.Fatal(err)
	}
	j, err := st.GetJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if j.UserState != model.StateApplied {
		t.Errorf("a mail received 20 days before the application set it to %q", j.UserState)
	}
}

// The mailbox is changed while a scan of the old one is running.
func TestBughuntR7BMailboxChangeDuringScan(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newEmailService(t)
	save := func(user string) {
		if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.gmail.com", Username: user}, "pw", false); err != nil {
			t.Fatal(err)
		}
	}
	save("old@gmail.com")
	s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		save("new@gmail.com")
		return emailimport.FetchResult{State: emailimport.IMAPState{UIDValidity: 1, LastUID: 50000}}, nil
	}
	if _, err := s.CheckResponses(ctx); err != nil {
		t.Fatal(err)
	}
	if got := s.loadResponseState(ctx); got.LastUID != 0 {
		t.Errorf("the new mailbox starts at the old one's position %+v: its mail up to that UID is never read", got)
	}
}

func TestBughuntR7BSameBoardNameOnTwoATS(t *testing.T) {
	ctx := context.Background()
	src := NewSourceService(openWatchStore(t), nil, nil)
	if _, err := src.AddCompany(ctx, "Acme", model.ATSLever, "acme", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := src.AddCompany(ctx, "Acme Robotics", model.ATSGreenhouse, "acme", ""); err != nil {
		t.Errorf("greenhouse/acme is a different board: %v", err)
	}
}

func TestBughuntR7BTrayCountWithoutNotifications(t *testing.T) {
	ctx := context.Background()
	_, st, _ := newEmailService(t)
	id := serviceJob(t, st, "globex", "Globex", "Veri Analisti", model.StateSaved)
	if _, err := st.DB().Exec(`UPDATE jobs SET deadline_at = ? WHERE id = ?`, model.FormatTime(time.Now().Add(time.Second*30)), id); err != nil {
		t.Fatal(err)
	}
	s := NewRemindService(st) // Notifier nil: unsupported
	if err := s.SaveConfig(ctx, remind.Config{Deadline: true}); err != nil {
		t.Fatal(err)
	}
	want, _ := s.TodayCount(ctx)
	got := -1
	s.OnToday = func(n int) { got = n }
	s.tick(ctx)
	if got != want {
		t.Errorf("tray count = %d (-1 = never updated), want %d", got, want)
	}
}

func TestBughuntR7BUnreadableFileIsNotMentioned(t *testing.T) {
	s, _, _ := newEmailService(t)
	pv, err := s.ParseFiles(context.Background(), []string{base64.StdEncoding.EncodeToString([]byte(linkedinAlert)), "%%%"})
	if err == nil && pv.Skipped == 0 {
		t.Errorf("one of two files was unreadable, preview says %+v", pv)
	}
}

func profileFileR7B(t *testing.T) profile.File {
	return profile.File{Path: filepath.Join(t.TempDir(), profile.FileName)}
}
