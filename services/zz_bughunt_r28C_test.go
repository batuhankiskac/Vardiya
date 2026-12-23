package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
)

// Senders added while a check with the old filter runs: the position it
// reached would skip their alerts for good.
func TestBughuntR28CSendersChangedDuringImportCheck(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newEmailService(t)
	cfg := emailimport.IMAPConfig{Host: "imap.example.com", Username: "u@example.com"}
	save := func(senders ...string) {
		cfg.Senders = senders
		if err := s.SaveIMAP(ctx, cfg, "pw", false); err != nil {
			t.Fatal(err)
		}
	}
	during := func() {}
	s.fetchIMAP = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		during()
		return emailimport.FetchResult{State: emailimport.IMAPState{UIDValidity: 1, LastUID: 500}}, nil
	}
	check := func(want uint32) {
		t.Helper()
		if _, err := s.CheckIMAP(ctx); err != nil {
			t.Fatal(err)
		}
		if _, st := s.loadIMAP(ctx); st.LastUID != want {
			t.Errorf("position = %d, want %d", st.LastUID, want)
		}
	}
	save()
	check(500)
	during = func() { save("jobs.example") }
	check(0)
	during = func() {}
	check(500)
}
