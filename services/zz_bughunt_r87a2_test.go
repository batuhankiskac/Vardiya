package services

import (
	"errors"
	"net"
	"strconv"
	"sync"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type r87keys struct {
	llm.MemoryKeys
	mu   sync.Mutex
	fail bool
}

func (k *r87keys) Get(s string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fail {
		return "", errors.New("keychain locked")
	}
	return k.MemoryKeys.Get(s)
}

func TestR87AClip(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, p, _ := net.SplitHostPort(l.Addr().String())
	_, st, _, _ := newVariantProfileService(t)
	k := &r87keys{}
	s := NewClipService(st, nil, k)
	s.port, _ = strconv.Atoi(p)
	if _, err := s.SetEnabled(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	old, _ := s.Token()
	if g, err := s.NewToken(t.Context()); err != nil || g.Running || g.Error == "" {
		t.Error("busy", g, err)
	}
	if n, _ := s.Token(); n == old {
		t.Error("token not renewed")
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { _, _ = s.Status(t.Context()) })
	}
	l.Close()
	wg.Wait()
	if g, _ := s.Status(t.Context()); !g.Running {
		t.Error("free", g)
	}
	_ = s.ServiceShutdown()
	if s.retry != nil {
		t.Error("retry after shutdown")
	}
	if l, err = net.Listen("tcp", "127.0.0.1:"+p); err != nil {
		t.Fatal("port held after shutdown", err)
	}
	_ = s.ServiceStartup(t.Context(), application.ServiceOptions{})
	k.fail = true
	l.Close()
	g, _ := s.Status(t.Context())
	t.Log("keychain fails during a retry:", g)
	k.fail = false
	g, _ = s.Status(t.Context())
	t.Log("keychain is back:", g)
	if !g.Running {
		t.Error("does not try again after a keychain error in a retry")
	}
	_ = s.ServiceShutdown()
}
