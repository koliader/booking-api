// Package domain holds the types the service works with. It depends on
// nothing else in the service: the store converts its rows into these, and
// the transport converts these into responses.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// Service is something the salon offers.
type Service struct {
	ID          uuid.UUID
	Name        string
	DurationMin int32
	PriceCents  int32
	// PriceFrom marks a starting price, settled in the salon.
	PriceFrom bool
	Active    bool
}

// Duration is how long one booking of the service takes.
func (s Service) Duration() time.Duration {
	return time.Duration(s.DurationMin) * time.Minute
}

// Master is a person who performs services.
type Master struct {
	ID     uuid.UUID
	Name   string
	Active bool
	// ServiceIDs are the services the master performs.
	ServiceIDs []uuid.UUID
}

type BookingStatus string

const (
	BookingNew       BookingStatus = "new"
	BookingConfirmed BookingStatus = "confirmed"
	BookingCancelled BookingStatus = "cancelled"
)

// Valid reports whether s is one of the known statuses.
func (s BookingStatus) Valid() bool {
	switch s {
	case BookingNew, BookingConfirmed, BookingCancelled:
		return true
	}
	return false
}

// Booking is a client's appointment with a master.
type Booking struct {
	ID          uuid.UUID
	ServiceID   uuid.UUID
	ServiceName string
	MasterID    uuid.UUID
	MasterName  string
	ClientName  string
	Phone       string
	Comment     string
	StartsAt    time.Time
	EndsAt      time.Time
	Status      BookingStatus
	CreatedAt   time.Time
	// Version is 1 for a new booking and grows by one with every change.
	Version int32
}

// BookingChange is one change of a booking: it was created, got another status
// or was moved.
type BookingChange struct {
	Booking Booking
	// Previous is the booking before the change; nil for a new one.
	Previous *Booking
	At       time.Time
}

// Reschedule moves a booking to another time and, possibly, another master.
type Reschedule struct {
	BookingID uuid.UUID
	// Version is the one the decision to move was based on.
	Version  int32
	MasterID uuid.UUID
	StartsAt time.Time
	EndsAt   time.Time
}

// NewBooking is a booking to be created; the store assigns its ID and status.
type NewBooking struct {
	ServiceID  uuid.UUID
	MasterID   uuid.UUID
	ClientName string
	Phone      string
	Comment    string
	StartsAt   time.Time
	EndsAt     time.Time
}

// Interval is the time a master is taken by a live booking.
type Interval struct {
	BookingID uuid.UUID
	MasterID  uuid.UUID
	StartsAt  time.Time
	EndsAt    time.Time
}

// Event is a change to be announced to the webhook receiver.
type Event struct {
	// ID is the same on every attempt: the receiver drops repeats by it.
	ID   uuid.UUID
	Type string
	// Payload is the request body, fixed when the event is recorded.
	Payload []byte
	// Attempt numbers the delivery attempt the event was claimed for, from 1.
	Attempt int32
}

// EventBacklog counts the events the receiver does not have yet.
type EventBacklog struct {
	Pending int64
	// Failed events are no longer sent until someone requeues them.
	Failed int64
	// OldestPendingAt is when the pending event waiting the longest was
	// recorded; zero when there is none.
	OldestPendingAt time.Time
}
