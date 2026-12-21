package services

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
)

// SV-6: SaveIMAP reported a failure and restored the old settings, but had
// already reset the mailbox position, so old mail was offered again.
func TestBughuntSV6(t *testing.T) {
	ctx := context.Background()
	s, st, _ := newEmailService(t)
	cfg := emailimport.IMAPConfig{Host: "imap.example.com", Username: "me", Folder: "Alerts"}
	if err := s.SaveIMAP(ctx, cfg, "pw", false); err != nil {
		t.Fatal(err)
	}
	const pos = `{"uidValidity":1,"lastUid":7}`
	if err := st.SetSetting(ctx, settingIMAPState, pos); err != nil {
		t.Fatal(err)
	}
	s.keys = &bughuntSV3Keys{failSet: true}
	cfg.Folder = "Other"
	if err := s.SaveIMAP(ctx, cfg, "pw2", false); err == nil {
		t.Fatal("want a keychain error")
	}
	if got, _ := st.GetSetting(ctx, settingIMAPState); got != pos {
		t.Errorf("mailbox position lost by a failed save: %s", got)
	}
}
