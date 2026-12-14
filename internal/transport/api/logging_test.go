package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/config"
	"github.com/koliader/booking-api/internal/domain"
)

const bookingBody = `{"service_id":"11111111-1111-1111-1111-111111111111",
	"starts_at":"2027-01-12T10:00:00+02:00","name":"Secret Name","phone":"+359 88 000 0001","comment":"Secret comment"}`

// captureLog collects what is logged until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	previous := log.Logger
	log.Logger = zerolog.New(&out)
	t.Cleanup(func() { log.Logger = previous })
	return &out
}

func logLines(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for decoder := json.NewDecoder(out); decoder.More(); {
		var line map[string]any
		require.NoError(t, decoder.Decode(&line))
		lines = append(lines, line)
	}
	return lines
}

func TestBookingIsLoggedWithoutClientDetails(t *testing.T) {
	out := captureLog(t)
	id := uuid.New()
	server := newTestServer(&fakeBookings{result: domain.Booking{
		ID: id, ClientName: "Secret Name", Phone: "+359 88 000 0001", Comment: "Secret comment",
		StartsAt: time.Now(), Status: "new", Version: 1,
	}})

	require.Equal(t, http.StatusCreated, do(server, http.MethodPost, "/bookings", bookingBody).Code)

	require.NotContains(t, out.String(), "Secret")
	require.NotContains(t, out.String(), "359")
	lines := logLines(t, out)
	require.Len(t, lines, 2)
	require.Equal(t, "booking created", lines[0]["message"])
	require.Equal(t, id.String(), lines[0]["booking_id"])
	require.Equal(t, "info", lines[1]["level"])
}

func TestFailuresAreLoggedWithReason(t *testing.T) {
	tests := []struct {
		name, method, path, body string
		err                      error
		wantLevel, wantReason    string
		wantStatus               int
	}{
		{"taken slot", http.MethodPost, "/bookings", bookingBody,
			apperr.New(apperr.AlreadyExists, "this time is already taken"),
			"warn", "this time is already taken", http.StatusConflict},
		{"database failure", http.MethodPost, "/bookings", bookingBody,
			errors.New("connection refused"), "error", "connection refused", http.StatusInternalServerError},
		{"invalid body", http.MethodPost, "/bookings", `{}`, nil,
			"warn", "service id is required", http.StatusBadRequest},
		{"wrong password", http.MethodPost, "/auth/login", `{"login":"admin","password":"Secret"}`, nil,
			"warn", "invalid login or password", http.StatusUnauthorized},
		{"no token", http.MethodGet, "/bookings", "", nil,
			"warn", "missing or malformed bearer token", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := captureLog(t)
			rec := do(newTestServer(&fakeBookings{err: tt.err}), tt.method, tt.path, tt.body)

			require.Equal(t, tt.wantStatus, rec.Code)
			require.NotContains(t, out.String(), "Secret")
			lines := logLines(t, out)
			require.Len(t, lines, 1)
			require.Equal(t, tt.wantLevel, lines[0]["level"])
			require.Equal(t, tt.wantReason, lines[0]["reason"])
			require.EqualValues(t, tt.wantStatus, lines[0]["status"])
		})
	}
}

func TestHealthIsLoggedOnlyWhenItFails(t *testing.T) {
	out := captureLog(t)
	healthy := func(context.Context) error { return nil }
	do(mustServer(config.Config{Environment: "test"}, Services{Health: healthy}), http.MethodGet, "/health", "")
	require.Empty(t, out.String())

	down := func(context.Context) error { return errors.New("connection refused") }
	do(mustServer(config.Config{Environment: "test"}, Services{Health: down}), http.MethodGet, "/health", "")
	require.Contains(t, out.String(), "connection refused")
}

func TestPanicIsLoggedAsServerError(t *testing.T) {
	out := captureLog(t)
	panics := func(context.Context) error { panic("boom") }
	rec := do(mustServer(config.Config{Environment: "test"}, Services{Health: panics}), http.MethodGet, "/health", "")

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	lines := logLines(t, out)
	require.Len(t, lines, 1)
	require.Equal(t, "error", lines[0]["level"])
}

func TestRateLimitedClientIsLogged(t *testing.T) {
	out := captureLog(t)
	server := newTestServer(&fakeBookings{})
	for range loginLimit.burst + 1 {
		postFrom(server, "203.0.113.7:1000", "", "/auth/login", `{"login":"admin","password":"x"}`)
	}
	lines := logLines(t, out)
	require.NotContains(t, lines[0], "client_ip")
	require.Equal(t, "203.0.113.7", lines[len(lines)-1]["client_ip"])
}
