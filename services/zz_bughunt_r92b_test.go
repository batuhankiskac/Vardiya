package services

import (
	"context"
	"testing"
	"time"
)

// Target roles saved in the wizard while its own first fetch runs are searched for
// too, as they are when the fetch was started elsewhere (the control).
func TestBughuntR92BRolesChangedDuringTheFetch(t *testing.T) {
	for _, elsewhere := range []bool{true, false} {
		f := &fakeFirstJobs{}
		d := f.deps()
		done := make(chan struct{})
		if elsewhere {
			f.fetching = done
		} else {
			d.startFullFetch = func(context.Context) (<-chan struct{}, error) { return done, nil }
		}
		s := &OnboardingService{poll: time.Millisecond, deps: d}
		if err := s.StartFirstJobs(0); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
		// "Back", another role, "Continue": the wizard asks again.
		if err := s.StartFirstJobs(0); err != nil {
			t.Fatal(err)
		}
		close(done)
		for i := 0; s.FirstJobs().Active && i < 1000; i++ {
			time.Sleep(time.Millisecond)
		}
		f.mu.Lock()
		if f.packFetches == 0 {
			t.Errorf("fetch started elsewhere=%v: sources whose search words changed were not asked", elsewhere)
		}
		f.mu.Unlock()
	}
}
