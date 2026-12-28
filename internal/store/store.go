// Package store owns the SQLite database: opening, numbered migrations, and
// the repositories used by collectors and services.
//
// Invariants:
//   - Migrations in migrations/NNNN_*.sql run in order, each in its own
//     transaction, and are recorded in schema_migrations. Never edit an applied
//     migration; add a new numbered file.
//   - The DB uses a single connection (SetMaxOpenConns(1)). SQLite serializes
//     writers anyway, and one connection avoids SQLITE_BUSY between the
//     collector's write transactions and UI reads. Queries are small, so the
//     UI never waits long.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"modernc.org/sqlite"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Store wraps the database handle.
type Store struct {
	db *sql.DB
	// HomeCountry returns the profile's country for filters that name none (set
	// by main; nil in tests). It must not use the database.
	HomeCountry func() string

	notifiedMu sync.Mutex
	shown      map[string]time.Time // notices shown while the database could not be written
}

// RenameEmployerKeys moves the jobs keyed on one employer name to another. A job
// whose new key is taken stays as it is, and so does one that a board lists: that
// is another board of the same employer (Youthall is none, though its jobs carry
// the slug of their employer).
func (s *Store) RenameEmployerKeys(ctx context.Context, from, to string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE OR IGNORE jobs SET canonical_key = ? || substr(canonical_key, length(?) + 1)
		WHERE canonical_key >= ? AND canonical_key < ?
		AND NOT EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id AND vardiya_feed(s.source) <> '1' AND s.source <> 'youthall')`, to, from, from+"|", from+"}") // "}" follows "|"
	return err
}

func init() {
	// vardiya_fold(text) is textnorm.Fold, because LIKE only folds ASCII case.
	// vardiya_key(text) is textnorm.Key: folded words separated by one space.
	// vardiya_plain(text) is textnorm.Plain: a one-line field without HTML entities.
	// vardiya_employer(company) is EmployerSlug, vardiya_feed(ats) is '1' for a
	// source with postings of many employers under one company slug.
	for name, fn := range map[string]func(string) string{"vardiya_fold": textnorm.Fold, "vardiya_key": textnorm.Key, "vardiya_plain": textnorm.Plain,
		"vardiya_employer": EmployerSlug, "vardiya_feed": func(ats string) string {
			if manyEmployers(model.ATS(ats)) {
				return "1"
			}
			return "0"
		}, "vardiya_townorremote": func(location string) string { // contract.TownOrRemote
			if contract.TownOrRemote(location) {
				return "1"
			}
			return "0"
		}} {
		sqlite.MustRegisterDeterministicScalarFunction(name, 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			switch v := args[0].(type) {
			case string:
				return fn(v), nil
			case []byte:
				return fn(string(v)), nil
			}
			return "", nil
		})
	}
	// vardiya_names(text, places) is 1 when the text has one of the folded places,
	// separated by "|", as whole words. It folds the text once for all of them.
	sqlite.MustRegisterDeterministicScalarFunction("vardiya_names", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text, _ := args[0].(string)
		places, _ := args[1].(string)
		text = " " + textnorm.Key(text) + " "
		for p := range strings.SplitSeq(places, "|") {
			if p != "" && strings.Contains(text, " "+p+" ") {
				return int64(1), nil
			}
		}
		return int64(0), nil
	})
}

// URIPath escapes a file path for a SQLite "file:" URI.
func URIPath(p string) string {
	return strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(p)
}

// Open opens (creating if needed) the database at path and migrates it.
// Use ":memory:" for tests.
//
// Open runs the SQL migrations only. The Go-side startup steps that used to
// run here — the legacy saved-search rewrite — moved out of the store in FAZ
// 6C (they need domain packages the store must not import); main.go and the
// cmd tools call startup.MigrateLegacySavedSearches right after Open.
func Open(path string) (*Store, error) {
	dsn := "file:" + URIPath(path) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	if path != ":memory:" {
		dsn += "&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the handle for tests and one-off tools.
func (s *Store) DB() *sql.DB { return s.db }

// querier is the common query surface of *sql.DB and *sql.Tx, so read helpers
// can run either on the pool or inside a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type migration struct {
	version int
	name    string
	sql     string
}

// Migration is one schema migration, exposed read-only for tools and tests
// that rebuild old databases (the e2e upgrade tests, the startup backfill
// tests in services).
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// Migrations returns every known schema migration in version order.
func Migrations() ([]Migration, error) {
	migs, err := loadMigrations()
	if err != nil {
		return nil, err
	}
	out := make([]Migration, len(migs))
	for i, m := range migs {
		out[i] = Migration{Version: m.version, Name: m.name, SQL: m.sql}
	}
	return out, nil
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		name := e.Name()
		num, _, ok := strings.Cut(name, "_")
		if !ok || !strings.HasSuffix(name, ".sql") {
			continue
		}
		v, err := strconv.Atoi(num)
		if err != nil {
			return nil, fmt.Errorf("bad migration name %q", name)
		}
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: name, sql: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i := 1; i < len(out); i++ {
		if out[i].version == out[i-1].version {
			return nil, fmt.Errorf("duplicate migration version %d", out[i].version)
		}
	}
	return out, nil
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')))`); err != nil {
		return err
	}
	migs, err := loadMigrations()
	if err != nil {
		return err
	}
	applied := map[int]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	rows.Close()
	for _, m := range migs {
		if applied[m.version] {
			continue
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			tx.Rollback()
			return fmt.Errorf("%s: %w", m.name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, name) VALUES (?, ?)`, m.version, m.name); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
