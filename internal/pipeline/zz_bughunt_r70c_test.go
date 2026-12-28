package pipeline

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Round 70, seen once in TestBughuntR15BChaos: two workers publish at the same time, and
// the older counts ("one running") arrive after the newer ones ("done").
func TestR70COldProgressDoesNotArriveLast(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Enqueue(ctx, store.KindExtract, "extract:1", `{"jobId":1}`, 0); err != nil {
		t.Fatal(err)
	}
	p := New(st, nil)
	started, sent := make(chan bool, 2), make(chan model.PipelineProgress, 2)
	p.Emit = func(pr model.PipelineProgress) {
		if pr.Active { // the older one is slow
			started <- true
			time.Sleep(200 * time.Millisecond)
		}
		sent <- pr
	}
	go p.publish(ctx)
	<-started
	if _, err := st.DB().Exec(`UPDATE job_queue SET state = 'done'`); err != nil {
		t.Fatal(err)
	}
	p.publish(ctx)
	if first, last := <-sent, <-sent; last.Active {
		t.Errorf("the last word is %+v, after %+v", last, first)
	}
}
