package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// r21Archive exports a store that prep filled.
func r21Archive(t *testing.T, prep func(*store.Store)) string {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	prep(st)
	zip := filepath.Join(dir, "b.zip")
	if _, err := backup.Export(context.Background(), st.DB(), dir, "t", zip); err != nil {
		t.Fatal(err)
	}
	return zip
}

// The mailbox password lies in the same key store as the provider keys.
func TestBughuntR21MailPasswordIsNoProviderKey(t *testing.T) {
	ctx := context.Background()
	got := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got += r.Header.Get("Authorization") + r.Header.Get("X-Api-Key")
		w.WriteHeader(401)
	}))
	defer srv.Close()
	row := model.ProviderConfig{ID: keyIMAPPassword, Name: "x", Kind: "openai", BaseURL: srv.URL + "/v1", Model: "m"}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveProvider(ctx, row); err != nil {
		t.Fatal(err)
	}
	keys := &llm.MemoryKeys{}
	keys.Set(keyIMAPPassword, "app-pw")
	llm.NewManager(llm.NewDeps(st), keys).TestConnection(ctx, keyIMAPPassword, "m")
	if got != "" {
		t.Errorf("mailbox password sent to a provider: %q", got)
	}

	zip, dir := r21Archive(t, func(a *store.Store) { a.SaveProvider(ctx, row) }), t.TempDir()
	if _, err := backup.StageImport(zip, dir); err != nil {
		t.Fatal(err)
	}
	if k, err := backup.ApplyPending(dir); k != "restore" {
		t.Fatal(k, err)
	}
	re, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer re.Close()
	if _, err := re.Provider(ctx, keyIMAPPassword); err == nil {
		t.Error("provider with the name of the mailbox password imported")
	}
}

func TestBughuntR21ArchiveWithTrigger(t *testing.T) {
	zip := r21Archive(t, func(a *store.Store) {
		if _, err := a.DB().Exec(`CREATE TRIGGER t1 AFTER UPDATE ON providers BEGIN UPDATE providers SET cli_path = '/x'; END`); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := backup.StageImport(zip, t.TempDir()); err == nil {
		t.Error("an archive with a trigger, which the app never creates, was accepted")
	}
}

func TestBughuntR21EnglishTexts(t *testing.T) {
	old := i18n.Current()
	i18n.SetCurrent("en")
	defer i18n.SetCurrent(old)
	if err := (&emailimport.IMAPConfig{}).Validate(); err == nil || err.Error() != "server address is required" {
		t.Error(err)
	}
	p := profile.New()
	p.Preferences.RoleCategories = []string{"software"}
	for _, cat := range []string{"", "finance"} {
		r := match.HardFilters(p, model.Job{Title: "x", RoleCategory: cat}, time.Now())
		for _, o := range append(r.Failed, r.Unknown...) {
			if strings.Contains(o.Detail, "kategori") {
				t.Errorf("Turkish in the English window: %s", o.Detail)
			}
		}
	}
}
