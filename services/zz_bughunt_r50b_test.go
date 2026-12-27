// file: services/zz_bughunt_r50b_test.go
package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/backup"
	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/remind"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// One application over weeks: tracked, applied, app off for two weeks, answer
// mail, closed and reopened, merged and unmerged, moved to another computer.
func TestR50ApplicationOverWeeks(t *testing.T) {
	ctx := context.Background()
	s, st, keys := newEmailService(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.SaveIMAP(ctx, emailimport.IMAPConfig{Host: "imap.example.com", Port: 993, Security: emailimport.SecurityTLS, Username: "me@example.com", Folder: "INBOX", Senders: []string{"a@b.co"}}, "pw", false))
	_ = keys
	id := serviceJob(t, st, "acme", "Acme", "Nurse", model.StateSaved)
	dup := serviceJob(t, st, "acme-b", "Acme", "Nurse Ankara", model.StateNew)
	now := time.Now().UTC().Truncate(time.Second)
	must(st.SaveTracking(ctx, id, model.TrackingUpdate{Notes: "call Ayşe", Contact: "ayse@acme.com", DeadlineAt: model.FormatTime(now.Add(20 * time.Hour))}))
	sent := map[string]int{}
	clock := now
	tick := func(st *store.Store) int {
		cfg := remind.DefaultConfig()
		cfg.QuietOn = false
		sch := remind.Scheduler{Store: st, Now: func() time.Time { return clock }, Config: func(context.Context) remind.Config { return cfg },
			Send: func(c remind.Candidate) error { sent[c.Key]++; return nil }}
		n, _, err := sch.Tick(ctx)
		must(err)
		return n
	}
	if n := tick(st); n != 1 { // the deadline
		t.Fatalf("deadline reminders: %d", n)
	}
	must(st.SetUserState(ctx, id, model.StateApplied))
	clock = now.Add(15 * 24 * time.Hour) // off for two weeks: one follow-up, not two
	if n := tick(st); n != 1 {
		t.Fatalf("follow-ups after two weeks: %d", n)
	}
	mail := []byte("From: Acme HR <hr@acme.com>\nMessage-ID: <1@acme.com>\nSubject: Interview invitation\nContent-Type: text/plain\n\nWe invite you to an interview for the Nurse position at Acme.\n")
	s.fetchResponses = func(context.Context, emailimport.IMAPConfig, string, emailimport.IMAPState) (emailimport.FetchResult, error) {
		return emailimport.FetchResult{Messages: [][]byte{mail}}, nil
	}
	sum, err := s.CheckResponses(ctx)
	must(err)
	if sum.Updated != 1 {
		t.Fatalf("mail: %+v", sum)
	}
	must(st.MergeJobs(ctx, dup, id, model.FormatTime(now)))
	_, err = st.ApplyFetch(ctx, "acme", model.FormatTime(now), nil) // closed; the copy is online
	must(err)
	must(st.UnmergeJob(ctx, dup))
	cur, err := st.GetTracking(ctx, id)
	must(err)
	cur.NextAction, cur.NextActionAt = "Interview", model.FormatTime(clock.Add(30*time.Minute))
	must(st.SaveTracking(ctx, id, model.TrackingUpdate{Notes: cur.Notes, NextAction: cur.NextAction, NextActionAt: cur.NextActionAt, Contact: cur.Contact, DeadlineAt: cur.DeadlineAt}))
	if n := tick(st); n != 1 {
		t.Fatalf("interview reminders: %d", n)
	}
	want, err := st.GetTracking(ctx, id)
	must(err)
	if want.State != string(model.StateInterview) || want.Notes != "call Ayşe" || len(want.History) != 3 {
		t.Fatalf("tracking: %+v", want)
	}

	// Another computer.
	from, to := t.TempDir(), t.TempDir()
	zip := filepath.Join(from, "b.zip")
	_, err = backup.Export(ctx, st.DB(), from, "test", zip)
	must(err)
	_, err = backup.StageImport(zip, to)
	must(err)
	if what, err := backup.ApplyPending(to); err != nil || what != "restore" {
		t.Fatal(what, err)
	}
	st2, err := store.Open(filepath.Join(to, "vardiya.db"))
	must(err)
	defer st2.Close()
	got, err := st2.GetTracking(ctx, id)
	must(err)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("restored %+v\nwant %+v", got, want)
	}
	if n := tick(st2); n != 0 {
		t.Errorf("%d reminders again after the restore", n)
	}
	for k, n := range sent {
		if n != 1 {
			t.Errorf("%s sent %d times", k, n)
		}
	}
	s.store = st2
	if sum, err = s.CheckResponses(ctx); err != nil || sum.Duplicates != 1 || sum.Updated != 0 {
		t.Errorf("the same mail again: %+v %v", sum, err)
	}
}

// Fetches, merges, state changes, notes and backups at the same time leave a
// history without gaps and every backup readable.
func TestR50AtTheSameTime(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "vardiya.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := serviceJob(t, st, "acme", "Acme", "Nurse", model.StateNew)
	b := serviceJob(t, st, "beta", "Acme", "Nurse", model.StateNew)
	var wg sync.WaitGroup
	run := func(f func(i int) error) {
		wg.Go(func() {
			for i := range 25 {
				if err := f(i); err != nil {
					t.Error(err)
				}
			}
		})
	}
	states := []model.UserState{model.StateSaved, model.StateApplied, model.StateHidden, model.StateInterview, model.StateNew}
	run(func(i int) error { return st.SetUserState(ctx, a, states[i%len(states)]) })
	run(func(i int) error { _, err := st.Unhide(ctx, a); return err })
	run(func(i int) error { return st.SaveTracking(ctx, a, model.TrackingUpdate{Notes: fmt.Sprint(i)}) })
	run(func(i int) error { _, err := st.ApplyFetch(ctx, "beta", model.FormatTime(time.Now()), nil); return err })
	run(func(i int) error {
		_ = st.MergeJobs(ctx, b, a, model.FormatTime(time.Now()))
		return st.UnmergeJob(ctx, b)
	})
	for range 3 {
		zip := filepath.Join(dir, "b.zip")
		if _, err := backup.Export(ctx, st.DB(), dir, "test", zip); err != nil {
			t.Error(err)
		}
		if _, err := backup.StageImport(zip, t.TempDir()); err != nil {
			t.Error(err)
		}
		_ = os.Remove(zip)
	}
	wg.Wait()
	tr, err := st.GetTracking(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	last := string(model.StateNew)
	for i, h := range tr.History {
		if h.From != last {
			x, _ := json.Marshal(tr.History)
			t.Fatalf("history row %d starts at %s after %s: %s", i, h.From, last, x)
		}
		last = h.To
	}
	if last != tr.State || tr.Notes != "24" {
		t.Errorf("state %s, history ends at %s, notes %q", tr.State, last, tr.Notes)
	}
}
