package db_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
	"github.com/koliader/booking-api/internal/store/db"
)

func newBookingRepo() *db.PostgresBookingRepository {
	return db.NewPostgresBookingRepository(testStore, nil)
}

func newBooking(f fixture, startsAt time.Time) domain.NewBooking {
	return domain.NewBooking{
		ServiceID:  f.service.ID,
		MasterID:   f.master.ID,
		ClientName: "Ivana",
		Phone:      "+359888123456",
		Comment:    "first visit",
		StartsAt:   startsAt,
		EndsAt:     startsAt.Add(f.service.Duration()),
	}
}

func TestPostgresBookingRepository(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	repo := newBookingRepo()
	f := newFixture(t)
	ten := slotTomorrow(10)

	created, err := repo.Create(ctx, newBooking(f, ten))
	require.NoError(t, err)
	require.Equal(t, domain.BookingNew, created.Status)
	require.Equal(t, f.service.Name, created.ServiceName)
	require.Equal(t, f.master.Name, created.MasterName)
	require.True(t, ten.Equal(created.StartsAt))

	got, err := repo.Get(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created, got)

	t.Run("overlapping booking of the same master", func(t *testing.T) {
		_, err := repo.Create(ctx, newBooking(f, ten.Add(30*time.Minute)))
		requireCode(t, err, apperr.AlreadyExists)
	})

	t.Run("adjacent booking is allowed", func(t *testing.T) {
		_, err := repo.Create(ctx, newBooking(f, ten.Add(time.Hour)))
		require.NoError(t, err)
	})

	t.Run("another master may take the same time", func(t *testing.T) {
		_, err := repo.Create(ctx, newBooking(newFixture(t), ten))
		require.NoError(t, err)
	})

	t.Run("busy intervals", func(t *testing.T) {
		busy, err := repo.BusyIntervals(ctx, []uuid.UUID{f.master.ID}, ten.Add(-time.Hour), ten.Add(3*time.Hour))
		require.NoError(t, err)
		require.Len(t, busy, 2)
		require.True(t, ten.Equal(busy[0].StartsAt))
	})

	t.Run("list returns bookings starting in the range", func(t *testing.T) {
		list, err := repo.List(ctx, ten, ten.Add(time.Minute))
		require.NoError(t, err)
		require.Contains(t, bookingIDs(list), created.ID)
	})

	t.Run("cancelling frees the time; reviving a taken slot conflicts", func(t *testing.T) {
		cancelled, err := repo.UpdateStatus(ctx, created.ID, domain.BookingCancelled)
		require.NoError(t, err)
		require.Equal(t, domain.BookingCancelled, cancelled.Status)

		_, err = repo.Create(ctx, newBooking(f, ten))
		require.NoError(t, err)

		_, err = repo.UpdateStatus(ctx, created.ID, domain.BookingConfirmed)
		requireCode(t, err, apperr.AlreadyExists)
	})

	t.Run("check constraint is an invalid argument", func(t *testing.T) {
		b := newBooking(f, slotTomorrow(15))
		b.Phone = "1"
		_, err := repo.Create(ctx, b)
		requireCode(t, err, apperr.InvalidArgument)
	})

	t.Run("unknown service", func(t *testing.T) {
		b := newBooking(f, slotTomorrow(16))
		b.ServiceID = uuid.New()
		_, err := repo.Create(ctx, b)
		requireCode(t, err, apperr.InvalidArgument)
	})

	t.Run("missing booking", func(t *testing.T) {
		_, err := repo.Get(ctx, uuid.New())
		requireCode(t, err, apperr.NotFound)

		_, err = repo.UpdateStatus(ctx, uuid.New(), domain.BookingConfirmed)
		requireCode(t, err, apperr.NotFound)
	})
}

// Two clients submitting the same slot at once: the database lets exactly one
// through, whatever the timing.
func TestPostgresBookingRepositoryConcurrentCreate(t *testing.T) {
	requireDB(t)
	repo := newBookingRepo()
	f := newFixture(t)
	slot := slotTomorrow(12)

	const clients = 10
	errs := make([]error, clients)
	var wg sync.WaitGroup
	for i := range clients {
		wg.Go(func() {
			_, errs[i] = repo.Create(context.Background(), newBooking(f, slot))
		})
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		requireCode(t, err, apperr.AlreadyExists)
	}
	require.Equal(t, 1, succeeded)
}

func bookingIDs(bookings []domain.Booking) []uuid.UUID {
	out := make([]uuid.UUID, len(bookings))
	for i, b := range bookings {
		out[i] = b.ID
	}
	return out
}
