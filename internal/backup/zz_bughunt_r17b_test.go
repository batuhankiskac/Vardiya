package backup

import (
	"archive/zip"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// r17bTree is the user's files (not the database) with their content.
func r17bTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if err == nil && d.Type().IsRegular() && !strings.HasPrefix(rel, "vardiya.db") && !strings.HasPrefix(rel, "backups/") {
			b, _ := os.ReadFile(p)
			out[rel] = string(b)
		}
		return nil
	})
	return out
}

func r17bJobs(t *testing.T, dir string) (string, int) {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var title string
	var n int
	st.DB().QueryRow(`SELECT COALESCE(MAX(title), ''), COUNT(*) FROM jobs`).Scan(&title, &n)
	return title, n
}

// A second import that turns out damaged while unpacking drops the good one staged before it.
func TestBughuntR17BFailedImportDropsStagedOne(t *testing.T) {
	src, st := newDataDir(t, "alpha", 2)
	good := filepath.Join(t.TempDir(), "good.zip")
	if _, err := Export(ctx, st.DB(), src, "1", good); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "bad.zip")
	r17bZip(t, bad, map[string]string{"manifest.json": `{"format":1,"app":"vardiya"}`, "vardiya.db": "not a database"})
	dir := t.TempDir()
	if _, err := StageImport(good, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := StageImport(bad, dir); err == nil {
		t.Fatal("damaged archive accepted")
	}
	if !HasPending(dir) {
		t.Error("the staged good import is gone")
	}
}

func r17bZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	f, _ := os.Create(p)
	defer f.Close()
	zw := zip.NewWriter(f)
	for n, b := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(b))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// Links in place of the profile file and the applications folder.
func TestBughuntR17BLinkedFilesLeftOut(t *testing.T) {
	src, st := newDataDir(t, "alpha", 1)
	other := t.TempDir()
	for _, n := range []string{"profile.yaml", "applications"} {
		if err := os.Rename(filepath.Join(src, n), filepath.Join(other, n)); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(other, n), filepath.Join(src, n)); err != nil {
			t.Skip(err)
		}
	}
	m, err := Export(ctx, st.DB(), src, "1", filepath.Join(t.TempDir(), "b.zip"))
	if err == nil && (!m.HasProfile || m.Applications == 0) {
		t.Errorf("export succeeded without them: profile %v, applications %d", m.HasProfile, m.Applications)
	}
}

// A backup cut at any length, or with a flipped byte, never changes the live data.
func TestBughuntR17BDamagedArchives(t *testing.T) {
	src, st := newDataDir(t, "alpha", 1)
	good := filepath.Join(t.TempDir(), "good.zip")
	if _, err := Export(ctx, st.DB(), src, "1", good); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(good)
	dir, live := newDataDir(t, "live", 3)
	live.Close()
	before := r17bTree(t, dir)
	try := func(name string, data []byte) {
		p := filepath.Join(t.TempDir(), "x.zip")
		os.WriteFile(p, data, 0o644)
		_, err := StageImport(p, dir)
		if err == nil {
			CancelPending(dir)
			return
		}
		if HasPending(dir) {
			t.Errorf("%s: failed import is staged", name)
		}
		if k, err := ApplyPending(dir); k != "" || err != nil {
			t.Errorf("%s: apply %q %v", name, k, err)
		}
		if a := r17bTree(t, dir); fmt.Sprint(a) != fmt.Sprint(before) {
			t.Errorf("%s: files changed", name)
		}
	}
	for i := 0; i < 40; i++ {
		n := len(b) * i / 40
		try(fmt.Sprintf("cut %d", n), b[:n])
		c := append([]byte(nil), b...)
		c[n] ^= 0xff
		try(fmt.Sprintf("flip %d", n), c)
	}
	for _, n := range []string{"../evil", "applications/../../evil", "/etc/x", `applications\..\evil`, "profiles/../x.yaml", "C:/x", "sources/x"} {
		p := filepath.Join(t.TempDir(), "s.zip")
		r17bZip(t, p, map[string]string{"manifest.json": `{"format":1,"app":"vardiya"}`, "vardiya.db": "x", n: "evil"})
		if _, err := Inspect(p); err == nil {
			t.Errorf("%s accepted", n)
		}
	}
	if title, n := r17bJobs(t, dir); title != "live job" || n != 3 {
		t.Errorf("live database: %s %d", title, n)
	}
}

// Every file of the user comes back, twice in a row.
func TestBughuntR17BRoundTrip(t *testing.T) {
	src, st := newDataDir(t, "alpha", 2)
	os.WriteFile(filepath.Join(src, "applications", "42", "Özgeçmiş – İş.pdf"), []byte("pdf"), 0o644)
	zp := filepath.Join(t.TempDir(), "b.zip")
	if _, err := Export(ctx, st.DB(), src, "1", zp); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for n, b := range readZip(t, zp) {
		if n != "manifest.json" && n != "vardiya.db" {
			want[n] = b
		}
	}
	if len(want) != 6 {
		t.Errorf("archive files: %d", len(want))
	}
	dir := t.TempDir()
	for i := 0; i < 2; i++ {
		if _, err := StageImport(zp, dir); err != nil {
			t.Fatal(err)
		}
		if k, err := ApplyPending(dir); k != "restore" || err != nil {
			t.Fatal(k, err)
		}
		if got := r17bTree(t, dir); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("run %d: %v", i, got)
		}
		if title, n := r17bJobs(t, dir); title != "alpha job" || n != 2 {
			t.Errorf("db: %s %d", title, n)
		}
	}
}

// A live database with one damaged page still opens; restoring a good backup must be possible.
func TestBughuntR17BDamagedDatabaseBlocksPreBackup(t *testing.T) {
	dir, st := newDataDir(t, "alpha", 3)
	if _, err := st.DB().Exec(`UPDATE jobs SET description_text = hex(randomblob(60000)); PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	p := filepath.Join(dir, "vardiya.db")
	raw, _ := sql.Open("sqlite", "file:"+p)
	var root, size int64
	raw.QueryRow(`SELECT rootpage FROM sqlite_master WHERE name = 'llm_usage'`).Scan(&root)
	raw.QueryRow(`PRAGMA page_size`).Scan(&size)
	raw.Close()
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteAt([]byte(strings.Repeat("\xff", int(size))), (root-1)*size)
	f.Close()
	st, err = store.Open(p)
	if err != nil {
		t.Skip("the app does not start at all:", err)
	}
	defer st.Close()
	if _, err := PreBackup(ctx, st.DB(), dir, "1", "pre-import"); err != nil {
		t.Errorf("import and reset both stop here: %v", err)
	}
}

// A backup of every older schema is imported, applied and migrated.
func TestBughuntR17BImportOldSchema(t *testing.T) {
	ents, _ := os.ReadDir(filepath.Join("..", "store", "migrations"))
	for i := range ents {
		if ents[i].Name() < "0301" {
			continue // no backup feature yet
		}
		src := t.TempDir()
		db, err := sql.Open("sqlite", "file:"+filepath.Join(src, "vardiya.db"))
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT '')`)
		for _, e := range ents[:i+1] {
			b, _ := os.ReadFile(filepath.Join("..", "store", "migrations", e.Name()))
			if _, err := db.Exec(string(b)); err != nil {
				t.Fatal(e.Name(), err)
			}
			db.Exec(`INSERT INTO schema_migrations(version,name) VALUES (CAST(? AS INTEGER), ?)`, e.Name()[:4], e.Name())
		}
		if _, err := db.Exec(`INSERT INTO jobs(canonical_key,source,source_id,url,title,company,company_slug,first_seen_at,last_seen_at,user_state,notes) VALUES ('a','lever','1','u','old job','A','a','x','x','applied','n')`); err != nil {
			t.Fatal(err)
		}
		zp := filepath.Join(t.TempDir(), "b.zip")
		if _, err := Export(ctx, db, src, "0", zp); err != nil {
			t.Fatal(err)
		}
		db.Close()
		dir, live := newDataDir(t, "live", 3)
		live.Close()
		if _, err := StageImport(zp, dir); err != nil {
			t.Fatal(ents[i].Name(), err)
		}
		if k, err := ApplyPending(dir); k != "restore" || err != nil {
			t.Fatal(k, err)
		}
		if title, n := r17bJobs(t, dir); title != "old job" || n != 1 {
			t.Errorf("%s: %s %d", ents[i].Name(), title, n)
		}
	}
}

// A full disk while unpacking or exporting (needs a small tmpfs in R17B_SMALL).
func TestBughuntR17BDiskFull(t *testing.T) {
	small := os.Getenv("R17B_SMALL")
	if small == "" {
		t.Skip("R17B_SMALL not set")
	}
	src, st := newDataDir(t, "alpha", 1)
	st.DB().Exec(`UPDATE jobs SET description_text = hex(randomblob(4000000))`)
	zp := filepath.Join(t.TempDir(), "b.zip")
	if _, err := Export(ctx, st.DB(), src, "1", zp); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(small, "d")
	os.MkdirAll(dir, 0o755)
	live, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	live.DB().Exec(`CREATE TABLE mine AS SELECT 7 AS x`)
	_, err = StageImport(zp, dir)
	t.Log("stage:", err)
	if err == nil || HasPending(dir) {
		t.Error("staged on a full disk")
	}
	live.DB().Exec(`CREATE TABLE big AS SELECT randomblob(2500000) AS x`)
	_, err = PreBackup(ctx, live.DB(), dir, "1", "auto")
	t.Log("export:", err)
	if err == nil {
		t.Error("export on a full disk succeeded")
	}
	live.Close()
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	hid, _ := filepath.Glob(filepath.Join(dir, ".*"))
	zips, _ := filepath.Glob(filepath.Join(dir, "backups", "*"))
	t.Log(left, hid, zips)
	if len(zips)+len(hid) > 0 {
		t.Error("leftovers")
	}
	if k, err := ApplyPending(dir); k != "" || err != nil {
		t.Error(k, err)
	}
	live, err = store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	var x int
	if live.DB().QueryRow(`SELECT x FROM mine`).Scan(&x); x != 7 {
		t.Error("live data lost")
	}
}
