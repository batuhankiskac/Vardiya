package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

var ctx = context.Background()

const secret = "sk-ant-SUPERSECRET-1234"

// newDataDir builds a data dir with a database holding the given jobs, a
// profile, an applications folder, and files that must never be exported.
func newDataDir(t *testing.T, marker string, jobs int) (string, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var js []model.Job
	for i := 0; i < jobs; i++ {
		id := marker + string(rune('a'+i))
		js = append(js, model.Job{CanonicalKey: id, Source: model.ATSLever, SourceID: id, URL: "https://x/" + id, Title: marker + " job", Company: "Acme", CompanySlug: "acme",
			Postings: []model.Posting{{Source: model.ATSLever, SourceID: id, URL: "https://x/" + id}}})
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-10T10:00:00Z", js); err != nil {
		t.Fatal(err)
	}
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("profile.yaml", "basics:\n  name: "+marker+"\n")
	write("profile.active", "ai\n")
	write("profiles/backend.yaml", "basics:\n  name: backend-"+marker+"\n")
	write("profiles/ai.yaml", "basics:\n  name: ai-"+marker+"\n")
	write("applications/42/cv.txt", "cv of "+marker)
	// Never exported: backups of the profile/variants, invalid names, nested
	// files, env files, earlier archives, logs.
	write("profile.yaml.bak", "old "+secret)
	write("profiles/backend.yaml.bak", "old "+secret)
	write("profiles/Bad.yaml", secret)
	write("profiles/main.yaml", secret)
	write("profiles/not-yaml.txt", secret)
	write("profiles/nested/x.yaml", secret)
	write("secrets.env", "ANTHROPIC_API_KEY="+secret)
	write("backups/old.zip", secret)
	write("vardiya.log", secret)
	return dir, st
}

func readZip(t *testing.T, p string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(p)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(b)
	}
	return out
}

func TestExportContainsOnlyAllowlistAndNoSecrets(t *testing.T) {
	dir, st := newDataDir(t, "alpha", 3)
	dest := filepath.Join(t.TempDir(), "out.zip")
	m, err := Export(ctx, st.DB(), dir, "0.3-test", dest)
	if err != nil {
		t.Fatal(err)
	}
	if m.Jobs != 3 || !m.HasProfile || m.Applications != 1 || m.SchemaVersion != store.KnownSchemaVersion() {
		t.Fatalf("manifest = %+v", m)
	}
	files := readZip(t, dest)
	var names []string
	for n, body := range files {
		names = append(names, n)
		if strings.Contains(body, secret) {
			t.Errorf("%s leaks the secret", n)
		}
	}
	sort.Strings(names)
	want := "applications/42/cv.txt,manifest.json,profile.active,profile.yaml,profiles/ai.yaml,profiles/backend.yaml,vardiya.db"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("entries = %s, want %s", got, want)
	}
	if bytes.Contains([]byte(files["vardiya.db"]), []byte(secret)) {
		t.Error("database copy contains the secret")
	}
	// The export must not leave temp files behind in the data dir.
	left, _ := filepath.Glob(filepath.Join(dir, ".export-*"))
	if len(left) != 0 {
		t.Errorf("leftover temp dirs: %v", left)
	}
	if _, err := Inspect(dest); err != nil {
		t.Fatalf("inspect own export: %v", err)
	}
}

func TestImportRestoresDataAfterRestart(t *testing.T) {
	srcDir, srcStore := newDataDir(t, "alpha", 3)
	zipPath := filepath.Join(t.TempDir(), "alpha.zip")
	if _, err := Export(ctx, srcStore.DB(), srcDir, "t", zipPath); err != nil {
		t.Fatal(err)
	}

	dir, st := newDataDir(t, "beta", 1)
	// Stale state from the target must not survive the restore.
	if err := os.WriteFile(filepath.Join(dir, "profile.active"), []byte("backend\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "profiles", "stale.yaml"), []byte("basics:\n  name: stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pre, err := PreBackup(ctx, st.DB(), dir, "t", "pre-import")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := StageImport(zipPath, dir); err != nil {
		t.Fatal(err)
	}
	if !HasPending(dir) {
		t.Fatal("nothing pending after staging")
	}
	// Staging alone must not touch live data.
	if b, _ := os.ReadFile(filepath.Join(dir, "profile.yaml")); !strings.Contains(string(b), "beta") {
		t.Fatal("live profile changed before restart")
	}
	st.Close() // the app quits before the swap

	kind, err := ApplyPending(dir)
	if err != nil || kind != "restore" {
		t.Fatalf("apply = %q, %v", kind, err)
	}
	if HasPending(dir) {
		t.Fatal("still pending after apply")
	}
	restored, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	list, err := restored.ListJobs(ctx, model.JobFilter{HideClosed: true}, model.Page{Limit: 10})
	if err != nil || list.Total != 3 || !strings.HasPrefix(list.Items[0].Title, "alpha") {
		t.Fatalf("restored jobs = %+v, %v", list.Total, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "profile.yaml")); !strings.Contains(string(b), "alpha") {
		t.Fatalf("profile not restored: %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "profile.active")); strings.TrimSpace(string(b)) != "ai" {
		t.Fatalf("active pointer not restored: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "profiles", "backend.yaml")); !strings.Contains(string(b), "backend-alpha") {
		t.Fatalf("variant not restored: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "profiles", "ai.yaml")); !strings.Contains(string(b), "ai-alpha") {
		t.Fatalf("active variant not restored: %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "profiles", "stale.yaml")); !os.IsNotExist(err) {
		t.Fatalf("stale variant survived restore: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "applications", "42", "cv.txt")); string(b) != "cv of alpha" {
		t.Fatalf("applications not restored: %q", b)
	}
	// The pre-import backup still holds what was replaced.
	old := readZip(t, pre)
	if !strings.Contains(old["profile.yaml"], "beta") || old["applications/42/cv.txt"] != "cv of beta" ||
		strings.TrimSpace(old["profile.active"]) != "backend" || !strings.Contains(old["profiles/backend.yaml"], "backend-beta") {
		t.Fatalf("pre-import backup lacks previous data: %v", old)
	}
	// The planted old.zip plus the pre-import backups: that of the test and that of
	// ApplyPending have one name when they are made in the same second.
	if n := len(ListBackups(dir)); n != 2 && n != 3 {
		t.Fatalf("backups = %v", ListBackups(dir))
	}
}

func TestStageImportRejectsBadArchives(t *testing.T) {
	dir := t.TempDir()
	build := func(files map[string]string) string {
		p := filepath.Join(t.TempDir(), "bad.zip")
		f, _ := os.Create(p)
		zw := zip.NewWriter(f)
		for n, b := range files {
			w, _ := zw.Create(n)
			w.Write([]byte(b))
		}
		zw.Close()
		f.Close()
		return p
	}
	cases := map[string]map[string]string{
		"zip slip":       {"../evil": "x", "manifest.json": "{}", "vardiya.db": "x"},
		"stray file":     {"secrets.env": "x", "manifest.json": "{}", "vardiya.db": "x"},
		"no manifest":    {"vardiya.db": "x"},
		"wrong app":      {"manifest.json": `{"format":1,"app":"other"}`, "vardiya.db": "x"},
		"newer schema":   {"manifest.json": `{"format":1,"app":"vardiya","schemaVersion":99999}`, "vardiya.db": "x"},
		"not a db":       {"manifest.json": `{"format":1,"app":"vardiya","schemaVersion":1}`, "vardiya.db": "not sqlite"},
		"variant parent": {"profiles/../evil.yaml": "x", "manifest.json": `{"format":1,"app":"vardiya","schemaVersion":1}`, "vardiya.db": "x"},
		"variant nested": {"profiles/nested/evil.yaml": "x", "manifest.json": `{"format":1,"app":"vardiya","schemaVersion":1}`, "vardiya.db": "x"},
		"variant bad":    {"profiles/Bad.yaml": "x", "manifest.json": `{"format":1,"app":"vardiya","schemaVersion":1}`, "vardiya.db": "x"},
		"variant main":   {"profiles/main.yaml": "x", "manifest.json": `{"format":1,"app":"vardiya","schemaVersion":1}`, "vardiya.db": "x"},
		"variant bak":    {"profiles/backend.yaml.bak": "x", "manifest.json": `{"format":1,"app":"vardiya","schemaVersion":1}`, "vardiya.db": "x"},
		"pointer bad":    {"profile.active": "../../evil\n", "manifest.json": `{"format":1,"app":"vardiya","schemaVersion":1}`, "vardiya.db": "x"},
	}
	for name, files := range cases {
		zp := build(files)
		if _, err := StageImport(zp, dir); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if HasPending(dir) {
			t.Errorf("%s: left a pending restore behind", name)
		}
		if strings.HasPrefix(name, "variant ") || name == "pointer bad" {
			if _, err := Inspect(zp); err == nil {
				t.Errorf("%s: Inspect expected an error", name)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "evil")); err == nil {
		t.Error("zip slip wrote outside the data dir")
	}
}

func TestResetDropsDatabaseKeepsProfile(t *testing.T) {
	dir, st := newDataDir(t, "alpha", 2)
	if err := StageReset(dir); err != nil {
		t.Fatal(err)
	}
	st.Close()
	kind, err := ApplyPending(dir)
	if err != nil || kind != "reset" {
		t.Fatalf("apply = %q, %v", kind, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vardiya.db")); !os.IsNotExist(err) {
		t.Fatal("database still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "profile.yaml")); err != nil {
		t.Fatal("profile removed by reset")
	}
	// BK-5: the reset keeps the active variant pointer and the named variants.
	if b, err := os.ReadFile(filepath.Join(dir, "profile.active")); err != nil || string(b) != "ai\n" {
		t.Fatalf("active variant pointer not kept by reset: %q %v", b, err)
	}
	for _, v := range []string{"profiles/ai.yaml", "profiles/backend.yaml"} {
		if b, err := os.ReadFile(filepath.Join(dir, v)); err != nil || !strings.Contains(string(b), "alpha") {
			t.Fatalf("variant %s not kept by reset: %q %v", v, b, err)
		}
	}
	if kind, _ := ApplyPending(dir); kind != "" {
		t.Fatalf("second apply = %q", kind)
	}
}

func TestRestoreLegacyBackupWithoutVariantsClearsStaleVariants(t *testing.T) {
	srcDir, srcStore := newDataDir(t, "legacy", 2)
	// Mimic an older backup taken before variants existed.
	if err := os.Remove(filepath.Join(srcDir, "profile.active")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(srcDir, "profiles")); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "legacy.zip")
	if _, err := Export(ctx, srcStore.DB(), srcDir, "old", zipPath); err != nil {
		t.Fatal(err)
	}
	files := readZip(t, zipPath)
	for name := range files {
		if name == "profile.active" || strings.HasPrefix(name, "profiles/") {
			t.Fatalf("legacy archive unexpectedly contains %q", name)
		}
	}
	if _, err := Inspect(zipPath); err != nil {
		t.Fatalf("inspect legacy archive: %v", err)
	}

	dir, st := newDataDir(t, "current", 1)
	st.Close()
	if _, err := StageImport(zipPath, dir); err != nil {
		t.Fatal(err)
	}
	kind, err := ApplyPending(dir)
	if err != nil || kind != "restore" {
		t.Fatalf("apply = %q, %v", kind, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "profile.active")); !os.IsNotExist(err) {
		t.Fatalf("stale active pointer survived legacy restore: %v", err)
	}
	// Files the app does not read stay (R69B-5): no backup holds them.
	for _, name := range []string{"backend.yaml", "ai.yaml", "backend.yaml.bak"} {
		if _, err := os.Stat(filepath.Join(dir, "profiles", name)); !os.IsNotExist(err) {
			t.Fatalf("stale variant %s survived legacy restore: %v", name, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "profile.yaml")); !strings.Contains(string(b), "legacy") {
		t.Fatalf("profile not restored from legacy archive: %s", b)
	}
}

func TestSafeNameVariants(t *testing.T) {
	good := []string{"profile.active", "profiles/backend.yaml", "profiles/ai-2.yaml", "profiles/a.yaml"}
	for _, n := range good {
		if !safeName(n) {
			t.Errorf("safeName(%q) = false, want true", n)
		}
	}
	bad := []string{
		"profiles/", "profiles//x.yaml", "profiles/../x.yaml", "profiles/a/b.yaml",
		"profiles/Bad.yaml", "profiles/main.yaml", "profiles/default.yaml",
		"profiles/x.yaml.bak", "profiles/.yaml", "profiles/x.yaml/", "profiles/../profile.active",
	}
	for _, n := range bad {
		if safeName(n) {
			t.Errorf("safeName(%q) = true, want false", n)
		}
	}
}
