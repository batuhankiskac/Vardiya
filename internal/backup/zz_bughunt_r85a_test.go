package backup

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestR85ARestoreIDs(t *testing.T) {
	db := func(dir string) *sql.DB {
		st, err := store.Open(filepath.Join(dir, "vardiya.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st.DB()
	}
	for _, c := range []struct{ name, zip, live, want string }{
		{"both", `{"a":"1","b":"2"}`, `{"b":"3","c":"4"}`, `{"a":"1","b":"2","c":"4"}`},
		{"none in the archive", "", `{"b":"3"}`, `{"b":"3"}`},
		{"none here", `{"a":"1"}`, "", `{"a":"1"}`},
		{"broken archive", `{"a":`, `{"b":"3"}`, `{"b":"3"}`},
		{"null", `null`, `{"b":"3"}`, `{"b":"3"}`},
		{"broken here", `{"a":"1"}`, `{"b":`, `{"a":"1"}`},
		{"huge", `{"a":"` + strings.Repeat("x", 5<<20) + `"}`, "", `{"a":"` + strings.Repeat("x", 5<<20) + `"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			from, to := t.TempDir(), t.TempDir()
			put := func(dir, s string) {
				if s != "" {
					os.WriteFile(filepath.Join(dir, idsName), []byte(s), 0o600)
				}
			}
			put(from, c.zip)
			zip := filepath.Join(t.TempDir(), "b.zip")
			if _, err := Export(t.Context(), db(from), from, "t", zip); err != nil {
				t.Fatal(err)
			}
			put(to, c.live)
			if _, err := StageImport(zip, to); err != nil {
				t.Fatal(err)
			}
			if _, err := ApplyPending(to); err != nil {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(filepath.Join(to, idsName))
			if string(b) != c.want {
				t.Errorf("%.80s, want %.80s", b, c.want)
			}
		})
	}
}
