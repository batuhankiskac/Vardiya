package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func openWatchStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func watchTestJob(slug, title string) model.Job {
	return model.Job{
		CanonicalKey: slug + "|" + title,
		Source:       model.ATSLever, SourceID: title, URL: "https://x/" + title,
		Title: title, Company: strings.ToUpper(slug[:1]) + slug[1:], CompanySlug: slug,
		Postings: []model.Posting{{Source: model.ATSLever, SourceID: title, URL: "https://x/" + title}},
	}
}

func TestWatchlistServiceCRUD(t *testing.T) {
	st := openWatchStore(t)
	ctx := context.Background()
	svc := NewSourceService(st, nil, nil)
	if err := svc.WatchCompany(ctx, "  acme  ", " Acme Corp "); err != nil {
		t.Fatal(err)
	}
	if err := svc.WatchCompany(ctx, "   ", "x"); err == nil {
		t.Fatal("empty slug accepted")
	}
	if err := svc.UnwatchCompany(ctx, "  "); err == nil {
		t.Fatal("empty unwatch slug accepted")
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{watchTestJob("acme", "Intern")}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.Watchlist(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("watchlist = %+v, %v", list, err)
	}
	if list[0].Slug != "acme" || list[0].Name != "Acme Corp" || list[0].OpenJobs != 1 {
		t.Errorf("row = %+v", list[0])
	}
	if err := svc.UnwatchCompany(ctx, " acme "); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.Watchlist(ctx); len(list) != 0 {
		t.Errorf("after unwatch = %+v", list)
	}
}

func TestNotifyWatchedJobsDedupFailureAndNil(t *testing.T) {
	st := openWatchStore(t)
	ctx := context.Background()
	svc := NewSourceService(st, nil, nil)
	if err := svc.WatchCompany(ctx, "acme", "Acme Corp"); err != nil {
		t.Fatal(err)
	}
	old := watchTestJob("acme", "Old Role")
	old.CanonicalKey += "|old"
	newJob := watchTestJob("acme", "New Role")
	newJob.CanonicalKey += "|new"
	closed := watchTestJob("acme", "Closed Role")
	closed.CanonicalKey += "|closed"
	other := watchTestJob("other", "Other Role")
	if _, _, err := st.UpsertJobs(ctx, "2026-12-10T00:00:00Z", []model.Job{old}); err != nil {
		t.Fatal(err)
	}
	newIDs, _, err := st.UpsertJobs(ctx, "2026-12-12T00:00:00Z", []model.Job{newJob})
	if err != nil {
		t.Fatal(err)
	}
	closedIDs, _, err := st.UpsertJobs(ctx, "2026-12-12T00:00:00Z", []model.Job{closed})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-12T00:00:00Z", []model.Job{other}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE jobs SET closed = 1 WHERE id = ?`, closedIDs[0]); err != nil {
		t.Fatal(err)
	}

	var sent []string
	var bodies []string
	svc.Notify = func(key, title, body string) error {
		sent = append(sent, key)
		bodies = append(bodies, title+"|"+body)
		return nil
	}
	svc.notifyWatchedJobs(ctx, "2026-12-11T00:00:00Z")
	wantKey := fmt.Sprintf("watch:%d", newIDs[0])
	if len(sent) != 1 || sent[0] != wantKey {
		t.Fatalf("sent = %v, want [%s]", sent, wantKey)
	}
	if !strings.Contains(bodies[0], "Acme Corp") || !strings.Contains(bodies[0], "New Role") {
		t.Errorf("notification = %q", bodies[0])
	}
	if ok, _ := st.Notified(ctx, wantKey); !ok {
		t.Error("successful notification not marked")
	}
	// Same since again: already notified, nothing sent.
	svc.notifyWatchedJobs(ctx, "2026-12-11T00:00:00Z")
	if len(sent) != 1 {
		t.Fatalf("dedup sent = %v", sent)
	}

	// Nil Notify sends nothing and records no notified key.
	if err := svc.WatchCompany(ctx, "beta", "Beta"); err != nil {
		t.Fatal(err)
	}
	betaIDs, _, err := st.UpsertJobs(ctx, "2026-12-13T00:00:00Z", []model.Job{watchTestJob("beta", "Beta Role")})
	if err != nil {
		t.Fatal(err)
	}
	nilSvc := NewSourceService(st, nil, nil)
	nilSvc.notifyWatchedJobs(ctx, "2026-12-13T00:00:00Z")
	if ok, _ := st.Notified(ctx, fmt.Sprintf("watch:%d", betaIDs[0])); ok {
		t.Error("nil Notify must not mark notified")
	}

	// Failed send is not marked and is retried on the next (later) run.
	if err := svc.WatchCompany(ctx, "gamma", "Gamma"); err != nil {
		t.Fatal(err)
	}
	gammaIDs, _, err := st.UpsertJobs(ctx, "2026-12-14T00:00:00Z", []model.Job{watchTestJob("gamma", "Gamma Role")})
	if err != nil {
		t.Fatal(err)
	}
	attempts := 0
	var failSvcKeys []string
	svc.Notify = func(key, title, body string) error {
		attempts++
		if attempts == 1 {
			return errors.New("notifications unavailable")
		}
		failSvcKeys = append(failSvcKeys, key)
		return nil
	}
	svc.notifyWatchedJobs(ctx, "2026-12-14T00:00:00Z")
	gammaKey := fmt.Sprintf("watch:%d", gammaIDs[0])
	if attempts != 1 {
		t.Fatalf("first attempts = %d", attempts)
	}
	if ok, _ := st.Notified(ctx, gammaKey); ok {
		t.Error("failed send must not be marked")
	}
	svc.notifyWatchedJobs(ctx, "2026-12-15T00:00:00Z")
	if attempts != 2 || len(failSvcKeys) != 1 || failSvcKeys[0] != gammaKey {
		t.Fatalf("retry attempts=%d keys=%v", attempts, failSvcKeys)
	}
	if ok, _ := st.Notified(ctx, gammaKey); !ok {
		t.Error("retried notification not marked")
	}
}

func TestNotifyWatchedJobsCapsPerRun(t *testing.T) {
	st := openWatchStore(t)
	ctx := context.Background()
	svc := NewSourceService(st, nil, nil)
	if err := svc.WatchCompany(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	jobs := make([]model.Job, 0, 7)
	for i := range 7 {
		j := watchTestJob("acme", fmt.Sprintf("Role %d", i))
		j.CanonicalKey = fmt.Sprintf("cap|%d", i)
		jobs = append(jobs, j)
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-20T00:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	var keys []string
	svc.Notify = func(key, title, body string) error {
		keys = append(keys, key)
		return nil
	}
	svc.notifyWatchedJobs(ctx, "2026-12-20T00:00:00Z")
	if len(keys) != 6 { // 5 per-job + 1 summary
		t.Fatalf("notifications = %d: %v", len(keys), keys)
	}
	all, err := st.NewWatchedJobs(ctx, "2026-12-20T00:00:00Z")
	if err != nil || len(all) != 7 {
		t.Fatalf("jobs = %d, %v", len(all), err)
	}
	for _, j := range all {
		if ok, _ := st.Notified(ctx, watchNotifyKey(j.ID)); !ok {
			t.Errorf("job %d not marked after summary", j.ID)
		}
	}
	svc.notifyWatchedJobs(ctx, "2026-12-20T00:00:00Z")
	if len(keys) != 6 {
		t.Fatalf("repeat sent %v", keys)
	}
}

func TestSourceRunNotifiesWithoutAfterRun(t *testing.T) {
	st := openWatchStore(t)
	ctx := context.Background()
	svc := NewSourceService(st, collect.New(st, nil, collect.Options{}), nil)
	if err := svc.WatchCompany(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	notified := make(chan string, 1)
	svc.Notify = func(key, title, body string) error {
		notified <- key
		return nil
	}
	// AfterRun stays nil: the notification must still run after the fetch run.
	if _, err := svc.start(ctx, func(ctx context.Context) error {
		_, _, err := st.UpsertJobs(ctx, model.FormatTime(time.Now()), []model.Job{
			watchTestJob("acme", "Fresh Intern"),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var key string
	select {
	case key = <-notified:
	case <-time.After(3 * time.Second):
		t.Fatal("watch notification not sent")
	}
	deadline := time.After(3 * time.Second)
	for {
		ok, err := st.Notified(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			break
		}
		select {
		case <-deadline:
			t.Fatal("notification not marked notified")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestWatchlistScanRunsAfterFailedOrCanceledFetch(t *testing.T) {
	runCase := func(t *testing.T, canceled bool, fetchErr error) {
		st := openWatchStore(t)
		ctx := context.Background()
		svc := NewSourceService(st, collect.New(st, nil, collect.Options{}), nil)
		if err := svc.WatchCompany(ctx, "acme", "Acme"); err != nil {
			t.Fatal(err)
		}
		notified := make(chan string, 4)
		after := make(chan struct{}, 4)
		svc.Notify = func(key, title, body string) error {
			notified <- key
			return nil
		}
		svc.AfterRun = func(string) { after <- struct{}{} }
		waitAfter := func() {
			t.Helper()
			select {
			case <-after:
			case <-time.After(3 * time.Second):
				t.Fatal("fetch run did not finish")
			}
		}
		if canceled {
			c, cancel := context.WithCancel(context.Background())
			cancel()
			svc.mu.Lock()
			svc.ctx = c
			svc.mu.Unlock()
		}
		if _, err := svc.start(ctx, func(ctx context.Context) error {
			commitCtx := ctx
			if canceled {
				// The job was committed just before the crawl was cancelled.
				commitCtx = context.Background()
			}
			if _, _, err := st.UpsertJobs(commitCtx, model.FormatTime(time.Now()), []model.Job{
				watchTestJob("acme", "Committed Before Failure"),
			}); err != nil {
				t.Fatal(err)
			}
			return fetchErr
		}); err != nil {
			t.Fatal(err)
		}
		waitAfter()
		var key string
		select {
		case key = <-notified:
		default:
			t.Fatal("committed watched job was not notified after failed fetch")
		}
		if !strings.HasPrefix(key, "watch:") {
			t.Fatalf("key = %q", key)
		}
		if ok, err := st.Notified(ctx, key); err != nil || !ok {
			t.Fatalf("notification not marked: %v, %v", ok, err)
		}
		// A later failing run must not retry an already-notified job.
		if _, err := svc.start(ctx, func(context.Context) error { return fetchErr }); err != nil {
			t.Fatal(err)
		}
		waitAfter()
		select {
		case dup := <-notified:
			t.Fatalf("duplicate notification: %q", dup)
		default:
		}
	}

	t.Run("error after commit", func(t *testing.T) {
		runCase(t, false, errors.New("board timeout"))
	})
	t.Run("canceled context after commit", func(t *testing.T) {
		runCase(t, true, context.Canceled)
	})
}
