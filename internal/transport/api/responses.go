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

// Admin views: what the public sees plus the state the public does not.

type adminServiceResponse struct {
	serviceResponse
	Active bool `json:"active"`
}

func newAdminServiceResponse(s domain.Service) adminServiceResponse {
	return adminServiceResponse{serviceResponse: newServiceResponse(s), Active: s.Active}
}

type adminMasterResponse struct {
	masterResponse
	Active bool `json:"active"`
}

func newAdminMasterResponse(m domain.Master) adminMasterResponse {
	return adminMasterResponse{masterResponse: newMasterResponse(m), Active: m.Active}
}

// adminBookingResponse adds the client's contact details, which only the
// salon may read.
type adminBookingResponse struct {
	bookingConfirmation
	ClientName string    `json:"client_name"`
	Phone      string    `json:"phone"`
	Comment    string    `json:"comment"`
	CreatedAt  time.Time `json:"created_at"`
}

func newAdminBookingResponse(b domain.Booking) adminBookingResponse {
	return adminBookingResponse{
		bookingConfirmation: newBookingConfirmation(b),
		ClientName:          b.ClientName,
		Phone:               b.Phone,
		Comment:             b.Comment,
		CreatedAt:           b.CreatedAt.UTC(),
	}
}
