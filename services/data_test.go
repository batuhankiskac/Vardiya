package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestAutoBackupDue(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	dayAgo := model.FormatTime(now.Add(-24 * time.Hour))
	weekAgo := model.FormatTime(now.Add(-7 * 24 * time.Hour))
	cases := []struct {
		name  string
		last  string
		hours int
		want  bool
	}{
		{"off never due", "", 0, false},
		{"off with last", dayAgo, 0, false},
		{"negative off", "", -24, false},
		{"enabled never ran", "", 24, true},
		{"enabled garbage last", "not-a-time", 24, true},
		{"daily not yet", model.FormatTime(now.Add(-23 * time.Hour)), 24, false},
		{"daily exact", dayAgo, 24, true},
		{"weekly not yet", model.FormatTime(now.Add(-6 * 24 * time.Hour)), 168, false},
		{"weekly exact", weekAgo, 168, true},
	}
	for _, tc := range cases {
		if got := AutoBackupDue(tc.last, tc.hours, now); got != tc.want {
			t.Errorf("%s: AutoBackupDue(%q, %d) = %v, want %v", tc.name, tc.last, tc.hours, got, tc.want)
		}
	}
}

func TestAutoBackupSettingsValidation(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := NewDataService(st, t.TempDir(), "test")

	info, err := svc.GetAutoBackupInfo(ctx)
	if err != nil || info.Hours != 0 || info.Last != "" {
		t.Fatalf("default info = %+v, %v", info, err)
	}
	for _, invalid := range []int{-1, 1, 12, 25, 720} {
		if err := svc.SetAutoBackupHours(ctx, invalid); err == nil {
			t.Errorf("SetAutoBackupHours(%d) accepted", invalid)
		}
	}
	for _, valid := range []int{24, 168, 0} {
		if err := svc.SetAutoBackupHours(ctx, valid); err != nil {
			t.Errorf("SetAutoBackupHours(%d): %v", valid, err)
		}
		info, err := svc.GetAutoBackupInfo(ctx)
		if err != nil || info.Hours != valid {
			t.Errorf("after setting %d: info = %+v, %v", valid, info, err)
		}
	}
	// A hand-written out-of-range value reads as off instead of crashing.
	if err := st.SetSetting(ctx, settingAutoBackupHours, "99"); err != nil {
		t.Fatal(err)
	}
	if info, _ := svc.GetAutoBackupInfo(ctx); info.Hours != 0 {
		t.Errorf("invalid stored hours = %d, want 0", info.Hours)
	}
}

func TestPruneAutoBackupsKeepsNewestTen(t *testing.T) {
	dir := t.TempDir()
	bdir := filepath.Join(dir, backup.BackupsDir)
	if err := os.MkdirAll(bdir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 12; i++ {
		name := "auto-202601" + two(i) + "-000000.zip"
		if err := os.WriteFile(filepath.Join(bdir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	keepOther := "pre-import-20250101-000000.zip"
	if err := os.WriteFile(filepath.Join(bdir, keepOther), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := backup.PruneAutoBackups(dir, 10); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(bdir, "auto-*.zip"))
	if err != nil || len(matches) != 10 {
		t.Fatalf("auto backups = %d, %v; want 10", len(matches), err)
	}
	for _, gone := range []string{"auto-20260101-000000.zip", "auto-20260102-000000.zip"} {
		if _, err := os.Stat(filepath.Join(bdir, gone)); !os.IsNotExist(err) {
			t.Errorf("old backup %s still exists", gone)
		}
	}
	for _, kept := range []string{"auto-20260103-000000.zip", "auto-20260112-000000.zip", keepOther} {
		if _, err := os.Stat(filepath.Join(bdir, kept)); err != nil {
			t.Errorf("expected %s kept: %v", kept, err)
		}
	}
}

func two(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func TestAutoBackupRunWritesArchiveAndRecordsLast(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := NewDataService(st, dir, "test")
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

	// Off by default: no backup on a fresh db.
	if err := svc.runAutoBackup(ctx, now); err != nil {
		t.Fatal(err)
	}
	if b := backup.ListBackups(dir); len(b) != 0 {
		t.Fatalf("backups with auto off = %v", b)
	}

	if err := svc.SetAutoBackupHours(ctx, 24); err != nil {
		t.Fatal(err)
	}
	if err := svc.runAutoBackup(ctx, now); err != nil {
		t.Fatal(err)
	}
	if b := backup.ListBackups(dir); len(b) != 1 {
		t.Fatalf("backups after due run = %v", b)
	}
	info, err := svc.GetAutoBackupInfo(ctx)
	if err != nil || info.Hours != 24 || info.Last != model.FormatTime(now) {
		t.Fatalf("info after run = %+v, %v", info, err)
	}
	// Same instant: not due again.
	if err := svc.runAutoBackup(ctx, now); err != nil {
		t.Fatal(err)
	}
	if b := backup.ListBackups(dir); len(b) != 1 {
		t.Fatalf("backups after duplicate run = %v", b)
	}
}
