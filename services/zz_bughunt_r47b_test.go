package services

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/remind"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r47Notifier struct{ sent []string }

func (*r47Notifier) CheckNotificationAuthorization() (bool, error)   { return true, nil }
func (*r47Notifier) RequestNotificationAuthorization() (bool, error) { return true, nil }
func (n *r47Notifier) SendNotification(o notifications.NotificationOptions) error {
	n.sent = append(n.sent, o.ID)
	return nil
}

// Another program (a backup or sync tool, a database browser) holds the write
// lock for some minutes: reading works, "shown" cannot be stored.
func TestBughuntR47ReminderWhileDatabaseIsLocked(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "vardiya.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ids, _, err := st.UpsertJobs(ctx, "2026-12-01T09:00:00Z", []model.Job{{CanonicalKey: "a|b", Source: model.ATSLever, SourceID: "1",
		Title: "Nurse", Company: "Acme", CompanySlug: "acme", URL: "https://x.test/1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StateSaved); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveTracking(ctx, ids[0], model.TrackingUpdate{NextAction: "Interview", NextActionAt: model.FormatTime(time.Now().Add(50 * time.Minute))}); err != nil {
		t.Fatal(err)
	}
	n := &r47Notifier{}
	s := NewRemindService(st)
	s.Notifier = n
	cfg := remind.DefaultConfig()
	cfg.QuietOn = false
	if err := s.SaveConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`PRAGMA busy_timeout = 50`); err != nil { // only to keep the test short
		t.Fatal(err)
	}
	other, err := sql.Open("sqlite", "file:"+store.URIPath(path))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	other.SetMaxOpenConns(1)
	if _, err := other.Exec(`BEGIN IMMEDIATE`); err != nil {
		t.Fatal(err)
	}
	for range 5 { // five minutes
		s.tick(ctx)
	}
	if _, err := other.Exec(`ROLLBACK`); err != nil {
		t.Fatal(err)
	}
	s.tick(ctx)
	if len(n.sent) != 1 {
		t.Errorf("the same reminder was shown %d times, want 1: %v", len(n.sent), n.sent)
	}
}
