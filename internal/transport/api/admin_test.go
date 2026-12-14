package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

func TestAdminRoutesNeedAnAdminToken(t *testing.T) {
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/services/all", ""},
		{http.MethodPost, "/services", `{}`},
		{http.MethodPut, "/services/" + uuid.NewString(), `{}`},
		{http.MethodGet, "/masters/all", ""},
		{http.MethodPost, "/masters", `{}`},
		{http.MethodPut, "/masters/" + uuid.NewString(), `{}`},
		{http.MethodGet, "/bookings?date=2026-12-11", ""},
		{http.MethodPatch, "/bookings/" + uuid.NewString() + "/status", `{}`},
		{http.MethodPatch, "/bookings/" + uuid.NewString() + "/time", `{}`},
		{http.MethodGet, "/webhook/status", ""},
		{http.MethodPost, "/webhook/retry", ""},
	}
	headers := []struct {
		name       string
		header     string
		wantStatus int
		wantError  string
	}{
		{"no header", "", http.StatusUnauthorized, "missing or malformed bearer token"},
		{"not bearer", "Basic YWRtaW46cGFzcw==", http.StatusUnauthorized, "missing or malformed bearer token"},
		{"invalid token", "Bearer forged", http.StatusUnauthorized, "invalid or expired token"},
		{"not an admin", "Bearer client-token", http.StatusForbidden, "no access"},
	}

	s := newTestServer(&fakeBookings{})
	for _, r := range routes {
		for _, h := range headers {
			t.Run(r.method+" "+r.path+"/"+h.name, func(t *testing.T) {
				rec := doWithHeader(s, h.header, r.method, r.path, r.body)
				require.Equal(t, h.wantStatus, rec.Code)
				require.JSONEq(t, `{"error": `+quote(h.wantError)+`}`, rec.Body.String())
			})
		}
	}
}

func TestLogin(t *testing.T) {
	s := newTestServer(&fakeBookings{})

	rec := do(s, http.MethodPost, "/auth/login", `{"login": "admin", "password": "right-password"}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"access_token": "issued-token", "expires_at": "2026-12-11T00:00:00Z"}`, rec.Body.String())

	rec = do(s, http.MethodPost, "/auth/login", `{"login": "admin", "password": "guess"}`)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.JSONEq(t, `{"error": "invalid login or password"}`, rec.Body.String())

	rec = do(s, http.MethodPost, "/auth/login", `{"login": "admin"}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"error": "password is required"}`, rec.Body.String())
}

func TestAdminListBookingsShowsClientDetails(t *testing.T) {
	startsAt := time.Date(2026, 12, 11, 8, 30, 0, 0, time.UTC)
	bookings := &fakeBookings{result: domain.Booking{
		ID:          uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		ServiceID:   uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		ServiceName: "Педикюр",
		MasterID:    uuid.MustParse("33333333-3333-3333-3333-333333333333"),
		MasterName:  "Елена",
		ClientName:  "Ivana",
		Phone:       "+359 88 812 3456",
		Comment:     "first visit",
		StartsAt:    startsAt,
		EndsAt:      startsAt.Add(time.Hour),
		Status:      domain.BookingNew,
		CreatedAt:   startsAt.Add(-24 * time.Hour),
	}}

	rec := doAs(newTestServer(bookings), "admin-token", http.MethodGet, "/bookings?date=2026-12-11", "")

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "2026-12-11", bookings.listDate)
	require.JSONEq(t, `[{
		"id": "22222222-2222-2222-2222-222222222222",
		"service_id": "11111111-1111-1111-1111-111111111111",
		"service_name": "Педикюр",
		"master_id": "33333333-3333-3333-3333-333333333333",
		"master_name": "Елена",
		"starts_at": "2026-12-11T08:30:00Z",
		"ends_at": "2026-12-11T09:30:00Z",
		"status": "new",
		"client_name": "Ivana",
		"phone": "+359 88 812 3456",
		"comment": "first visit",
		"created_at": "2026-12-10T08:30:00Z"
	}]`, rec.Body.String())
}

func TestAdminListBookingsNeedsDate(t *testing.T) {
	rec := doAs(newTestServer(&fakeBookings{}), "admin-token", http.MethodGet, "/bookings", "")

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"error": "date is required"}`, rec.Body.String())
}

func TestAdminUpdateBookingStatus(t *testing.T) {
	bookings := &fakeBookings{}
	id := uuid.New()

	rec := doAs(newTestServer(bookings), "admin-token", http.MethodPatch,
		"/bookings/"+id.String()+"/status", `{"status": "confirmed"}`)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, domain.BookingConfirmed, bookings.newStatus)

	rec = doAs(newTestServer(bookings), "admin-token", http.MethodPatch,
		"/bookings/not-an-id/status", `{"status": "confirmed"}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"error": "id must be an id"}`, rec.Body.String())
}

func TestAdminRescheduleBooking(t *testing.T) {
	id, masterID := uuid.New(), uuid.New()
	path := "/bookings/" + id.String() + "/time"
	patch := func(bookings *fakeBookings, path, body string) *httptest.ResponseRecorder {
		return doAs(newTestServer(bookings), "admin-token", http.MethodPatch, path, body)
	}

	bookings := &fakeBookings{}
	rec := patch(bookings, path, `{"starts_at": "2026-12-11T10:30:00+02:00"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, id, bookings.moved.BookingID)
	require.True(t, time.Date(2026, 12, 11, 8, 30, 0, 0, time.UTC).Equal(bookings.moved.StartsAt))
	require.Nil(t, bookings.moved.MasterID, "no master requested")

	rec = patch(bookings, path, `{"starts_at": "2026-12-11T10:30:00+02:00", "master_id": "`+masterID.String()+`"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, &masterID, bookings.moved.MasterID)

	for name, tt := range map[string]struct{ path, body, message string }{
		"no time":       {path, `{}`, "starts at is required"},
		"not a time":    {path, `{"starts_at": "tomorrow"}`, "times must be RFC 3339, e.g. 2026-12-11T10:30:00+02:00"},
		"not a master":  {path, `{"starts_at": "2026-12-11T10:30:00+02:00", "master_id": "Maria"}`, "master id must be an id"},
		"not a booking": {"/bookings/not-an-id/time", `{"starts_at": "2026-12-11T10:30:00+02:00"}`, "id must be an id"},
	} {
		t.Run(name, func(t *testing.T) {
			bookings := &fakeBookings{}
			rec := patch(bookings, tt.path, tt.body)
			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.JSONEq(t, `{"error": `+quote(tt.message)+`}`, rec.Body.String())
			require.Nil(t, bookings.moved)
		})
	}

	t.Run("a booking that cannot be moved is a conflict", func(t *testing.T) {
		refused := apperr.New(apperr.FailedPrecondition, "a cancelled booking cannot be moved")
		rec := patch(&fakeBookings{err: refused}, path, `{"starts_at": "2026-12-11T10:30:00+02:00"}`)
		require.Equal(t, http.StatusConflict, rec.Code)
		require.JSONEq(t, `{"error": "a cancelled booking cannot be moved"}`, rec.Body.String())
	})
}

func TestAdminCreateService(t *testing.T) {
	services := &fakeServices{}
	s := newTestServerWith(services, &fakeBookings{})

	rec := doAs(s, "admin-token", http.MethodPost, "/services",
		`{"name": "Ламиниране", "duration_min": 60, "price_cents": 0}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NotNil(t, services.created)
	require.Equal(t, int32(0), services.created.PriceCents, "a free service is allowed")

	rec = doAs(s, "admin-token", http.MethodPost, "/services", `{"name": "Ламиниране", "duration_min": 60}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"error": "price cents is required"}`, rec.Body.String())
}

func TestAdminUpdateServiceNeedsActive(t *testing.T) {
	services := &fakeServices{}
	s := newTestServerWith(services, &fakeBookings{})
	id := uuid.New()

	rec := doAs(s, "admin-token", http.MethodPut, "/services/"+id.String(),
		`{"name": "Педикюр", "duration_min": 60, "price_cents": 2300}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"error": "active is required"}`, rec.Body.String())

	rec = doAs(s, "admin-token", http.MethodPut, "/services/"+id.String(),
		`{"name": "Педикюр", "duration_min": 60, "price_cents": 2300, "active": false}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, id, services.updated.ID)
	require.False(t, services.updated.Active)
}

func TestAdminCreateMasterRejectsBadServiceID(t *testing.T) {
	rec := doAs(newTestServer(&fakeBookings{}), "admin-token", http.MethodPost, "/masters",
		`{"name": "Ана", "service_ids": ["manicure"]}`)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"error": "service ids[0] must be an id"}`, rec.Body.String())
}

// doWithHeader sends the request with the Authorization header exactly as
// given, or without one when it is empty.
func doWithHeader(s *Server, authorization, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	s.router.ServeHTTP(rec, req)
	return rec
}
