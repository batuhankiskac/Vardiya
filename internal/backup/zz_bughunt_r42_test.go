package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// A database damaged in one table: the daily backups keep being written as raw
// copies that cannot be imported, and pruning removes every good one.
func TestH42DamagedAutoBackupsPruneTheGoodOnes(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "vardiya.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2000; i++ {
		if _, err := st.DB().Exec(`INSERT INTO settings(key, value) VALUES (printf('k%05d', ?), printf('%0200d', 1))`, i); err != nil {
			t.Fatal(err)
		}
	}
	// ten good daily backups
	if err := os.MkdirAll(filepath.Join(dir, BackupsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	good := filepath.Join(dir, BackupsDir, "auto-20000101-000000.zip")
	if _, err := Export(ctx, st.DB(), dir, "t", good); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(good)
	for i := 1; i < 10; i++ {
		n := filepath.Join(dir, BackupsDir, "auto-"+now.AddDate(0, 0, i-20).Format("20060102-150405")+".zip")
		os.WriteFile(n, b, 0o644)
	}
	if _, err := st.DB().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	// damage some pages in the middle of the file
	f, err := os.OpenFile(dbPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	fi, _ := f.Stat()
	junk := make([]byte, 4096*3)
	for i := range junk {
		junk[i] = 0xAB
	}
	f.WriteAt(junk, (fi.Size()/2)&^4095)
	f.Close()
	st, err = store.Open(dbPath)
	if err != nil {
		t.Skip("damaged database does not open:", err)
	}
	defer st.Close()

	// what services/data.go runAutoBackup does, ten days in a row
	for i := 0; i < 10; i++ {
		p, err := PreBackup(ctx, st.DB(), dir, "t", "auto")
		if err != nil {
			t.Log("backup refused:", err)
			break
		}
		n := filepath.Join(dir, BackupsDir, "auto-"+now.AddDate(0, 0, i+1).Format("20060102-150405")+".zip")
		if err := os.Rename(p, n); err != nil {
			t.Fatal(err)
		}
		if err := PruneAutoBackups(dir, 10); err != nil {
			t.Fatal(err)
		}
	}
	usable := 0
	for _, p := range ListBackups(dir) {
		if _, err := StageImport(p, t.TempDir()); err == nil {
			usable++
		} else {
			t.Log(filepath.Base(p), err)
		}
	}
	if usable == 0 {
		t.Errorf("no importable backup left out of %d", len(ListBackups(dir)))
	}
}
