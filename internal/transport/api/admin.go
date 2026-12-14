package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/koliader/booking-api/internal/domain"
	bookings_service "github.com/koliader/booking-api/internal/service/bookings"
	masters_service "github.com/koliader/booking-api/internal/service/masters"
	services_service "github.com/koliader/booking-api/internal/service/services"
)

// Admin routes. Every handler here runs behind AdminMiddleware.

var errBadID = errors.New("id must be an id")

// pathID reads the :id path parameter.
func pathID(ctx *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		badRequest(ctx, errBadID)
		return uuid.Nil, false
	}
	return id, true
}

// services

// Pointers where zero is a valid value, so "missing" and "0"/"false" differ.
type createServiceRequest struct {
	Name        string `json:"name" binding:"required"`
	DurationMin int32  `json:"duration_min" binding:"required"`
	PriceCents  *int32 `json:"price_cents" binding:"required"`
	PriceFrom   bool   `json:"price_from"`
}

type updateServiceRequest struct {
	createServiceRequest
	Active *bool `json:"active" binding:"required"`
}

func (s *Server) listAllServices(ctx *gin.Context) {
	services, err := s.services.ListAll(ctx)
	if err != nil {
		fail(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, mapSlice(services, newAdminServiceResponse))
}

func (s *Server) createService(ctx *gin.Context) {
	var req createServiceRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}
	created, err := s.services.Create(ctx, services_service.CreateParams{
		Name:        req.Name,
		DurationMin: req.DurationMin,
		PriceCents:  *req.PriceCents,
		PriceFrom:   req.PriceFrom,
	})
	if err != nil {
		fail(ctx, err)
		return
	}
	log.Info().Stringer("service_id", created.ID).Msg("service created")
	ctx.JSON(http.StatusCreated, newAdminServiceResponse(created))
}

func (s *Server) updateService(ctx *gin.Context) {
	id, ok := pathID(ctx)
	if !ok {
		return
	}
	var req updateServiceRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}
	updated, err := s.services.Update(ctx, services_service.UpdateParams{
		ID:          id,
		Name:        req.Name,
		DurationMin: req.DurationMin,
		PriceCents:  *req.PriceCents,
		PriceFrom:   req.PriceFrom,
		Active:      *req.Active,
	})
	if err != nil {
		fail(ctx, err)
		return
	}
	log.Info().Stringer("service_id", updated.ID).Msg("service updated")
	ctx.JSON(http.StatusOK, newAdminServiceResponse(updated))
}

// masters

type createMasterRequest struct {
	Name       string   `json:"name" binding:"required"`
	ServiceIDs []string `json:"service_ids" binding:"dive,uuid"`
}

type updateMasterRequest struct {
	createMasterRequest
	Active *bool `json:"active" binding:"required"`
}

func (s *Server) listAllMasters(ctx *gin.Context) {
	masters, err := s.masters.ListAll(ctx)
	if err != nil {
		fail(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, mapSlice(masters, newAdminMasterResponse))
}

func (s *Server) createMaster(ctx *gin.Context) {
	var req createMasterRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}
	created, err := s.masters.Create(ctx, masters_service.CreateParams{
		Name:       req.Name,
		ServiceIDs: parseIDs(req.ServiceIDs),
	})
	if err != nil {
		fail(ctx, err)
		return
	}
	log.Info().Stringer("master_id", created.ID).Msg("master created")
	ctx.JSON(http.StatusCreated, newAdminMasterResponse(created))
}

func (s *Server) updateMaster(ctx *gin.Context) {
	id, ok := pathID(ctx)
	if !ok {
		return
	}
	var req updateMasterRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}
	updated, err := s.masters.Update(ctx, masters_service.UpdateParams{
		ID:         id,
		Name:       req.Name,
		Active:     *req.Active,
		ServiceIDs: parseIDs(req.ServiceIDs),
	})
	if err != nil {
		fail(ctx, err)
		return
	}
	log.Info().Stringer("master_id", updated.ID).Msg("master updated")
	ctx.JSON(http.StatusOK, newAdminMasterResponse(updated))
}

// parseIDs converts ids that already passed the uuid rule.
func parseIDs(ids []string) []uuid.UUID {
	out := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		out[i] = uuid.MustParse(id)
	}
	return out
}

// bookings

type listBookingsQuery struct {
	Date string `form:"date" binding:"required"`
}

type updateStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

type rescheduleRequest struct {
	StartsAt time.Time `json:"starts_at" binding:"required"`
	MasterID string    `json:"master_id" binding:"omitempty,uuid"`
}

func (s *Server) listBookings(ctx *gin.Context) {
	var q listBookingsQuery
	if err := ctx.ShouldBindQuery(&q); err != nil {
		badRequest(ctx, err)
		return
	}
	bookings, err := s.bookings.ListDay(ctx, q.Date)
	if err != nil {
		fail(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, mapSlice(bookings, newAdminBookingResponse))
}

func (s *Server) updateBookingStatus(ctx *gin.Context) {
	id, ok := pathID(ctx)
	if !ok {
		return
	}
	var req updateStatusRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}
	updated, err := s.bookings.UpdateStatus(ctx, id, domain.BookingStatus(req.Status))
	if err != nil {
		fail(ctx, err)
		return
	}
	logBooking(updated, "booking status set")
	ctx.JSON(http.StatusOK, newAdminBookingResponse(updated))
}

func (s *Server) rescheduleBooking(ctx *gin.Context) {
	id, ok := pathID(ctx)
	if !ok {
		return
	}
	var req rescheduleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		badRequest(ctx, err)
		return
	}
	params := bookings_service.RescheduleParams{BookingID: id, StartsAt: req.StartsAt}
	if req.MasterID != "" {
		masterID := uuid.MustParse(req.MasterID) // passed the uuid rule
		params.MasterID = &masterID
	}
	updated, err := s.bookings.Reschedule(ctx, params)
	if err != nil {
		fail(ctx, err)
		return
	}
	logBooking(updated, "booking moved")
	ctx.JSON(http.StatusOK, newAdminBookingResponse(updated))
}
