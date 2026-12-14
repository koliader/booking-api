package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
	bookings_service "github.com/koliader/booking-api/internal/service/bookings"
	"github.com/koliader/booking-api/internal/store/db"
)

// changeEnv is a stored booking at 10:00 tomorrow and what was announced about
// it after it was created.
type changeEnv struct {
	fixture
	repo    *db.PostgresBookingRepository
	events  *eventRecorder
	booking domain.Booking
}

func newChangeEnv(t *testing.T) changeEnv {
	t.Helper()
	requireDB(t)
	f := newFixture(t)
	events := &eventRecorder{}
	repo := db.NewPostgresBookingRepository(testStore, events.build)
	booking, err := repo.Create(context.Background(), newBooking(f, slotTomorrow(10)))
	require.NoError(t, err)
	require.Equal(t, int32(1), booking.Version)
	events.ids, events.changes = nil, nil
	return changeEnv{fixture: f, repo: repo, events: events, booking: booking}
}

func (e changeEnv) move(to time.Time) domain.Reschedule {
	return domain.Reschedule{
		BookingID: e.booking.ID, Version: e.booking.Version, MasterID: e.booking.MasterID,
		StartsAt: to, EndsAt: to.Add(time.Hour),
	}
}

// requireUntouched asserts that the booking is as it was and nothing was announced.
func (e changeEnv) requireUntouched(t *testing.T, want domain.Booking) {
	t.Helper()
	got, err := e.repo.Get(context.Background(), want.ID)
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Zero(t, countEvents(t, e.events.ids))
}

func requireOneTransaction(t *testing.T, bookingID, eventID uuid.UUID) {
	t.Helper()
	var together bool
	err := testPool.QueryRow(context.Background(),
		`SELECT b.xmin = o.xmin FROM bookings b, outbox o WHERE b.id = $1 AND o.id = $2`, bookingID, eventID).Scan(&together)
	require.NoError(t, err)
	require.True(t, together, "one transaction writes both")
}

func TestUpdateStatusRecordsTheChange(t *testing.T) {
	ctx := context.Background()
	e := newChangeEnv(t)

	cancelled, err := e.repo.UpdateStatus(ctx, e.booking.ID, domain.BookingCancelled)
	require.NoError(t, err)
	require.Equal(t, domain.BookingCancelled, cancelled.Status)
	require.Equal(t, int32(2), cancelled.Version)

	require.Equal(t, 1, countEvents(t, e.events.ids))
	requireOneTransaction(t, e.booking.ID, e.events.ids[0])
	change := e.events.changes[0]
	require.Equal(t, cancelled, change.Booking)
	require.Equal(t, &e.booking, change.Previous)
	require.True(t, change.At.After(e.booking.CreatedAt), "the time of the change, not of the booking")

	t.Run("the same status again changes nothing", func(t *testing.T) {
		again, err := e.repo.UpdateStatus(ctx, e.booking.ID, domain.BookingCancelled)
		require.NoError(t, err)
		require.Equal(t, cancelled, again)
		require.Len(t, e.events.ids, 1)
	})
}

func TestChangeIsUndoneWithoutItsEvent(t *testing.T) {
	ctx := context.Background()
	e := newChangeEnv(t)
	e.events.err = errors.New("cannot build")

	_, err := e.repo.UpdateStatus(ctx, e.booking.ID, domain.BookingConfirmed)
	require.ErrorIs(t, err, e.events.err)
	e.requireUntouched(t, e.booking)

	_, err = e.repo.Reschedule(ctx, e.move(slotTomorrow(14)))
	require.ErrorIs(t, err, e.events.err)
	e.requireUntouched(t, e.booking)
}

func TestReopeningIntoATakenTimeChangesNothing(t *testing.T) {
	ctx := context.Background()
	e := newChangeEnv(t)
	cancelled, err := newBookingRepo().UpdateStatus(ctx, e.booking.ID, domain.BookingCancelled)
	require.NoError(t, err)
	_, err = newBookingRepo().Create(ctx, newBooking(e.fixture, slotTomorrow(10)))
	require.NoError(t, err)

	_, err = e.repo.UpdateStatus(ctx, e.booking.ID, domain.BookingNew)
	requireCode(t, err, apperr.AlreadyExists)
	e.requireUntouched(t, cancelled)
}

func TestRescheduleRecordsTheChange(t *testing.T) {
	ctx := context.Background()
	e := newChangeEnv(t)
	other, err := newMasterRepo().Create(ctx, domain.Master{Name: uniqueName("Master"), ServiceIDs: []uuid.UUID{e.service.ID}})
	require.NoError(t, err)

	// 10:00-11:00 becomes 10:30-11:30: the constraint does not count the booking
	// against itself.
	moved, err := e.repo.Reschedule(ctx, e.move(slotTomorrow(10).Add(30*time.Minute)))
	require.NoError(t, err)
	require.True(t, slotTomorrow(10).Add(30*time.Minute).Equal(moved.StartsAt))
	require.True(t, slotTomorrow(11).Add(30*time.Minute).Equal(moved.EndsAt))
	require.Equal(t, int32(2), moved.Version)
	require.Equal(t, 1, countEvents(t, e.events.ids))
	requireOneTransaction(t, e.booking.ID, e.events.ids[0])
	require.Equal(t, moved, e.events.changes[0].Booking)
	require.Equal(t, &e.booking, e.events.changes[0].Previous)
	require.True(t, e.events.changes[0].At.After(e.booking.CreatedAt))

	p := e.move(slotTomorrow(12))
	p.MasterID, p.Version = other.ID, moved.Version
	moved, err = e.repo.Reschedule(ctx, p)
	require.NoError(t, err)
	require.Equal(t, other.Name, moved.MasterName)
	require.Equal(t, int32(3), moved.Version)

	busy, err := e.repo.BusyIntervals(ctx, []uuid.UUID{e.master.ID, other.ID}, slotTomorrow(9), slotTomorrow(19))
	require.NoError(t, err)
	require.Len(t, busy, 1, "the old time is free")
	require.Equal(t, e.booking.ID, busy[0].BookingID)
	require.Equal(t, other.ID, busy[0].MasterID)
}

func TestRescheduleRefused(t *testing.T) {
	ctx := context.Background()

	t.Run("the time is taken", func(t *testing.T) {
		e := newChangeEnv(t)
		_, err := newBookingRepo().Create(ctx, newBooking(e.fixture, slotTomorrow(12)))
		require.NoError(t, err)
		_, err = e.repo.Reschedule(ctx, e.move(slotTomorrow(12).Add(-30*time.Minute)))
		requireCode(t, err, apperr.AlreadyExists)
		e.requireUntouched(t, e.booking)
	})

	t.Run("changed since it was read", func(t *testing.T) {
		e := newChangeEnv(t)
		cancelled, err := newBookingRepo().UpdateStatus(ctx, e.booking.ID, domain.BookingCancelled)
		require.NoError(t, err)
		_, err = e.repo.Reschedule(ctx, e.move(slotTomorrow(14)))
		requireCode(t, err, apperr.FailedPrecondition)
		e.requireUntouched(t, cancelled)
	})

	t.Run("no such booking", func(t *testing.T) {
		e := newChangeEnv(t)
		p := e.move(slotTomorrow(14))
		p.BookingID = uuid.New()
		_, err := e.repo.Reschedule(ctx, p)
		requireCode(t, err, apperr.NotFound)
	})
}

func TestConcurrentChangesAreOneChange(t *testing.T) {
	const requests = 10
	atOnce := func(request func() error) []error {
		errs := make([]error, requests)
		var wg sync.WaitGroup
		for i := range requests {
			wg.Go(func() { errs[i] = request() })
		}
		wg.Wait()
		return errs
	}
	requireOneChange := func(t *testing.T, e changeEnv) {
		t.Helper()
		got, err := e.repo.Get(context.Background(), e.booking.ID)
		require.NoError(t, err)
		require.Equal(t, int32(2), got.Version)
		require.Equal(t, 1, countEvents(t, e.events.ids))
	}

	t.Run("cancelling", func(t *testing.T) {
		e := newChangeEnv(t)
		for _, err := range atOnce(func() error {
			_, err := e.repo.UpdateStatus(context.Background(), e.booking.ID, domain.BookingCancelled)
			return err
		}) {
			require.NoError(t, err)
		}
		requireOneChange(t, e)
	})

	t.Run("moving", func(t *testing.T) {
		e := newChangeEnv(t)
		succeeded := 0
		for _, err := range atOnce(func() error {
			_, err := e.repo.Reschedule(context.Background(), e.move(slotTomorrow(14)))
			return err
		}) {
			if err == nil {
				succeeded++
				continue
			}
			requireCode(t, err, apperr.FailedPrecondition)
		}
		require.Equal(t, 1, succeeded)
		requireOneChange(t, e)
	})
}

// Bookings that race for a time get it or a conflict, never a deadlock.
func TestConcurrentMovesIntoTheSameTime(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	repo := newBookingRepo()

	race := func(moves ...domain.Reschedule) (succeeded int) {
		errs := make([]error, len(moves))
		var wg sync.WaitGroup
		for i, move := range moves {
			wg.Go(func() { _, errs[i] = repo.Reschedule(ctx, move) })
		}
		wg.Wait()
		for _, err := range errs {
			if err == nil {
				succeeded++
				continue
			}
			requireCode(t, err, apperr.AlreadyExists)
		}
		return succeeded
	}
	book := func(f fixture, startsAt time.Time) domain.Booking {
		b, err := repo.Create(ctx, newBooking(f, startsAt))
		require.NoError(t, err)
		return b
	}
	move := func(b domain.Booking, masterID uuid.UUID, to time.Time) domain.Reschedule {
		return domain.Reschedule{BookingID: b.ID, Version: b.Version, MasterID: masterID, StartsAt: to, EndsAt: to.Add(time.Hour)}
	}

	t.Run("one free time", func(t *testing.T) {
		f := newFixture(t)
		var moves []domain.Reschedule
		for hour := 9; hour < 15; hour++ {
			moves = append(moves, move(book(f, slotTomorrow(hour)), f.master.ID, slotTomorrow(17)))
		}
		require.Equal(t, 1, race(moves...))
	})

	t.Run("each other's times, of two masters", func(t *testing.T) {
		for range 20 {
			f, g := newFixture(t), newFixture(t)
			a, b := book(f, slotTomorrow(10)), book(g, slotTomorrow(10))
			require.Zero(t, race(move(a, g.master.ID, slotTomorrow(10)), move(b, f.master.ID, slotTomorrow(10))))
		}
	})
}

// A change that waited for another one starts from its result, the master
// included.
func TestChangeThatWaitedSeesTheOneBefore(t *testing.T) {
	ctx := context.Background()
	e := newChangeEnv(t)
	other, err := newMasterRepo().Create(ctx, domain.Master{Name: uniqueName("Master"), ServiceIDs: []uuid.UUID{e.service.ID}})
	require.NoError(t, err)

	tx, err := testPool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }() // after Commit it does nothing
	_, err = tx.Exec(ctx, `UPDATE bookings SET master_id = $2, version = 2 WHERE id = $1`, e.booking.ID, other.ID)
	require.NoError(t, err)

	type result struct {
		booking domain.Booking
		err     error
	}
	done := make(chan result, 1)
	go func() {
		b, err := e.repo.UpdateStatus(ctx, e.booking.ID, domain.BookingConfirmed)
		done <- result{b, err}
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := testPool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%LockBooking%')`).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 10*time.Millisecond)
	var released time.Time
	require.NoError(t, testPool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&released))
	require.NoError(t, tx.Commit(ctx))

	got := <-done
	require.NoError(t, got.err)
	require.Equal(t, int32(3), got.booking.Version)
	require.Equal(t, other.Name, got.booking.MasterName)
	require.Equal(t, other.Name, e.events.changes[0].Previous.MasterName)
	require.True(t, e.events.changes[0].At.After(released), "the time it was made, not asked for")
}

func TestChangesWithWebhookOffOnlyCount(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	repo := newBookingRepo()
	total := func() (n int) {
		require.NoError(t, testPool.QueryRow(ctx, `SELECT count(*) FROM outbox`).Scan(&n))
		return n
	}
	before := total()

	created, err := repo.Create(ctx, newBooking(newFixture(t), slotTomorrow(10)))
	require.NoError(t, err)
	confirmed, err := repo.UpdateStatus(ctx, created.ID, domain.BookingConfirmed)
	require.NoError(t, err)
	require.Equal(t, int32(2), confirmed.Version)
	moved, err := repo.Reschedule(ctx, domain.Reschedule{
		BookingID: created.ID, Version: 2, MasterID: created.MasterID,
		StartsAt: slotTomorrow(14), EndsAt: slotTomorrow(15),
	})
	require.NoError(t, err)
	require.Equal(t, int32(3), moved.Version)
	require.Equal(t, domain.BookingConfirmed, moved.Status, "moving keeps the status")
	require.Equal(t, before, total())
}

// The rules and the database together.
func TestRescheduleFromTheService(t *testing.T) {
	ctx := context.Background()
	e := newChangeEnv(t)
	hours, err := bookings_service.NewWorkingHours("UTC", "09:00", "19:00")
	require.NoError(t, err)
	service := bookings_service.NewService(e.repo, newServiceRepo(), newMasterRepo(), hours)
	slots := func() []time.Time {
		free, err := service.Slots(ctx, e.service.ID, nil, slotTomorrow(0).Format(time.DateOnly))
		require.NoError(t, err)
		return free
	}
	require.NotContains(t, slots(), slotTomorrow(10))

	_, err = service.Reschedule(ctx, bookings_service.RescheduleParams{
		BookingID: e.booking.ID, StartsAt: slotTomorrow(10).Add(30 * time.Minute),
	})
	require.NoError(t, err, "the booking does not stand in its own way")
	_, err = service.Reschedule(ctx, bookings_service.RescheduleParams{BookingID: e.booking.ID, StartsAt: slotTomorrow(14)})
	require.NoError(t, err)

	free := slots()
	require.Contains(t, free, slotTomorrow(10), "the old time can be booked")
	require.NotContains(t, free, slotTomorrow(14))

	t.Run("a service switched off since", func(t *testing.T) {
		off := e.service
		off.Active = false
		_, err := newServiceRepo().Update(ctx, off)
		require.NoError(t, err)
		other, err := newMasterRepo().Create(ctx, domain.Master{Name: uniqueName("Master"), ServiceIDs: []uuid.UUID{e.service.ID}})
		require.NoError(t, err)

		moved, err := service.Reschedule(ctx, bookings_service.RescheduleParams{
			BookingID: e.booking.ID, StartsAt: slotTomorrow(15), MasterID: &other.ID,
		})
		require.NoError(t, err)
		require.Equal(t, other.ID, moved.MasterID)
	})
}
