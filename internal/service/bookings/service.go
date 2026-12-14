// Package bookings_service takes and manages clients' appointments.
package bookings_service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
)

const (
	// Bookings start on the half hour, so the day splits into slots the form
	// can offer and the admin can read at a glance.
	slotStep = 30 * time.Minute

	// Match the bookings_*_check constraints in the migration.
	minClientNameLength = 2
	maxClientNameLength = 100
	maxCommentLength    = 500
	minPhoneDigits      = 6
	maxPhoneLength      = 20
)

// Repository is the slice of booking storage this service uses.
type Repository interface {
	Create(ctx context.Context, b domain.NewBooking) (domain.Booking, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Booking, error)
	List(ctx context.Context, from, to time.Time) ([]domain.Booking, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status domain.BookingStatus) (domain.Booking, error)
	Reschedule(ctx context.Context, p domain.Reschedule) (domain.Booking, error)
	BusyIntervals(ctx context.Context, masterIDs []uuid.UUID, from, to time.Time) ([]domain.Interval, error)
}

// ServiceReader looks up what is being booked.
type ServiceReader interface {
	Get(ctx context.Context, id uuid.UUID) (domain.Service, error)
}

// MasterReader finds who can perform a service.
type MasterReader interface {
	Get(ctx context.Context, id uuid.UUID) (domain.Master, error)
	ListForService(ctx context.Context, serviceID uuid.UUID) ([]domain.Master, error)
}

type Service struct {
	bookings Repository
	services ServiceReader
	masters  MasterReader
	hours    WorkingHours
	// now is the clock; tests replace it.
	now func() time.Time
}

func NewService(bookings Repository, services ServiceReader, masters MasterReader, hours WorkingHours) *Service {
	return &Service{
		bookings: bookings,
		services: services,
		masters:  masters,
		hours:    hours,
		now:      time.Now,
	}
}

// CreateParams is a client's booking request. MasterID is optional: without
// it, any master who performs the service and is free at that time is taken.
type CreateParams struct {
	ServiceID  uuid.UUID
	MasterID   *uuid.UUID
	StartsAt   time.Time
	ClientName string
	Phone      string
	Comment    string
}

// RescheduleParams asks to move a booking. MasterID is optional: without it the
// master stays the same, because the client booked with that one.
type RescheduleParams struct {
	BookingID uuid.UUID
	MasterID  *uuid.UUID
	StartsAt  time.Time
}
