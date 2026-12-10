package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/config"
)

func TestIPLimiter(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	l := newIPLimiter(time.Minute, 2)
	l.now = func() time.Time { return now }

	ok, _ := l.reserve("1.1.1.1")
	require.True(t, ok)
	ok, _ = l.reserve("1.1.1.1")
	require.True(t, ok)
	ok, wait := l.reserve("1.1.1.1")
	require.False(t, ok, "the burst is spent")
	require.Equal(t, time.Minute, wait)

	ok, _ = l.reserve("2.2.2.2")
	require.True(t, ok, "another client has its own bucket")

	now = now.Add(time.Minute)
	ok, _ = l.reserve("1.1.1.1")
	require.True(t, ok, "a token comes back after a minute")

	now = now.Add(idleTTL + time.Second)
	l.reserve("3.3.3.3")
	require.NotContains(t, l.clients, "2.2.2.2", "idle clients are forgotten")
}

func postFrom(s *Server, remoteAddr, forwardedFor, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteAddr
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	s.router.ServeHTTP(rec, req)
	return rec
}

func TestLoginIsRateLimited(t *testing.T) {
	s := newTestServer(&fakeBookings{})
	body := `{"login": "admin", "password": "guess"}`

	for i := range loginLimit.burst {
		// A forged X-Forwarded-For must not buy a fresh bucket: no proxy is trusted.
		rec := postFrom(s, "203.0.113.7:5000", uuid.NewString(), "/auth/login", body)
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d", i+1)
	}
	rec := postFrom(s, "203.0.113.7:5000", "198.51.100.1", "/auth/login", body)
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Equal(t, "60", rec.Header().Get("Retry-After"))
	require.JSONEq(t, `{"error": "too many requests, try again later"}`, rec.Body.String())

	rec = postFrom(s, "203.0.113.8:5000", "", "/auth/login", body)
	require.Equal(t, http.StatusUnauthorized, rec.Code, "another client is not affected")
}

func TestTrustedProxyForwardsClientIP(t *testing.T) {
	s := mustServer(config.Config{Environment: "test", TrustedProxies: "10.0.0.1"}, Services{
		Bookings: &fakeBookings{}, Auth: fakeAuth{}, Tokens: fakeTokens{},
	})
	body := `{"login": "admin", "password": "guess"}`

	for range loginLimit.burst {
		postFrom(s, "10.0.0.1:443", "203.0.113.7", "/auth/login", body)
	}
	require.Equal(t, http.StatusTooManyRequests, postFrom(s, "10.0.0.1:443", "203.0.113.7", "/auth/login", body).Code)
	require.Equal(t, http.StatusUnauthorized, postFrom(s, "10.0.0.1:443", "203.0.113.9", "/auth/login", body).Code,
		"behind the proxy each client has its own limit")
}

func TestBadTrustedProxyFailsStartup(t *testing.T) {
	_, err := NewServer(config.Config{Environment: "test", TrustedProxies: "not-an-ip"}, Services{})
	require.Error(t, err)
}

func TestCORS(t *testing.T) {
	s := mustServer(config.Config{Environment: "test", CORSOrigins: "https://salon.example"}, Services{
		Health: newTestServer(&fakeBookings{}).health,
	})

	preflight := func(origin string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodOptions, "/bookings", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "Content-Type")
		s.router.ServeHTTP(rec, req)
		return rec
	}

	rec := preflight("https://salon.example")
	require.Equal(t, http.StatusNoContent, rec.Code)
	require.Equal(t, "https://salon.example", rec.Header().Get("Access-Control-Allow-Origin"))

	rec = preflight("https://evil.example")
	require.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
}
