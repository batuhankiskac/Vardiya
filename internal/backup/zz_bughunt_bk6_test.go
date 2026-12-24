package backup

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// bk6Sources writes user source files plus strays that must never be exported.
func bk6Sources(t *testing.T, dir string) {
	t.Helper()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("sources/my-feed.yaml", "id: my-feed\nname: My Feed\n")
	write("sources/other.yml", "id: other\nname: Other\n")
	write("sources/UPPER.YAML", "id: upper\n")
	// Never exported: not a source file, hidden, nested.
	write("sources/notes.txt", "not a source")
	write("sources/.hidden.yaml", "id: hidden\n")
	write("sources/sub/nested.yaml", "id: nested\n")
}

// BK-6: the export zip carries the user's sources/*.yaml files (and only
// those files of the sources folder), and the manifest counts them.
func TestBughuntBK6ExportIncludesSources(t *testing.T) {
	dir, st := newDataDir(t, "alpha", 1)
	bk6Sources(t, dir)
	dest := filepath.Join(t.TempDir(), "out.zip")
	m, err := Export(ctx, st.DB(), dir, "t", dest)
	if err != nil {
		t.Fatal(err)
	}
	if m.Sources != 3 {
		t.Fatalf("manifest sources = %d, want 3", m.Sources)
	}
	files := readZip(t, dest)
	for _, n := range []string{"sources/my-feed.yaml", "sources/other.yml", "sources/UPPER.YAML"} {
		if body, ok := files[n]; !ok || !strings.Contains(body, "id:") {
			t.Errorf("%s missing or wrong in the archive: %q", n, body)
		}
	}
	for _, n := range []string{"sources/notes.txt", "sources/.hidden.yaml", "sources/sub/nested.yaml"} {
		if _, ok := files[n]; ok {
			t.Errorf("%s must not be in the archive", n)
		}
	}
	if _, err := Inspect(dest); err != nil {
		t.Fatalf("inspect own export: %v", err)
	}
}

// BK-6: a restore brings the archived sources back and replaces the live
// sources folder wholesale, like applications/.
func TestBughuntBK6RestoreBringsSourcesBack(t *testing.T) {
	src, sst := newDataDir(t, "alpha", 2)
	bk6Sources(t, src)
	zp := filepath.Join(t.TempDir(), "b.zip")
	if _, err := Export(ctx, sst.DB(), src, "t", zp); err != nil {
		t.Fatal(err)
	}
	sst.Close()

	dir, st := newDataDir(t, "beta", 1)
	if err := os.MkdirAll(filepath.Join(dir, sourcesDir), 0o755); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(dir, sourcesDir, "live-only.yaml")
	if err := os.WriteFile(live, []byte("id: live\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err := StageImport(zp, dir); err != nil {
		t.Fatal(err)
	}
	kind, err := ApplyPending(dir)
	if err != nil || kind != "restore" {
		t.Fatalf("apply = %q, %v", kind, err)
	}
	for n, want := range map[string]string{
		"sources/my-feed.yaml": "my-feed",
		"sources/other.yml":    "other",
		"sources/UPPER.YAML":   "upper",
	} {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n)))
		if err != nil || !strings.Contains(string(b), want) {
			t.Errorf("%s after restore = %q, %v", n, b, err)
		}
	}
	if _, err := os.Stat(live); !os.IsNotExist(err) {
		t.Error("stale live source survived a restore whose archive has sources/")
	}
	// A repeated apply is a no-op and keeps the restored files.
	if kind, _ := ApplyPending(dir); kind != "" {
		t.Fatalf("second apply = %q", kind)
	}
	if b, err := os.ReadFile(filepath.Join(dir, sourcesDir, "my-feed.yaml")); err != nil || !strings.Contains(string(b), "my-feed") {
		t.Errorf("sources lost on repeated apply: %q %v", b, err)
	}
}

// BK-6: an archive from before sources were backed up — no sources/ entries
// and a manifest without the "sources" key — still imports, and the restore
// leaves the live sources alone instead of deleting them.
func TestBughuntBK6LegacyArchiveKeepsLiveSources(t *testing.T) {
	// A real database file for the hand-built old-style archive.
	dbDir := t.TempDir()
	db, err := store.Open(filepath.Join(dbDir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	dbBytes, err := os.ReadFile(filepath.Join(dbDir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	zp := filepath.Join(t.TempDir(), "legacy.zip")
	r17bZip(t, zp, map[string]string{
		"manifest.json": `{"format":1,"app":"vardiya","schemaVersion":` + strconv.Itoa(store.KnownSchemaVersion()) + `}`,
		dbName:          string(dbBytes),
		profileName:     "basics:\n  name: legacy\n",
	})
	if m, err := Inspect(zp); err != nil || m.Sources != 0 {
		t.Fatalf("inspect legacy archive = %+v, %v", m, err)
	}

	dir, st := newDataDir(t, "current", 1)
	if err := os.MkdirAll(filepath.Join(dir, sourcesDir), 0o755); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(dir, sourcesDir, "keep.yaml")
	if err := os.WriteFile(live, []byte("id: keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err := StageImport(zp, dir); err != nil {
		t.Fatal(err)
	}
	if kind, err := ApplyPending(dir); err != nil || kind != "restore" {
		t.Fatalf("apply = %q, %v", kind, err)
	}
	if b, err := os.ReadFile(live); err != nil || !strings.Contains(string(b), "keep") {
		t.Errorf("live sources deleted by a legacy restore: %q %v", b, err)
	}
}

// BK-6: safeName accepts exactly the flat .yaml/.yml source files the loader
// reads and refuses everything else under sources/.
func TestBughuntBK6SafeNameSources(t *testing.T) {
	good := []string{"sources/a.yaml", "sources/my-feed.yaml", "sources/x.yml", "sources/UPPER.YAML"}
	for _, n := range good {
		if !safeName(n) {
			t.Errorf("safeName(%q) = false, want true", n)
		}
	}
	bad := []string{
		"sources/", "sources/x", "sources/x.txt", "sources/x.yaml.bak",
		"sources/.hidden.yaml", "sources/sub/x.yaml", "sources//x.yaml",
		"sources/../evil.yaml", "sources/..", `sources\x.yaml`, "sources/a:b.yaml",
	}
	for _, n := range bad {
		if safeName(n) {
			t.Errorf("safeName(%q) = true, want false", n)
		}
	}
}
