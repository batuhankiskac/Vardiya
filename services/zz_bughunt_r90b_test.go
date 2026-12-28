package services

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// "Reset the database" deletes the providers. DECISION: their API keys stay in the keychain,
// so that the backup made before the reset works again; the reset dialog says so.
func TestBughuntR90BResetKeepsTheKeys(t *testing.T) {
	keyring.MockInit()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	keys := llm.Keychain{}
	set := NewSettingsService(st, llm.NewManager(llm.NewDeps(st), keys))
	add := func(name string) string {
		p, err := set.SaveProvider(ctx, model.ProviderConfig{Name: name, Kind: "openai", BaseURL: "https://llm.example/v1", Model: "m"}, "sk-"+name)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	stored := func(id string) bool {
		_, err := keys.Get(id)
		if err != nil && !errors.Is(err, llm.ErrNoKey) {
			t.Fatal(err)
		}
		return err == nil
	}
	gone, kept := add("deleted"), add("kept")
	if err := set.DeleteProvider(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if stored(gone) || !stored(kept) {
		t.Fatal("control: deleting a provider removes its key and no other")
	}
	data := NewDataService(st, dir, "test")
	if _, err := data.ResetDB(ctx); err != nil {
		t.Fatal(err)
	}
	if err := data.CancelPending(); err != nil {
		t.Fatal(err)
	}
	if !stored(kept) {
		t.Fatal("control: a reset that was taken back keeps the key")
	}
	if _, err := data.ResetDB(ctx); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if kind, err := backup.ApplyPending(dir); err != nil || kind != "reset" {
		t.Fatal(kind, err)
	}
	st, err = store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if ps, err := st.Providers(ctx); err != nil || len(ps) != 0 {
		t.Fatal("control: the reset deletes the providers", ps, err)
	}
	if !stored(kept) {
		t.Error("the key is gone, the backup made before the reset would not work")
	}
}

// Boards write one employer with and without its legal form. The app takes "Acme" and
// "Acme A.Ş." for one employer when it looks for duplicates and reads mails
// (quality.CompanyName), but not for the watchlist and the notes.
func TestBughuntR90BLegalFormIsOneEmployer(t *testing.T) {
	ctx := context.Background()
	for name, want := range map[string]int{
		"ACME": 1, "Acme Foods": 0, "Acme Holding": 0, // controls: capitals, other companies
		"Acme A.Ş.": 1, "Acme Anonim Şirketi": 1, "Acme Ltd. Şti.": 1, "Acme GmbH": 1,
	} {
		st := openWatchStore(t)
		s := NewSourceService(st, nil, nil)
		var sent int
		s.Notify = func(_, _, _ string) error { sent++; return nil }
		first := watchTestJob("acme", "Old Role")
		if _, _, err := st.UpsertJobs(ctx, "2026-12-01T00:00:00Z", []model.Job{first}); err != nil {
			t.Fatal(err)
		}
		if err := s.WatchCompany(ctx, "acme", "Acme"); err != nil {
			t.Fatal(err)
		}
		if err := st.SetCompanyNotes(ctx, "acme", "spoke to Ada"); err != nil {
			t.Fatal(err)
		}
		job := watchTestJob("other-board", "New Role")
		job.Company = name
		since := model.FormatTime(time.Now().Add(-time.Hour))
		ids, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), []model.Job{job})
		if err != nil {
			t.Fatal(err)
		}
		s.notifyWatchedJobs(ctx, since)
		if sent != want {
			t.Errorf("Acme is followed, a new job of %q: %d notices, want %d", name, sent, want)
		}
		j, err := st.GetJob(ctx, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		note, err := st.CompanyNotes(ctx, st.EmployerKey(ctx, j))
		if err != nil {
			t.Fatal(err)
		}
		if (note != "") != (want == 1) {
			t.Errorf("the note on Acme at a job of %q: %q", name, note)
		}
	}
}
