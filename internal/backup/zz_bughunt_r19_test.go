package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

// An export that has no letter any more removes the old letter file, and a
// profile variant can be deleted, while the daily backup runs.
func TestBughuntR19BackupWhileFilesAreRemoved(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sub, vars := filepath.Join(dir, appsDir, "a"), filepath.Join(dir, profilesDir)
	for _, d := range []string{sub, vars} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			for _, d := range []string{sub, vars} {
				p := filepath.Join(d, fmt.Sprintf("f%d.yaml", i%40))
				if os.WriteFile(p, []byte("x"), 0o600) == nil {
					_ = os.Remove(filepath.Join(d, fmt.Sprintf("f%d.yaml", (i+20)%40)))
				}
			}
		}
	}()
	for range 40 {
		if _, err := Export(context.Background(), st.DB(), dir, "t", filepath.Join(dir, "x.zip")); err != nil {
			t.Errorf("backup: %v", err)
			break
		}
	}
	close(stop)
	<-done
}
