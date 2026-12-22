package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/update"
)

func r18cStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestR18CFailedCheckKeepsFoundRelease(t *testing.T) {
	down := false
	const page = "https://github.com/batuhankiskac/vardiya/releases/tag/v9.0.0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if down {
			w.WriteHeader(500)
			return
		}
		w.Write([]byte(`{"tag_name":"v9.0.0","name":"v9.0.0","html_url":"` + page + `"}`))
	}))
	defer srv.Close()
	s := NewUpdateService(r18cStore(t), "0.1.0")
	s.Endpoint = srv.URL
	opened := ""
	s.OpenURL = func(u string) error { opened = u; return nil }
	ctx := context.Background()
	if r := s.Check(ctx); r.Status != update.StatusAvailable {
		t.Fatalf("setup: %+v", r)
	}
	if err := s.OpenRelease(); err != nil {
		t.Fatal(err)
	}
	opened, down = "", true
	s.Check(ctx)
	if err := s.OpenRelease(); err != nil || opened != page {
		t.Errorf("open release after a failed check: err=%v opened=%q", err, opened)
	}
}
