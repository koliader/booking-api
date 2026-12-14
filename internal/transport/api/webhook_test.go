package api

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/config"
	"github.com/koliader/booking-api/internal/domain"
)

func TestWebhookStatus(t *testing.T) {
	sofia := time.FixedZone("EET", 2*60*60)
	tests := []struct {
		name    string
		url     string
		backlog domain.EventBacklog
		want    string
	}{
		{"off", "", domain.EventBacklog{},
			`{"enabled": false, "pending": 0, "failed": 0, "oldest_pending_at": null}`},
		{"stuck", "https://hooks.example.com",
			domain.EventBacklog{Pending: 3, Failed: 2, OldestPendingAt: time.Date(2026, 12, 14, 10, 0, 0, 0, sofia)},
			`{"enabled": true, "pending": 3, "failed": 2, "oldest_pending_at": "2026-12-14T08:00:00Z"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := mustServer(config.Config{Environment: "test", WebhookURL: tt.url}, Services{
				Outbox: fakeOutbox{backlog: tt.backlog}, Tokens: fakeTokens{},
			})
			rec := doAs(s, "admin-token", http.MethodGet, "/webhook/status", "")
			require.Equal(t, http.StatusOK, rec.Code)
			require.JSONEq(t, tt.want, rec.Body.String())
		})
	}
}

func TestRetryWebhook(t *testing.T) {
	s := mustServer(config.Config{Environment: "test"}, Services{
		Outbox: fakeOutbox{requeued: 2}, Tokens: fakeTokens{},
	})
	rec := doAs(s, "admin-token", http.MethodPost, "/webhook/retry", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"requeued": 2}`, rec.Body.String())
}

func TestWebhookRoutesHideTheCauseOfAFailure(t *testing.T) {
	s := mustServer(config.Config{Environment: "test"}, Services{
		Outbox: fakeOutbox{err: errors.New("connection refused")}, Tokens: fakeTokens{},
	})
	for path, method := range map[string]string{"/webhook/status": http.MethodGet, "/webhook/retry": http.MethodPost} {
		rec := doAs(s, "admin-token", method, path, "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		require.NotContains(t, rec.Body.String(), "connection refused")
	}
}
