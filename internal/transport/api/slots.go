package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type slotsQuery struct {
	ServiceID string `form:"service_id" binding:"required,uuid"`
	MasterID  string `form:"master_id" binding:"omitempty,uuid"`
	Date      string `form:"date" binding:"required"`
}

type slotsResponse struct {
	Slots []time.Time `json:"slots"`
}

// listSlots answers when a service can be booked on a day, so the booking
// form offers only times that will be accepted.
func (s *Server) listSlots(ctx *gin.Context) {
	var q slotsQuery
	if err := ctx.ShouldBindQuery(&q); err != nil {
		badRequest(ctx, err)
		return
	}
	var masterID *uuid.UUID
	if q.MasterID != "" {
		id := uuid.MustParse(q.MasterID)
		masterID = &id
	}

	slots, err := s.bookings.Slots(ctx, uuid.MustParse(q.ServiceID), masterID, q.Date)
	if err != nil {
		fail(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, slotsResponse{Slots: slots})
}
