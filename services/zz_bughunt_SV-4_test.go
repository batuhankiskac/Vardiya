package services

import (
	"context"
	"errors"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// bughuntSV4Keys is a llm.KeyStore (the OS keychain seam) whose Delete can be
// made to fail, simulating a keychain that refuses the deletion.
type bughuntSV4Keys struct {
	llm.MemoryKeys
	failDelete bool
}

func (k *bughuntSV4Keys) Delete(id string) error {
	if k.failDelete {
		return errors.New("keychain is locked")
	}
	return k.MemoryKeys.Delete(id)
}

// SV-4 (services/settings.go:173) claims DeleteProvider swallows the keychain
// delete error with `_ =`: the UI reports "deleted" while the API key is
// still stored in the keychain.
//
// Correct behavior: when the API key cannot be removed from the keychain,
// DeleteProvider must report the failure — it must not return success while
// the secret is still stored.
func TestBughuntSV4(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	keys := &bughuntSV4Keys{}
	m := llm.NewManager(llm.NewDeps(st), keys)
	s := NewSettingsService(st, m)

	saved, err := s.SaveProvider(ctx, model.ProviderConfig{
		Name: "Prov", Kind: string(llm.KindOpenAI), BaseURL: "https://api.example.com/v1", Model: "m",
	}, "secret-key")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if v, err := keys.Get(saved.ID); err != nil || v != "secret-key" {
		t.Fatalf("key not stored: %q %v", v, err)
	}

	// The keychain now refuses deletions.
	keys.failDelete = true
	err = s.DeleteProvider(ctx, saved.ID)

	// Correct behavior: the keychain failure is surfaced to the UI.
	if err == nil {
		t.Errorf("DeleteProvider returned nil although the keychain delete failed")
	}
	// Evidence: the secret is still in the keychain after the "successful" delete.
	if v, kerr := keys.Get(saved.ID); kerr == nil {
		t.Logf("API key %q is still in the keychain after DeleteProvider reported success", v)
	}
}
