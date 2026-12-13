package webhook

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/store/db"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
)

// testPool is nil when TEST_DB_SOURCE is unset; the tests that need it skip.
var testPool *pgxpool.Pool

// The dispatcher is tested on a real Postgres: its guarantees rest on the
// claim query as much as on the Go code.
func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DB_SOURCE")
	if dsn == "" {
		fmt.Println("TEST_DB_SOURCE is not set: skipping webhook integration tests")
		os.Exit(m.Run())
	}
	var err error
	testPool, err = pgxpool.New(context.Background(), dsn)
	if err != nil {
		fmt.Println("cannot connect to test db:", err)
		os.Exit(1)
	}
	code := m.Run()
	testPool.Close()
	os.Exit(code)
}

// newOutbox returns the outbox of the test database, emptied: a dispatcher
// takes whatever is due, the events other tests left included.
func newOutbox(t *testing.T) *db.PostgresOutboxRepository {
	t.Helper()
	if testPool == nil {
		t.Skip("TEST_DB_SOURCE is not set")
	}
	_, err := testPool.Exec(context.Background(), `DELETE FROM outbox`)
	require.NoError(t, err)
	return db.NewPostgresOutboxRepository(sqlc.NewStore(testPool))
}
