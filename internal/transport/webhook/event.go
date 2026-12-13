// Package webhook announces new bookings to one HTTP receiver: it builds the
// event recorded with a booking, and delivers recorded events, signed, until
// the receiver accepts them.
package webhook

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
)

const bookingCreatedType = "booking.created"

// The request body. Receivers depend on these names.
type eventBody struct {
	ID         uuid.UUID   `json:"id"`
	Type       string      `json:"type"`
	OccurredAt time.Time   `json:"occurred_at"`
	Data       bookingData `json:"data"`
}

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
}

// BookingCreated describes a new booking. timezone is the salon's, an IANA name.
func BookingCreated(b domain.Booking, timezone string) (domain.Event, error) {
	id := uuid.New()
	payload, err := json.Marshal(eventBody{
		ID:         id,
		Type:       bookingCreatedType,
		OccurredAt: b.CreatedAt.UTC(),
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
		},
	})
	if err != nil {
		return domain.Event{}, fmt.Errorf("encode %s event: %w", bookingCreatedType, err)
	}
	return domain.Event{ID: id, Type: bookingCreatedType, Payload: payload}, nil
}
