package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
	"github.com/koliader/booking-api/internal/store/db"
)

// eventRecorder builds events and remembers their ids, so a test can look for
// its own in a table that others write to.
type eventRecorder struct {
	mu      sync.Mutex
	ids     []uuid.UUID
	changes []domain.BookingChange
	err     error
}

func (r *eventRecorder) build(change domain.BookingChange) (domain.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	event := domain.Event{ID: uuid.New(), Type: "booking.created", Payload: []byte(`{"b": 1,  "a":"` + change.Booking.ID.String() + `"}`)}
	r.ids = append(r.ids, event.ID)
	r.changes = append(r.changes, change)
	return event, r.err
}

func countEvents(t *testing.T, ids []uuid.UUID) int {
	t.Helper()
	var n int
	err := testPool.QueryRow(context.Background(), `SELECT count(*) FROM outbox WHERE id = ANY($1)`, ids).Scan(&n)
	require.NoError(t, err)
	return n
}

func countBookings(t *testing.T, masterID uuid.UUID) int {
	t.Helper()
	var n int
	err := testPool.QueryRow(context.Background(), `SELECT count(*) FROM bookings WHERE master_id = $1`, masterID).Scan(&n)
	require.NoError(t, err)
	return n
}

func TestCreateBookingRecordsItsEvent(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	f := newFixture(t)
	events := &eventRecorder{}
	repo := db.NewPostgresBookingRepository(testStore, events.build)

	created, err := repo.Create(ctx, newBooking(f, slotTomorrow(10)))
	require.NoError(t, err)

	var payload []byte
	var status string
	var attempts int
	err = testPool.QueryRow(ctx, `SELECT payload, status, attempts FROM outbox WHERE id = $1`, events.ids[0]).
		Scan(&payload, &status, &attempts)
	require.NoError(t, err)
	require.Equal(t, `{"b": 1,  "a":"`+created.ID.String()+`"}`, string(payload), "stored byte for byte")
	require.Equal(t, "pending", status)
	require.Zero(t, attempts)

	// xmin is the transaction that wrote a row.
	var together bool
	err = testPool.QueryRow(ctx, `SELECT b.xmin = o.xmin FROM bookings b, outbox o WHERE b.id = $1 AND o.id = $2`,
		created.ID, events.ids[0]).Scan(&together)
	require.NoError(t, err)
	require.True(t, together, "one transaction writes both")

	t.Run("a conflict records no event", func(t *testing.T) {
		events := &eventRecorder{}
		repo := db.NewPostgresBookingRepository(testStore, events.build)
		_, err := repo.Create(ctx, newBooking(f, slotTomorrow(10)))
		requireCode(t, err, apperr.AlreadyExists)
		require.Zero(t, countEvents(t, events.ids))
		require.Equal(t, 1, countBookings(t, f.master.ID))
	})
}

// A booking nobody would be told about is refused.
func TestCreateBookingIsUndoneWithoutItsEvent(t *testing.T) {
	requireDB(t)
	ctx := context.Background()

	t.Run("the event cannot be built", func(t *testing.T) {
		f := newFixture(t)
		events := &eventRecorder{err: errors.New("cannot build")}
		_, err := db.NewPostgresBookingRepository(testStore, events.build).Create(ctx, newBooking(f, slotTomorrow(10)))
		require.ErrorIs(t, err, events.err)
		require.Zero(t, countBookings(t, f.master.ID))
		require.Zero(t, countEvents(t, events.ids))
	})

	t.Run("the event cannot be stored", func(t *testing.T) {
		f := newFixture(t)
		sameID := uuid.New()
		repo := db.NewPostgresBookingRepository(testStore, func(domain.BookingChange) (domain.Event, error) {
			return domain.Event{ID: sameID, Type: "booking.created", Payload: []byte("{}")}, nil
		})
		_, err := repo.Create(ctx, newBooking(f, slotTomorrow(10)))
		require.NoError(t, err)
		_, err = repo.Create(ctx, newBooking(f, slotTomorrow(12)))
		require.Error(t, err, "the id is taken")
		require.Equal(t, 1, countBookings(t, f.master.ID))
	})
}

func TestCreateBookingWithWebhookOffRecordsNothing(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	total := func() (n int) {
		require.NoError(t, testPool.QueryRow(ctx, `SELECT count(*) FROM outbox`).Scan(&n))
		return n
	}

	before := total()
	_, err := newBookingRepo().Create(ctx, newBooking(newFixture(t), slotTomorrow(10)))
	require.NoError(t, err)
	require.Equal(t, before, total())
}
