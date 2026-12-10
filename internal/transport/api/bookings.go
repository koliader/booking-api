package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	bookings_service "github.com/koliader/booking-api/internal/service/bookings"
)

// createBookingRequest is the booking form. Binding checks only the shape;
// the rules (lengths, phone format, opening hours) are the service's.
type createBookingRequest struct {
	ServiceID string    `json:"service_id" binding:"required,uuid"`
	MasterID  string    `json:"master_id" binding:"omitempty,uuid"`
	StartsAt  time.Time `json:"starts_at" binding:"required"`
	Name      string    `json:"name" binding:"required"`
	Phone     string    `json:"phone" binding:"required"`
	Comment   string    `json:"comment"`
}

func (s *Server) createBooking(ctx *gin.Context) {
	var req createBookingRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}

	params := bookings_service.CreateParams{
		// Both ids passed the uuid rule above.
		ServiceID:  uuid.MustParse(req.ServiceID),
		StartsAt:   req.StartsAt,
		ClientName: req.Name,
		Phone:      req.Phone,
		Comment:    req.Comment,
	}
	if req.MasterID != "" {
		id := uuid.MustParse(req.MasterID)
		params.MasterID = &id
	}

	booking, err := s.bookings.Create(ctx, params)
	if err != nil {
		fail(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, newBookingConfirmation(booking))
}
