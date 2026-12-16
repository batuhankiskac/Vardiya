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
	write("applications/42/cv.txt", "cv of "+marker)
	// Never exported: backups of the profile, env files, earlier archives, logs.
	write("profile.yaml.bak", "old "+secret)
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
	want := "applications/42/cv.txt,manifest.json,profile.yaml,vardiya.db"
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
	if b, _ := os.ReadFile(filepath.Join(dir, "applications", "42", "cv.txt")); string(b) != "cv of alpha" {
		t.Fatalf("applications not restored: %q", b)
	}
	// The pre-import backup still holds what was replaced.
	old := readZip(t, pre)
	if !strings.Contains(old["profile.yaml"], "beta") || old["applications/42/cv.txt"] != "cv of beta" {
		t.Fatalf("pre-import backup lacks previous data: %v", old)
	}
	if len(ListBackups(dir)) != 2 { // the planted old.zip plus the pre-import backup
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
		"zip slip":     {"../evil": "x", "manifest.json": "{}", "vardiya.db": "x"},
		"stray file":   {"secrets.env": "x", "manifest.json": "{}", "vardiya.db": "x"},
		"no manifest":  {"vardiya.db": "x"},
		"wrong app":    {"manifest.json": `{"format":1,"app":"other"}`, "vardiya.db": "x"},
		"newer schema": {"manifest.json": `{"format":1,"app":"vardiya","schemaVersion":99999}`, "vardiya.db": "x"},
		"not a db":     {"manifest.json": `{"format":1,"app":"vardiya","schemaVersion":1}`, "vardiya.db": "not sqlite"},
	}
	for name, files := range cases {
		if _, err := StageImport(build(files), dir); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if HasPending(dir) {
			t.Errorf("%s: left a pending restore behind", name)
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
	if kind, _ := ApplyPending(dir); kind != "" {
		t.Fatalf("second apply = %q", kind)
	}
}
