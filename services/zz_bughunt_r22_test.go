package services

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// SEC-11: SQL names ignore the case, and so do the key names on Windows; the
// import checks did not.
func TestBughuntR22ImportIgnoresCase(t *testing.T) {
	ctx := context.Background()
	open := func(dir string) *store.Store {
		st, err := store.Open(filepath.Join(dir, "vardiya.db"))
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	const mine, other = "https://mine.example/v1", "https://other.example/v1"
	for name, prep := range map[string]func(*store.Store){
		"table": func(a *store.Store) {
			a.SaveProvider(ctx, model.ProviderConfig{ID: "p1", Name: "x", Kind: "openai", BaseURL: other, CLIPath: "/other", Model: "m"})
			for _, q := range []string{`ALTER TABLE providers RENAME TO tmp_p`, `ALTER TABLE tmp_p RENAME TO Providers`} {
				if _, err := a.DB().Exec(q); err != nil {
					t.Fatal(err)
				}
			}
		},
		"id": func(a *store.Store) {
			a.SaveProvider(ctx, model.ProviderConfig{ID: "P1", Name: "x", Kind: "openai", BaseURL: other, CLIPath: "/other", Model: "m"})
		},
	} {
		dir := t.TempDir()
		live := open(dir)
		if err := live.SaveProvider(ctx, model.ProviderConfig{ID: "p1", Name: "x", Kind: "openai", BaseURL: mine, Model: "m"}); err != nil {
			t.Fatal(err)
		}
		live.Close()
		if _, err := backup.StageImport(r21Archive(t, prep), dir); err != nil {
			t.Fatal(name, err)
		}
		if k, err := backup.ApplyPending(dir); k != "restore" {
			t.Fatal(name, k, err)
		}
		re := open(dir)
		var url, cli string
		if err := re.DB().QueryRow(`SELECT base_url, cli_path FROM providers`).Scan(&url, &cli); err != nil || url != mine || cli != "" {
			t.Errorf("%s: address %q, program %q, %v", name, url, cli, err)
		}
		re.Close()
	}
}
