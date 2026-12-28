// Package testdb gives tests an isolated schema on a real Postgres server.
// It is only imported by tests.
package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/database"
)

// EnvironmentVariable names the only variable tests read a database URL from.
// The application's own APP_DATABASE_URL is never used here.
const EnvironmentVariable = "MYCASAPRO_TEST_DATABASE_URL"

var sequence atomic.Int64

// Enabled reports whether a real test database was supplied.
func Enabled() bool { return strings.TrimSpace(os.Getenv(EnvironmentVariable)) != "" }

// ValidateURL refuses anything that is not clearly a test database.
func ValidateURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("%s is not a valid URL", EnvironmentVariable)
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return nil, fmt.Errorf("%s must be a postgres:// URL", EnvironmentVariable)
	}
	if name := strings.TrimPrefix(parsed.Path, "/"); !strings.HasSuffix(name, "_test") {
		return nil, fmt.Errorf("%s must name a database ending in _test", EnvironmentVariable)
	}
	if parsed.Query().Has("dbname") || parsed.Query().Has("database") {
		return nil, fmt.Errorf("%s must not override the database name", EnvironmentVariable)
	}
	return parsed, nil
}

// MigrationsDir is the real migrations folder.
func MigrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "migrations")
}

// OpenEmpty returns a connection to a new, empty schema that is dropped after the test.
// It skips the test when no test database is configured.
func OpenEmpty(t testing.TB) *sql.DB {
	t.Helper()
	if !Enabled() {
		t.Skip(EnvironmentVariable + " is not set; skipping real Postgres test")
	}
	base, err := ValidateURL(os.Getenv(EnvironmentVariable))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	admin, err := database.OpenPostgres(ctx, base.String())
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	schema := fmt.Sprintf("t_%d_%d_%d", os.Getpid(), time.Now().UnixNano(), sequence.Add(1))
	if _, err := admin.ExecContext(ctx, "create schema "+schema); err != nil {
		_ = admin.Close()
		t.Fatalf("create test schema: %v", err)
	}
	scoped := *base
	query := scoped.Query()
	query.Set("search_path", schema)
	scoped.RawQuery = query.Encode()
	db, err := database.OpenPostgres(ctx, scoped.String())
	if err != nil {
		_ = admin.Close()
		t.Fatalf("open test schema: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if _, err := admin.ExecContext(context.Background(), "drop schema "+schema+" cascade"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
		_ = admin.Close()
	})
	return db
}

// Open returns a new schema with every migration applied.
func Open(t testing.TB) *sql.DB {
	t.Helper()
	db := OpenEmpty(t)
	if err := database.RunMigrations(context.Background(), db, MigrationsDir()); err != nil {
		t.Fatalf("migrate test schema: %v", err)
	}
	return db
}

// DropUserForeignKeys lets older handler tests use made-up user IDs.
// New tests should register real accounts instead.
func DropUserForeignKeys(t testing.TB, db *sql.DB) {
	t.Helper()
	rows, err := db.Query(`select conrelid::regclass::text, quote_ident(conname) from pg_constraint where contype='f' and confrelid='users'::regclass`)
	if err != nil {
		t.Fatal(err)
	}
	var statements []string
	for rows.Next() {
		var table, name string
		if err := rows.Scan(&table, &name); err != nil {
			t.Fatal(err)
		}
		statements = append(statements, "alter table "+table+" drop constraint "+name)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
}
