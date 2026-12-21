package services

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/docs"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
)

// "Check now" has the same race as the reply scan (EM-18).
func TestBughuntR8AMailboxChangeDuringImportCheck(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newEmailService(t)
	save := func(user string) {
		if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.gmail.com", Username: user}, "pw", false); err != nil {
			t.Fatal(err)
		}
	}
	save("old@gmail.com")
	s.fetchIMAP = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		save("new@gmail.com")
		return emailimport.FetchResult{State: emailimport.IMAPState{UIDValidity: 1, LastUID: 50000}}, nil
	}
	if _, err := s.CheckIMAP(ctx); err != nil {
		t.Fatal(err)
	}
	if _, st := s.loadIMAP(ctx); st.LastUID != 0 {
		t.Errorf("the new mailbox starts at the old one's position %+v", st)
	}
}

// Offline first run with a provider configured (scoring requested).
func TestBughuntR8AOfflineOnboardingWithScoring(t *testing.T) {
	ctx := context.Background()
	st := openWatchStore(t)
	if err := st.AddUserCompany(ctx, model.Company{Slug: "u-acme", Name: "Acme", ATS: model.ATSLever, Board: "acme", UserAdded: true}); err != nil {
		t.Fatal(err)
	}
	b := &r7bBoard{}
	b.offline.Store(true)
	src := NewSourceService(st, collect.New(st, sources.Registry{model.ATSLever: b}, collect.Options{}), nil)
	prof, err := profile.Parse(docs.ExampleProfile)
	if err != nil {
		t.Fatal(err)
	}
	f := profileFileR7B(t)
	if _, err := f.Save(prof); err != nil {
		t.Fatal(err)
	}
	ob := NewOnboardingService(src, NewMatchService(match.NewEngine(st, nil, f.Load), st, f))
	ob.poll = time.Millisecond
	if err := ob.StartFirstJobs(15); err != nil {
		t.Fatal(err)
	}
	for i := 0; ob.FirstJobs().Active && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if got := ob.FirstJobs(); got.Phase != "error" {
		t.Errorf("every source failed, but the wizard says: phase=%q message=%q error=%q", got.Phase, got.Message, got.Error)
	}
}

func TestBughuntR8ASameBoardTwice(t *testing.T) {
	ctx := context.Background()
	st := openWatchStore(t)
	s := NewSourceService(st, nil, nil)
	add := func(a model.ATS) error { _, err := s.AddCompany(ctx, "Acme", a, "acme", ""); return err }
	if add(model.ATSLever) != nil || add(model.ATSGreenhouse) != nil || s.RemoveCompany(ctx, "u-acme") != nil {
		t.Fatal("setup")
	}
	if err := add(model.ATSGreenhouse); err == nil {
		t.Error("the same Greenhouse board was added twice")
	}
}
