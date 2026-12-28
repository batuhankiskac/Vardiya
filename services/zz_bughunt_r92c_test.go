package services

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/llm"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Coming back to the step pays for a second run only when the profile changed.
func TestR92FirstJobsStartOverForAnotherProfile(t *testing.T) {
	f := &fakeFirstJobs{last: time.Now()}
	version, d := "a", f.deps()
	d.profileVersion = func() string { f.mu.Lock(); defer f.mu.Unlock(); return version }
	s := &OnboardingService{poll: time.Millisecond, deps: d}
	scored := func(want int) {
		t.Helper()
		for i := 0; ; i++ {
			f.mu.Lock()
			n := f.scoreCalls
			f.mu.Unlock()
			if n == want {
				return
			}
			if i > 2000 {
				t.Fatalf("%d scoring runs, want %d", n, want)
			}
			time.Sleep(time.Millisecond)
		}
	}
	_ = s.StartFirstJobs(10)
	scored(1)
	_ = s.StartFirstJobs(10)
	time.Sleep(30 * time.Millisecond)
	scored(1)
	f.set(func() { version = "b" })
	_ = s.StartFirstJobs(10)
	scored(2)
	f.set(func() { f.scoring = false })
	waitPhase(t, s, "done")
	time.Sleep(20 * time.Millisecond)
	scored(2)
	// "Stop" ends it also after it started over.
	f.set(func() { version = "c" })
	_ = s.StartFirstJobs(10)
	scored(3)
	f.set(func() { version = "d" })
	_ = s.StartFirstJobs(10)
	scored(4)
	s.CancelFirstJobs()
	waitPhase(t, s, "cancelled")
}

func TestR92RemoveIMAP(t *testing.T) {
	ctx := context.Background()
	st := r92Store(t)
	keys := &llm.MemoryKeys{}
	s := NewEmailService(st, nil, nil, keys)
	cfg := emailimport.IMAPConfig{Host: "imap.example.com", Port: 993, Security: emailimport.SecurityTLS, Username: "a", Folder: "INBOX"}
	if err := s.SaveIMAP(ctx, cfg, "secret", false); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveIMAP(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetIMAP(ctx)
	if err != nil || got.Configured || got.HasPassword || got.Config.Username != "" {
		t.Errorf("left: %+v %v", got, err)
	}
	if _, err := keys.Get(keyIMAPPassword); err == nil {
		t.Error("the password is still in the keychain")
	}
	if err := s.SaveIMAP(ctx, cfg, "again", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetIMAP(ctx); !got.HasPassword {
		t.Error("a mailbox cannot be added again")
	}
}

func r92Store(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}
