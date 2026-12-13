package db_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
)

// testStore is nil when TEST_DB_SOURCE is unset; every test then skips.
// testPool is the same database, for what the repositories do not expose.
var (
	testStore *sqlc.Store
	testPool  *pgxpool.Pool
)

// TestMain connects to the migrated test database (make test-db). Tests never
// clean up: each one creates rows with unique names, so they do not see each
// other's data and can run against a database that already has rows.
func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DB_SOURCE")
	if dsn == "" {
		fmt.Println("TEST_DB_SOURCE is not set: skipping store integration tests")
		os.Exit(m.Run())
	}

	var err error
	testPool, err = pgxpool.New(context.Background(), dsn)
	if err != nil {
		fmt.Println("cannot connect to test db:", err)
		os.Exit(1)
	}
	testStore = sqlc.NewStore(testPool)
	code := m.Run()
	testPool.Close()
	os.Exit(code)
}

func requireDB(t *testing.T) {
	t.Helper()
	if testStore == nil {
		t.Skip("TEST_DB_SOURCE is not set")
	}
}

func uniqueName(prefix string) string {
	return prefix + " " + uuid.NewString()[:8]
}

// requireCode asserts err is an *apperr.Error with the given code.
func requireCode(t *testing.T, err error, code apperr.Code) {
	t.Helper()
	require.Error(t, err)
	require.Equal(t, code, apperr.CodeOf(err), "error: %v", err)
}

// slotTomorrow is a fixed hour tomorrow, so bookings are always in the future.
func slotTomorrow(hour int) time.Time {
	d := time.Now().UTC().Add(24 * time.Hour)
	return time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, time.UTC)
}

type fixture struct {
	service domain.Service
	master  domain.Master
}

// newFixture creates a service and a master who performs it.
func newFixture(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	service, err := newServiceRepo().Create(ctx, domain.Service{
		Name:        uniqueName("Service"),
		DurationMin: 60,
		PriceCents:  2000,
	})
	require.NoError(t, err)
	master, err := newMasterRepo().Create(ctx, domain.Master{
		Name:       uniqueName("Master"),
		ServiceIDs: []uuid.UUID{service.ID},
	})
	require.NoError(t, err)
	return fixture{service: service, master: master}
}
