package httpapi

import (
	"testing"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/testdb"
)

// newTestStore uses real Postgres when a test database is configured, and memory otherwise,
// so every handler test can prove both stores.
func newTestStore(t testing.TB) store.Store {
	t.Helper()
	if !testdb.Enabled() {
		return store.NewMemoryStore()
	}
	db := testdb.Open(t)
	testdb.DropUserForeignKeys(t, db)
	return store.NewPostgresStore(db)
}
