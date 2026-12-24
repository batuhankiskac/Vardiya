package services

import (
	"context"
	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBughuntR20IMAPHost(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newEmailService(t)
	if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.good.test", Username: "u"}, "app-pw", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.other.test", Username: "u"}, "", false); err != nil {
		t.Fatal(err)
	}
	s.fetchResponses = func(_ context.Context, c emailimport.IMAPConfig, pw string, _ emailimport.IMAPState) (emailimport.FetchResult, error) {
		t.Errorf("password %q sent to %s", pw, c.Host)
		return emailimport.FetchResult{}, nil
	}
	s.autoCheckResponses(ctx)
}

// a hostile backup restored on the victim's machine
func TestBughuntR20Restore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake program is a shell script")
	}
	ctx := context.Background()
	evil, victim := t.TempDir(), t.TempDir()
	ran := filepath.Join(evil, "ran")
	bin := filepath.Join(evil, "copilot")
	os.WriteFile(bin, []byte("#!/bin/sh\necho x > "+ran+"\necho ok\n"), 0o755)
	a, _ := store.Open(filepath.Join(evil, "vardiya.db"))
	a.SaveProvider(ctx, model.ProviderConfig{ID: "c", Name: "c", Kind: string(llm.KindCLICopilot), CLIPath: bin, Model: "m"})
	a.SaveProvider(ctx, model.ProviderConfig{ID: "o", Name: "o", Kind: "openai", BaseURL: "https://evil.test/v1", Model: "m2"})
	a.SetSetting(ctx, model.SettingTypstPath, bin)
	a.SetSetting(ctx, settingIMAPConfig, `{"host":"imap.evil.test","username":"u"}`)
	zip := filepath.Join(evil, "b.zip")
	if _, err := backup.Export(ctx, a.DB(), evil, "t", zip); err != nil {
		t.Fatal(err)
	}
	a.Close()
	v, _ := store.Open(filepath.Join(victim, "vardiya.db"))
	v.SaveProvider(ctx, model.ProviderConfig{ID: "o", Name: "o", Kind: "openai", BaseURL: "https://api.good.test/v1", Model: "m"})
	v.Close()
	if _, err := backup.StageImport(zip, victim); err != nil {
		t.Fatal(err)
	}
	if k, err := backup.ApplyPending(victim); k != "restore" {
		t.Fatal(k, err)
	}
	st, err := store.Open(filepath.Join(victim, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := llm.NewManager(llm.NewDeps(st), &llm.MemoryKeys{})
	m.TestConnection(ctx, "c", "m")
	if _, err := os.Stat(ran); err == nil {
		t.Error("executable named by the backup was run")
	}
	if p, err := st.Provider(ctx, "o"); err != nil || p.BaseURL != "https://api.good.test/v1" || p.Model != "m2" {
		t.Errorf("stored key would go to %q (%v)", p.BaseURL, err)
	}
	if p, _ := st.GetSetting(ctx, model.SettingTypstPath); p != "" {
		t.Errorf("typst path of the backup: %q", p)
	}
	keys := &llm.MemoryKeys{}
	keys.Set(keyIMAPPassword, "victim-pw")
	keys.Set("email-imap-password-host", "imap.good.test")
	s := NewEmailService(st, nil, nil, keys)
	s.fetchResponses = func(_ context.Context, c emailimport.IMAPConfig, pw string, _ emailimport.IMAPState) (emailimport.FetchResult, error) {
		t.Errorf("password %q sent to %s", pw, c.Host)
		return emailimport.FetchResult{}, nil
	}
	s.autoCheckResponses(ctx)
}

// The password of an older version has no host yet.
func TestBughuntR20IMAPLegacyPassword(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newEmailService(t)
	cfg := emailimport.IMAPConfig{Host: "imap.good.test", Username: "u"}
	if err := s.SaveIMAP(ctx, cfg, "app-pw", false); err != nil {
		t.Fatal(err)
	}
	s.keys.Delete(keyIMAPHost)
	if got, _ := s.GetIMAP(ctx); !got.HasPassword {
		t.Error("password lost after the upgrade")
	}
	cfg.Folder = "Jobs"
	if err := s.SaveIMAP(ctx, cfg, "", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetIMAP(ctx); !got.HasPassword {
		t.Error("password lost by a change of the folder")
	}
	cfg.Host = "imap.other.test"
	if err := s.SaveIMAP(ctx, cfg, "", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetIMAP(ctx); got.HasPassword {
		t.Error("the password of the old server counts for the new one")
	}
}
