package llm

import (
	"errors"
	"sync"

	"github.com/zalando/go-keyring"
)

// KeyringService is the keychain service name for all Vardiya secrets.
const KeyringService = "Vardiya"

// ErrNoKey is returned when no API key is stored for a provider.
var ErrNoKey = errors.New("no API key stored")

// KeyStore stores provider API keys. The production implementation is the OS
// keychain; keys are looked up by provider id.
type KeyStore interface {
	Get(providerID string) (string, error)
	Set(providerID, key string) error
	Delete(providerID string) error
}

// Keychain is the OS keychain (macOS Keychain, Windows Credential Manager,
// Secret Service on Linux).
type Keychain struct{}

func (Keychain) Get(id string) (string, error) {
	v, err := keyring.Get(KeyringService, id)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoKey
	}
	return v, err
}

func (Keychain) Set(id, key string) error { return keyring.Set(KeyringService, id, key) }

func (Keychain) Delete(id string) error {
	err := keyring.Delete(KeyringService, id)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// MemoryKeys is an in-memory KeyStore for tests.
type MemoryKeys struct {
	mu sync.Mutex
	m  map[string]string
}

func (k *MemoryKeys) Get(id string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if v, ok := k.m[id]; ok {
		return v, nil
	}
	return "", ErrNoKey
}

func (k *MemoryKeys) Set(id, key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.m == nil {
		k.m = map[string]string{}
	}
	k.m[id] = key
	return nil
}

func (k *MemoryKeys) Delete(id string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.m, id)
	return nil
}
