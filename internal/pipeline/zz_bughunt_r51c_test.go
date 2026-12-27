package pipeline

import (
	"context"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// A database that cannot be written at the start (full or locked disk) must not
// end the app: an error from Start would.
func TestR51StartWithoutAWritableDatabase(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.DB().Exec(`PRAGMA query_only = 1`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := New(st, nil).Start(ctx); err != nil {
		t.Errorf("the app does not start: %v", err)
	}
}
