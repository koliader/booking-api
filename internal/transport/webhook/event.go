// Package webhook announces bookings and their changes to one HTTP receiver: it
// builds the event recorded with a change, and delivers recorded events, signed,
// until the receiver accepts them.
package webhook

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
)

const (
	bookingCreated     = "booking.created"
	bookingConfirmed   = "booking.confirmed"
	bookingCancelled   = "booking.cancelled"
	bookingReopened    = "booking.reopened"
	bookingRescheduled = "booking.rescheduled"
)

// The request body. Receivers depend on these names.
type eventBody struct {
	ID         uuid.UUID   `json:"id"`
	Type       string      `json:"type"`
	OccurredAt time.Time   `json:"occurred_at"`
	Data       bookingData `json:"data"`
}

// bookingData is the whole booking after the change, whatever the change was: a
// receiver can act on it without having seen the events before.
type bookingData struct {
	BookingID  uuid.UUID `json:"booking_id"`
	ClientName string    `json:"client_name"`
	Phone      string    `json:"phone"`
	Comment    string    `json:"comment"`
	Service    string    `json:"service"`
	Master     string    `json:"master"`
	// In UTC; Timezone is for showing them as the salon's local time.
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Timezone string    `json:"timezone"`
	Status   string    `json:"status"`
	// Version orders the events of one booking, which may arrive in any order.
	Version  int32         `json:"version"`
	Previous *previousData `json:"previous,omitempty"`
}

// previousData is what the change replaced: the time and the master of a moved
// booking, the status of a reopened one.
type previousData struct {
	StartsAt *time.Time `json:"starts_at,omitempty"`
	EndsAt   *time.Time `json:"ends_at,omitempty"`
	Master   string     `json:"master,omitempty"`
	Status   string     `json:"status,omitempty"`
}

// BookingEvent describes a change of a booking. timezone is the salon's, an IANA
// name.
func BookingEvent(change domain.BookingChange, timezone string) (domain.Event, error) {
	id := uuid.New()
	b := change.Booking
	eventType, previous := describe(change)
	payload, err := json.Marshal(eventBody{
		ID:         id,
		Type:       eventType,
		OccurredAt: change.At.UTC(),
		Data: bookingData{
			BookingID:  b.ID,
			ClientName: b.ClientName,
			Phone:      b.Phone,
			Comment:    b.Comment,
			Service:    b.ServiceName,
			Master:     b.MasterName,
			StartsAt:   b.StartsAt.UTC(),
			EndsAt:     b.EndsAt.UTC(),
			Timezone:   timezone,
			Status:     string(b.Status),
			Version:    b.Version,
			Previous:   previous,
		},
	})
	if err != nil {
		return domain.Event{}, fmt.Errorf("encode %s event: %w", eventType, err)
	}
	return domain.Event{ID: id, Type: eventType, Payload: payload}, nil
}

// describe names the change and tells what it replaced, when the receiver cannot
// do without it.
func describe(change domain.BookingChange) (eventType string, previous *previousData) {
	before := change.Previous
	if before == nil {
		return bookingCreated, nil
	}
	if before.Status == change.Booking.Status {
		startsAt, endsAt := before.StartsAt.UTC(), before.EndsAt.UTC()
		return bookingRescheduled, &previousData{StartsAt: &startsAt, EndsAt: &endsAt, Master: before.MasterName}
	}
	switch change.Booking.Status {
	case domain.BookingConfirmed:
		return bookingConfirmed, nil
	case domain.BookingCancelled:
		return bookingCancelled, nil
	default:
		return bookingReopened, &previousData{Status: string(before.Status)}
	}
}
