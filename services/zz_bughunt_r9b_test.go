package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// An English user resets the database. The next launch must not turn the app
// Turkish because a profile without a stored language looks like an old install.
func TestBughuntR9BResetKeepsEnglish(t *testing.T) {
	ctx := context.Background()
	defer i18n.SetCurrent(i18n.Current())
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "vardiya.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	prof := filepath.Join(dir, profile.FileName)
	if err := os.WriteFile(prof, []byte("basics:\n  name: Ada\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := NewAppService(st, profile.File{Path: prof}, nil).SetUIState(ctx, i18n.SettingKey, i18n.EN); err != nil {
		t.Fatal(err)
	}
	if _, err := NewDataService(st, dir, "t").ResetDB(ctx); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// The start-up order of main.go.
	if kind, err := backup.ApplyPending(dir); err != nil || kind != "reset" {
		t.Fatalf("apply = %q %v", kind, err)
	}
	if st, err = store.Open(dbPath); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	PinOldInstallLanguage(ctx, st, profile.File{Path: prof}, true)
	if got, _ := st.GetSetting(ctx, i18n.SettingKey); got != "" {
		t.Fatalf("language after reset = %q, want none so that the frontend writes back English", got)
	}
}
