package llm

import (
	"context"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// This file defines the persistence surface of the Manager as small ports
// owned by this package (the consumer), not by the infrastructure. The
// production adapter is *store.Store, which satisfies every port
// structurally; the Manager never imports internal/store, so a schema change
// in the store cannot break this package's build.
//
// The ports deliberately say nothing about tables or columns: they are
// behavior contracts. Sentinel identity is shared through the bottom package
// (model.ErrNotFound, model.ErrNoSetting), so neither side imports the other.

// ProviderStore reads one configured provider. It returns model.ErrNotFound
// (wrapped or direct) when the id is unknown.
type ProviderStore interface {
	Provider(ctx context.Context, id string) (model.ProviderConfig, error)
}

// ConfigStore reads and writes the small key/value settings the Manager owns
// (the routing.* keys). A missing key is reported as model.ErrNoSetting.
type ConfigStore interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

// Cache stores paid answers so the same question is never paid twice.
// CacheGet reports ok=false (not an error) on a miss; CachePut keeps the task
// name alongside the body for inspection. Keys come from CacheKey.
type Cache interface {
	CacheGet(ctx context.Context, key string) (body string, ok bool, err error)
	CachePut(ctx context.Context, key, task, body string) error
}

// UsageLog appends one usage record. The Manager treats it as fire-and-forget:
// a logging failure never fails the call it describes.
type UsageLog interface {
	LogUsage(ctx context.Context, u model.UsageRecord) error
}

// Deps is the full persistence surface of the Manager, grouped for the
// constructor. Fields are small ports so a test can fake exactly one aspect
// (e.g. only the Cache) and leave the rest to a real or fake backend.
type Deps struct {
	Providers ProviderStore
	Config    ConfigStore
	Cache     Cache
	Usage     UsageLog
}

// Backend is the composite of all four ports. The production *store.Store
// satisfies it, which lets the composition root wrap one value with NewDeps
// instead of naming four fields at every call site.
type Backend interface {
	ProviderStore
	ConfigStore
	Cache
	UsageLog
}

// NewDeps builds Deps from a single backend that implements all four ports
// (the usual case: *store.Store at the composition root and in tests).
func NewDeps(b Backend) Deps {
	return Deps{Providers: b, Config: b, Cache: b, Usage: b}
}
