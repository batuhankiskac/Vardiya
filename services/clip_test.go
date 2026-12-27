package services

import (
	"context"
	"errors"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/pipeline"
)

type brokenKeys struct{ llm.MemoryKeys }

func (*brokenKeys) Get(string) (string, error) { return "", errors.New("locked") }

func TestClipService(t *testing.T) {
	ctx := context.Background()
	st := openWatchStore(t)
	keys := &llm.MemoryKeys{}
	s := NewClipService(st, pipeline.New(st, nil), keys)
	s.port = 0
	defer s.ServiceShutdown()
	if err := s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Status(ctx); err != nil || got.Enabled || got.Running {
		t.Fatalf("must be off at first: %+v %v", got, err)
	}
	if got, err := s.SetEnabled(ctx, true); err != nil || !got.Running {
		t.Fatalf("on: %+v %v", got, err)
	}
	old, err := s.Token()
	if err != nil || len(old) != 32 {
		t.Fatalf("token %q %v", old, err)
	}
	if got, err := s.NewToken(ctx); err != nil || !got.Running {
		t.Fatalf("renew: %+v %v", got, err)
	}
	if tok, _ := s.Token(); tok == old {
		t.Error("the token did not change")
	}
	// The next start of the app listens again with the same token.
	next := NewClipService(st, pipeline.New(st, nil), keys)
	next.port = 0
	defer next.ServiceShutdown()
	if err := next.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := next.Status(ctx); !got.Running {
		t.Errorf("after a restart: %+v", got)
	}
	if got, err := s.SetEnabled(ctx, false); err != nil || got.Enabled || got.Running {
		t.Errorf("off: %+v %v", got, err)
	}
}

// A keychain that cannot be read is reported; the app does not listen without a token.
func TestClipServiceWithoutKeychain(t *testing.T) {
	st := openWatchStore(t)
	s := NewClipService(st, pipeline.New(st, nil), &brokenKeys{})
	s.port = 0
	got, err := s.SetEnabled(context.Background(), true)
	if err != nil || got.Running || got.Error == "" {
		t.Errorf("%+v %v", got, err)
	}
}
