package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/llm"
)

// A role added ("Back", "Continue") while the run collects is searched for, whichever fetch it is.
func TestR93ARoleAddedWhileCollecting(t *testing.T) {
	for _, c := range []struct {
		name  string
		delta bool // the fetch running is that of the new sources, behind the fetch of the first launch
	}{{"the full fetch (control)", false}, {"the fetch of the new sources", true}} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeFirstJobs{}
			d := f.deps()
			running := make(chan struct{})
			first := true
			searched, saved := "", "nurse"
			fetch := func() (<-chan struct{}, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				if searched == saved {
					return nil, nil
				}
				searched = saved
				if first {
					first = false
					return running, nil
				}
				return nil, nil
			}
			if c.delta {
				f.last = time.Now()
			}
			d.startFullFetch = func(context.Context) (<-chan struct{}, error) { return fetch() }
			d.fetchNewPackSources = func(context.Context) (<-chan struct{}, error) { return fetch() }
			s := &OnboardingService{deps: d, poll: time.Millisecond}
			_ = s.StartFirstJobs(10)
			for i := 0; i < 2000; i++ {
				f.mu.Lock()
				ok := !first
				f.mu.Unlock()
				if ok {
					break
				}
				time.Sleep(time.Millisecond)
			}
			f.set(func() { saved = "nurse, midwife" })
			_ = s.StartFirstJobs(10)
			close(running)
			waitPhase(t, s, "score")
			f.set(func() {
				if searched != saved {
					t.Errorf("scoring begins, searched for %q, the profile says %q", searched, saved)
				}
				f.scoring = false
			})
			waitPhase(t, s, "done")
		})
	}
}

// While another run holds the engine, the scoring that begins behind it reads the new
// profile already: it need not be stopped and paid for again.
func TestR93AQueuedRunIsNotPaidTwice(t *testing.T) {
	for _, change := range []bool{false, true} {
		f := &fakeFirstJobs{last: time.Now(), scoring: true, busyFor: 1} // autopilot
		version, d := "a", f.deps()
		started := 0
		inner := d.startScoring
		d.startScoring = func(ctx context.Context, n int) (int, error) {
			k, err := inner(ctx, n)
			if err == nil {
				started++
			}
			return k, err
		}
		d.profileVersion = func() string { f.mu.Lock(); defer f.mu.Unlock(); return version }
		s := &OnboardingService{deps: d, poll: time.Millisecond}
		_ = s.StartFirstJobs(10)
		waitPhase(t, s, "score")
		time.Sleep(20 * time.Millisecond)
		if change {
			f.set(func() { version = "b" })
			_ = s.StartFirstJobs(10)
		}
		f.set(func() { f.scoring = false })
		time.Sleep(60 * time.Millisecond)
		s.mu.Lock()
		if started != 1 {
			t.Errorf("profile changed %v: %d scoring runs, want 1", change, started)
		}
		s.mu.Unlock()
		f.set(func() { f.scoring = false })
		waitPhase(t, s, "done")
	}
}

type r93Keys struct {
	*llm.MemoryKeys
	refuse string
}

func (k r93Keys) Delete(id string) error {
	if id == k.refuse {
		return errors.New("keychain locked")
	}
	return k.MemoryKeys.Delete(id)
}

// "When the keychain refuses, nothing has changed."
func TestR93ARemoveRefusedByTheKeychain(t *testing.T) {
	for _, id := range []string{keyIMAPPassword, keyIMAPHost} { // the first is a control
		ctx := context.Background()
		s := NewEmailService(r92Store(t), nil, nil, r93Keys{&llm.MemoryKeys{}, id})
		cfg := emailimport.IMAPConfig{Host: "imap.example.com", Port: 993, Security: emailimport.SecurityTLS, Username: "a", Folder: "INBOX"}
		if err := s.SaveIMAP(ctx, cfg, "secret", false); err != nil {
			t.Fatal(err)
		}
		if err := s.RemoveIMAP(ctx); err == nil {
			t.Fatal("no error")
		}
		if got, _ := s.GetIMAP(ctx); !got.Configured || !got.HasPassword {
			t.Errorf("%s refused: configured %v, password %v", id, got.Configured, got.HasPassword)
		}
	}
}
