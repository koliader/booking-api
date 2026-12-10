package api

import (
	"time"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
)

// Response bodies. They are kept apart from the domain types so that a field
// added to the domain is not published until it is added here.

type serviceResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	DurationMin int32     `json:"duration_min"`
	PriceCents  int32     `json:"price_cents"`
	PriceFrom   bool      `json:"price_from"`
}

func newServiceResponse(s domain.Service) serviceResponse {
	return serviceResponse{
		ID:          s.ID,
		Name:        s.Name,
		DurationMin: s.DurationMin,
		PriceCents:  s.PriceCents,
		PriceFrom:   s.PriceFrom,
	}
}

type masterResponse struct {
	ID         uuid.UUID   `json:"id"`
	Name       string      `json:"name"`
	ServiceIDs []uuid.UUID `json:"service_ids"`
}

func newMasterResponse(m domain.Master) masterResponse {
	return masterResponse{ID: m.ID, Name: m.Name, ServiceIDs: m.ServiceIDs}
}

// bookingConfirmation is what the client who booked sees: what, with whom
// and when. Their own contact details are not echoed back.
type bookingConfirmation struct {
	ID          uuid.UUID `json:"id"`
	ServiceID   uuid.UUID `json:"service_id"`
	ServiceName string    `json:"service_name"`
	MasterID    uuid.UUID `json:"master_id"`
	MasterName  string    `json:"master_name"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Status      string    `json:"status"`
}

func newBookingConfirmation(b domain.Booking) bookingConfirmation {
	return bookingConfirmation{
		ID:          b.ID,
		ServiceID:   b.ServiceID,
		ServiceName: b.ServiceName,
		MasterID:    b.MasterID,
		MasterName:  b.MasterName,
		// UTC, so the response does not depend on the server's time zone.
		StartsAt: b.StartsAt.UTC(),
		EndsAt:   b.EndsAt.UTC(),
		Status:   string(b.Status),
	}
}

func mapSlice[T, R any](items []T, f func(T) R) []R {
	out := make([]R, len(items))
	for i, item := range items {
		out[i] = f(item)
	}
	return out
}
