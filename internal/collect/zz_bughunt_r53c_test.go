// file: internal/collect/zz_bughunt_r53c_test.go
package collect

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

type r53Source struct {
	err     error
	started chan struct{}
}

func (s r53Source) ATS() model.ATS { return model.ATSLever }
func (s r53Source) Fetch(ctx context.Context, _ sources.Doer, _ sources.Request) (sources.Result, error) {
	if s.err != nil {
		return sources.Result{}, s.err
	}
	close(s.started)
	<-ctx.Done()
	return sources.Result{}, ctx.Err()
}

// A run that was stopped has no failed sources: the source did nothing wrong
// (its health is already kept clean, the summary of the run is not).
func TestR53StoppedRunReportsNoFailedSource(t *testing.T) {
	run := func(src r53Source, stop bool) model.FetchProgress {
		st, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if err := st.SyncCompanies(context.Background(), []model.Company{{Slug: "acme", Name: "Acme", ATS: model.ATSLever, Board: "acme"}}); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if stop {
			go func() { <-src.started; cancel() }()
		}
		p, _ := New(st, sources.Registry{model.ATSLever: src}, Options{}).FetchAll(ctx)
		rows, err := st.SourceStatuses(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if stop && rows[0].LastError != "" {
			t.Fatalf("control: health of the source = %q", rows[0].LastError)
		}
		return p
	}
	if p := run(r53Source{err: errors.New("HTTP 500")}, false); p.Failed != 1 {
		t.Fatalf("control: a real failure = %+v", p)
	}
	if p := run(r53Source{started: make(chan struct{})}, true); p.Failed != 0 || p.LastError != "" {
		t.Errorf("stopped by the user: failed = %d, error = %q; want none", p.Failed, p.LastError)
	}
}
