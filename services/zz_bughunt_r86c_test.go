package services

import (
	"net"
	"strconv"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/llm"
)

// The port of the extension link is busy: it is tried again, but not once the link is off.
func TestR86ClipPortBusy(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, p, _ := net.SplitHostPort(l.Addr().String())
	_, st, _, _ := newVariantProfileService(t)
	s := NewClipService(st, nil, &llm.MemoryKeys{})
	s.port, _ = strconv.Atoi(p)
	defer s.ServiceShutdown()
	want := func(step string, running, failed bool) {
		t.Helper()
		if got, err := s.Status(t.Context()); err != nil || got.Running != running || (got.Error != "") != failed {
			t.Errorf("%s: %+v %v", step, got, err)
		}
	}
	if _, err := s.SetEnabled(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	want("busy", false, true)
	want("still busy", false, true)
	if _, err := s.SetEnabled(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	l.Close()
	want("switched off", false, false)
	if s.retry != nil {
		t.Error("tries again although it is off")
	}
	if l, err = net.Listen("tcp", "127.0.0.1:"+p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetEnabled(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	l.Close()
	want("free again", true, false)
	want("stays", true, false)
}
