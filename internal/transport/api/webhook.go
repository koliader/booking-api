package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

type webhookStatusResponse struct {
	Enabled bool  `json:"enabled"`
	Pending int64 `json:"pending"`
	Failed  int64 `json:"failed"`
	// OldestPendingAt is null when nothing is waiting.
	OldestPendingAt *time.Time `json:"oldest_pending_at"`
}

func (s *Server) webhookStatus(ctx *gin.Context) {
	backlog, err := s.outbox.Backlog(ctx)
	if err != nil {
		fail(ctx, err)
		return
	}
	res := webhookStatusResponse{
		Enabled: s.config.WebhookEnabled(),
		Pending: backlog.Pending,
		Failed:  backlog.Failed,
	}
	if !backlog.OldestPendingAt.IsZero() {
		oldest := backlog.OldestPendingAt.UTC()
		res.OldestPendingAt = &oldest
	}
	ctx.JSON(http.StatusOK, res)
}

type retryWebhookResponse struct {
	Requeued int64 `json:"requeued"`
}

func (s *Server) retryWebhook(ctx *gin.Context) {
	requeued, err := s.outbox.RequeueFailed(ctx)
	if err != nil {
		fail(ctx, err)
		return
	}
	log.Info().Int64("events", requeued).Msg("webhook: failed events requeued")
	ctx.JSON(http.StatusOK, retryWebhookResponse{Requeued: requeued})
}
