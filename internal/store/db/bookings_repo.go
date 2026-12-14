package db

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
)

const bookingNotFound = "booking not found"

// BookingEventFunc describes a change of a booking as an event for the outbox.
type BookingEventFunc func(domain.BookingChange) (domain.Event, error)

type PostgresBookingRepository struct {
	store    *sqlc.Store
	onChange BookingEventFunc
}

// NewPostgresBookingRepository returns the repository. With onChange, every
// new or changed booking records the event it returns; nil records nothing.
func NewPostgresBookingRepository(store *sqlc.Store, onChange BookingEventFunc) *PostgresBookingRepository {
	return &PostgresBookingRepository{store: store, onChange: onChange}
}

// Create stores a booking with status new. A booking overlapping a live one
// of the same master is rejected by the database, also under concurrent
// requests, as apperr.AlreadyExists. The booking and its event are committed
// together or not at all.
func (r *PostgresBookingRepository) Create(ctx context.Context, b domain.NewBooking) (domain.Booking, error) {
	var created domain.Booking
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if err := q.LockMasters(ctx, []uuid.UUID{b.MasterID}); err != nil {
			return err
		}
		id, err := q.CreateBooking(ctx, sqlc.CreateBookingParams{
			ServiceID:  b.ServiceID,
			MasterID:   b.MasterID,
			ClientName: b.ClientName,
			Phone:      b.Phone,
			Comment:    b.Comment,
			StartsAt:   b.StartsAt,
			EndsAt:     b.EndsAt,
		})
		if err != nil {
			return err
		}
		created, err = getBooking(ctx, q, id)
		if err != nil {
			return err
		}
		return r.record(ctx, q, domain.BookingChange{Booking: created, At: created.CreatedAt})
	})
	if err != nil {
		return domain.Booking{}, translate(err, "create booking", bookingNotFound)
	}
	return created, nil
}

func (r *PostgresBookingRepository) Get(ctx context.Context, id uuid.UUID) (domain.Booking, error) {
	booking, err := getBooking(ctx, r.store.Queries, id)
	if err != nil {
		return domain.Booking{}, translate(err, "get booking", bookingNotFound)
	}
	return booking, nil
}

// List returns the bookings starting in [from, to), earliest first.
func (r *PostgresBookingRepository) List(ctx context.Context, from, to time.Time) ([]domain.Booking, error) {
	rows, err := r.store.ListBookings(ctx, sqlc.ListBookingsParams{FromTime: from, ToTime: to})
	if err != nil {
		return nil, translate(err, "list bookings", bookingNotFound)
	}
	bookings := make([]domain.Booking, len(rows))
	for i, row := range rows {
		bookings[i] = toBooking(row)
	}
	return bookings, nil
}

// UpdateStatus sets the status of the booking with id and returns it. A booking
// that already has it is returned as it is. Moving a cancelled booking back to
// live fails as apperr.AlreadyExists when its time has been taken since.
func (r *PostgresBookingRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.BookingStatus) (domain.Booking, error) {
	updated, err := r.change(ctx, id, func(q *sqlc.Queries, current domain.Booking) (time.Time, error) {
		if current.Status == status {
			return time.Time{}, errUnchanged
		}
		if err := q.LockMasters(ctx, []uuid.UUID{current.MasterID}); err != nil {
			return time.Time{}, err
		}
		return q.UpdateBookingStatus(ctx, sqlc.UpdateBookingStatusParams{ID: id, Status: string(status)})
	})
	if err != nil {
		return domain.Booking{}, translate(err, "update booking status", bookingNotFound)
	}
	return updated, nil
}

// Reschedule moves a booking and returns it. It fails as
// apperr.FailedPrecondition when the booking is no longer the version the caller
// has seen, and as apperr.AlreadyExists when the time is taken: the database
// checks that, also under concurrent requests.
func (r *PostgresBookingRepository) Reschedule(ctx context.Context, p domain.Reschedule) (domain.Booking, error) {
	updated, err := r.change(ctx, p.BookingID, func(q *sqlc.Queries, current domain.Booking) (time.Time, error) {
		if current.Version != p.Version {
			return time.Time{}, apperr.New(apperr.FailedPrecondition, "the booking has just been changed, try again")
		}
		// Both, or two bookings that swap masters wait for each other.
		if err := q.LockMasters(ctx, []uuid.UUID{current.MasterID, p.MasterID}); err != nil {
			return time.Time{}, err
		}
		return q.RescheduleBooking(ctx, sqlc.RescheduleBookingParams{
			ID:       p.BookingID,
			MasterID: p.MasterID,
			StartsAt: p.StartsAt,
			EndsAt:   p.EndsAt,
		})
	})
	if err != nil {
		return domain.Booking{}, translate(err, "reschedule booking", bookingNotFound)
	}
	return updated, nil
}

// errUnchanged is returned by an update that had nothing to do.
var errUnchanged = errors.New("booking unchanged")

// change runs update on the locked booking and records the event of the change,
// in one transaction. update returns when the change was made.
func (r *PostgresBookingRepository) change(ctx context.Context, id uuid.UUID, update func(q *sqlc.Queries, current domain.Booking) (time.Time, error)) (domain.Booking, error) {
	var result domain.Booking
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.LockBooking(ctx, id); err != nil {
			return err
		}
		previous, err := getBooking(ctx, q, id)
		if err != nil {
			return err
		}
		changedAt, err := update(q, previous)
		if errors.Is(err, errUnchanged) {
			result = previous
			return nil
		}
		if err != nil {
			return err
		}
		result, err = getBooking(ctx, q, id)
		if err != nil {
			return err
		}
		return r.record(ctx, q, domain.BookingChange{Booking: result, Previous: &previous, At: changedAt})
	})
	return result, err
}

// record stores the event of a change in the transaction q belongs to.
func (r *PostgresBookingRepository) record(ctx context.Context, q *sqlc.Queries, change domain.BookingChange) error {
	if r.onChange == nil {
		return nil
	}
	event, err := r.onChange(change)
	if err != nil {
		return err
	}
	return insertEvent(ctx, q, event)
}

// BusyIntervals returns the live bookings of the given masters that overlap
// [from, to), as the time each master is taken.
func (r *PostgresBookingRepository) BusyIntervals(ctx context.Context, masterIDs []uuid.UUID, from, to time.Time) ([]domain.Interval, error) {
	rows, err := r.store.ListBusyIntervals(ctx, sqlc.ListBusyIntervalsParams{
		MasterIds: masterIDs,
		FromTime:  from,
		ToTime:    to,
	})
	if err != nil {
		return nil, translate(err, "list busy intervals", bookingNotFound)
	}
	intervals := make([]domain.Interval, len(rows))
	for i, row := range rows {
		intervals[i] = domain.Interval{BookingID: row.ID, MasterID: row.MasterID, StartsAt: row.StartsAt, EndsAt: row.EndsAt}
	}
	return intervals, nil
}

func getBooking(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (domain.Booking, error) {
	row, err := q.GetBooking(ctx, id)
	if err != nil {
		return domain.Booking{}, err
	}
	return toBooking(sqlc.ListBookingsRow(row)), nil
}

func toBooking(row sqlc.ListBookingsRow) domain.Booking {
	return domain.Booking{
		ID:          row.ID,
		ServiceID:   row.ServiceID,
		ServiceName: row.ServiceName,
		MasterID:    row.MasterID,
		MasterName:  row.MasterName,
		ClientName:  row.ClientName,
		Phone:       row.Phone,
		Comment:     row.Comment,
		StartsAt:    row.StartsAt,
		EndsAt:      row.EndsAt,
		Status:      domain.BookingStatus(row.Status),
		CreatedAt:   row.CreatedAt,
		Version:     row.Version,
	}
}
