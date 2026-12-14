package db

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
)

const bookingNotFound = "booking not found"

// BookingEventFunc describes a new booking as an event for the outbox.
type BookingEventFunc func(domain.Booking) (domain.Event, error)

type PostgresBookingRepository struct {
	store     *sqlc.Store
	onCreated BookingEventFunc
}

// NewPostgresBookingRepository returns the repository. With onCreated, every
// new booking records the event it returns; nil records nothing.
func NewPostgresBookingRepository(store *sqlc.Store, onCreated BookingEventFunc) *PostgresBookingRepository {
	return &PostgresBookingRepository{store: store, onCreated: onCreated}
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
		row, err := q.GetBooking(ctx, id)
		if err != nil {
			return err
		}
		created = toBooking(sqlc.ListBookingsRow(row))
		if r.onCreated == nil {
			return nil
		}
		event, err := r.onCreated(created)
		if err != nil {
			return err
		}
		return insertEvent(ctx, q, event)
	})
	if err != nil {
		return domain.Booking{}, translate(err, "create booking", bookingNotFound)
	}
	return created, nil
}

func (r *PostgresBookingRepository) Get(ctx context.Context, id uuid.UUID) (domain.Booking, error) {
	row, err := r.store.GetBooking(ctx, id)
	if err != nil {
		return domain.Booking{}, translate(err, "get booking", bookingNotFound)
	}
	return toBooking(sqlc.ListBookingsRow(row)), nil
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

// UpdateStatus sets the status of the booking with id and returns it. Moving
// a cancelled booking back to live fails as apperr.AlreadyExists when its
// time has been taken since.
func (r *PostgresBookingRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.BookingStatus) (domain.Booking, error) {
	var updated domain.Booking
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.UpdateBookingStatus(ctx, sqlc.UpdateBookingStatusParams{ID: id, Status: string(status)}); err != nil {
			return err
		}
		row, err := q.GetBooking(ctx, id)
		if err != nil {
			return err
		}
		updated = toBooking(sqlc.ListBookingsRow(row))
		return nil
	})
	if err != nil {
		return domain.Booking{}, translate(err, "update booking status", bookingNotFound)
	}
	return updated, nil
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
		intervals[i] = domain.Interval{MasterID: row.MasterID, StartsAt: row.StartsAt, EndsAt: row.EndsAt}
	}
	return intervals, nil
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
	}
}
