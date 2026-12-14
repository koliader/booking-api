package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/config"
	"github.com/koliader/booking-api/internal/domain"
	auth_service "github.com/koliader/booking-api/internal/service/auth"
	bookings_service "github.com/koliader/booking-api/internal/service/bookings"
	masters_service "github.com/koliader/booking-api/internal/service/masters"
	services_service "github.com/koliader/booking-api/internal/service/services"
	"github.com/koliader/booking-api/internal/token"
)

type fakeServices struct {
	list    []domain.Service
	created *services_service.CreateParams
	updated *services_service.UpdateParams
}

func (f *fakeServices) ListActive(context.Context) ([]domain.Service, error) { return f.list, nil }
func (f *fakeServices) ListAll(context.Context) ([]domain.Service, error)    { return f.list, nil }

func (f *fakeServices) Create(_ context.Context, p services_service.CreateParams) (domain.Service, error) {
	f.created = &p
	return domain.Service{ID: uuid.New(), Name: p.Name, DurationMin: p.DurationMin, PriceCents: p.PriceCents, Active: true}, nil
}

func (f *fakeServices) Update(_ context.Context, p services_service.UpdateParams) (domain.Service, error) {
	f.updated = &p
	return domain.Service{ID: p.ID, Name: p.Name, DurationMin: p.DurationMin, PriceCents: p.PriceCents, Active: p.Active}, nil
}

type fakeMasters struct{ list []domain.Master }

func (f *fakeMasters) ListActive(context.Context) ([]domain.Master, error) { return f.list, nil }
func (f *fakeMasters) ListAll(context.Context) ([]domain.Master, error)    { return f.list, nil }

func (f *fakeMasters) Create(_ context.Context, p masters_service.CreateParams) (domain.Master, error) {
	return domain.Master{ID: uuid.New(), Name: p.Name, Active: true, ServiceIDs: p.ServiceIDs}, nil
}

func (f *fakeMasters) Update(_ context.Context, p masters_service.UpdateParams) (domain.Master, error) {
	return domain.Master{ID: p.ID, Name: p.Name, Active: p.Active, ServiceIDs: p.ServiceIDs}, nil
}

type fakeBookings struct {
	got       *bookings_service.CreateParams
	result    domain.Booking
	err       error
	listDate  string
	newStatus domain.BookingStatus
	moved     *bookings_service.RescheduleParams
	slots     []time.Time
	slotsArgs *slotsArgs
}

type slotsArgs struct {
	serviceID uuid.UUID
	masterID  *uuid.UUID
	date      string
}

func (f *fakeBookings) Create(_ context.Context, p bookings_service.CreateParams) (domain.Booking, error) {
	f.got = &p
	return f.result, f.err
}

func (f *fakeBookings) Slots(_ context.Context, serviceID uuid.UUID, masterID *uuid.UUID, date string) ([]time.Time, error) {
	f.slotsArgs = &slotsArgs{serviceID, masterID, date}
	return f.slots, f.err
}

func (f *fakeBookings) ListDay(_ context.Context, date string) ([]domain.Booking, error) {
	f.listDate = date
	return []domain.Booking{f.result}, f.err
}

func (f *fakeBookings) UpdateStatus(_ context.Context, id uuid.UUID, status domain.BookingStatus) (domain.Booking, error) {
	f.newStatus = status
	b := f.result
	b.ID, b.Status = id, status
	return b, f.err
}

func (f *fakeBookings) Reschedule(_ context.Context, p bookings_service.RescheduleParams) (domain.Booking, error) {
	f.moved = &p
	return f.result, f.err
}

type fakeAuth struct{}

// Login accepts admin / right-password.
func (fakeAuth) Login(_ context.Context, login, password string) (auth_service.Token, error) {
	if login != "admin" || password != "right-password" {
		return auth_service.Token{}, apperr.New(apperr.Unauthenticated, "invalid login or password")
	}
	return auth_service.Token{AccessToken: "issued-token", ExpiresAt: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)}, nil
}

// fakeTokens accepts "admin-token" as an admin and "client-token" as a
// non-admin role, and rejects everything else.
type fakeTokens struct{}

func (fakeTokens) VerifyToken(t string) (*token.Payload, error) {
	switch t {
	case "admin-token":
		return &token.Payload{Role: token.RoleAdmin}, nil
	case "client-token":
		return &token.Payload{Role: "CLIENT"}, nil
	}
	return nil, token.ErrInvalidToken
}

type fakeOutbox struct {
	backlog  domain.EventBacklog
	requeued int64
	err      error
}

func (f fakeOutbox) Backlog(context.Context) (domain.EventBacklog, error) { return f.backlog, f.err }
func (f fakeOutbox) RequeueFailed(context.Context) (int64, error)         { return f.requeued, f.err }

func newTestServer(bookings *fakeBookings) *Server {
	return newTestServerWith(&fakeServices{list: []domain.Service{{
		ID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Name: "Педикюр",
		DurationMin: 60, PriceCents: 2300, Active: true,
	}}}, bookings)
}

func newTestServerWith(services *fakeServices, bookings *fakeBookings) *Server {
	return mustServer(config.Config{Environment: "test"}, Services{
		Services: services,
		Masters:  &fakeMasters{list: []domain.Master{}},
		Bookings: bookings,
		Auth:     fakeAuth{},
		Outbox:   fakeOutbox{},
		Tokens:   fakeTokens{},
		Health:   func(context.Context) error { return nil },
	})
}

func do(s *Server, method, path, body string) *httptest.ResponseRecorder {
	return doAs(s, "", method, path, body)
}

// doAs sends the request with "Authorization: Bearer <accessToken>" when the
// token is not empty.
func doAs(s *Server, accessToken, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	s.router.ServeHTTP(rec, req)
	return rec
}

func TestListServices(t *testing.T) {
	rec := do(newTestServer(&fakeBookings{}), http.MethodGet, "/services", "")

	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `[{
		"id": "11111111-1111-1111-1111-111111111111",
		"name": "Педикюр", "duration_min": 60, "price_cents": 2300, "price_from": false
	}]`, rec.Body.String())
}

func TestListMastersIsAnArrayWhenEmpty(t *testing.T) {
	rec := do(newTestServer(&fakeBookings{}), http.MethodGet, "/masters", "")

	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `[]`, rec.Body.String())
}

const validBooking = `{
	"service_id": "11111111-1111-1111-1111-111111111111",
	"starts_at": "2026-12-11T10:30:00+02:00",
	"name": "Ivana",
	"phone": "+359 88 812 3456",
	"comment": "first visit"
}`

func TestCreateBooking(t *testing.T) {
	startsAt := time.Date(2026, 12, 11, 8, 30, 0, 0, time.UTC)
	bookings := &fakeBookings{result: domain.Booking{
		ID:          uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		ServiceID:   uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		ServiceName: "Педикюр",
		MasterID:    uuid.MustParse("33333333-3333-3333-3333-333333333333"),
		MasterName:  "Елена",
		ClientName:  "Ivana",
		Phone:       "+359 88 812 3456",
		StartsAt:    startsAt,
		EndsAt:      startsAt.Add(time.Hour),
		Status:      domain.BookingNew,
	}}

	rec := do(newTestServer(bookings), http.MethodPost, "/bookings", validBooking)

	require.Equal(t, http.StatusCreated, rec.Code)
	require.JSONEq(t, `{
		"id": "22222222-2222-2222-2222-222222222222",
		"service_id": "11111111-1111-1111-1111-111111111111",
		"service_name": "Педикюр",
		"master_id": "33333333-3333-3333-3333-333333333333",
		"master_name": "Елена",
		"starts_at": "2026-12-11T08:30:00Z",
		"ends_at": "2026-12-11T09:30:00Z",
		"status": "new"
	}`, rec.Body.String(), "the client's own phone and name are not echoed")

	require.NotNil(t, bookings.got)
	require.True(t, startsAt.Equal(bookings.got.StartsAt))
	require.Equal(t, "Ivana", bookings.got.ClientName)
	require.Nil(t, bookings.got.MasterID, "no master requested")
}

func TestCreateBookingWithMaster(t *testing.T) {
	bookings := &fakeBookings{}
	body := strings.Replace(validBooking, `"name"`,
		`"master_id": "33333333-3333-3333-3333-333333333333", "name"`, 1)

	rec := do(newTestServer(bookings), http.MethodPost, "/bookings", body)

	require.Equal(t, http.StatusCreated, rec.Code)
	require.Equal(t, uuid.MustParse("33333333-3333-3333-3333-333333333333"), *bookings.got.MasterID)
}

func TestCreateBookingBadRequests(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"not JSON", `{"service_id": `, "request body is not valid JSON"},
		{"empty body", ``, "request body is empty"},
		{"missing field", `{"starts_at": "2026-12-11T10:30:00+02:00", "name": "Ivana", "phone": "0888123456"}`,
			"service id is required"},
		{"bad id", strings.Replace(validBooking, "11111111-1111-1111-1111-111111111111", "haircut", 1),
			"service id must be an id"},
		{"bad time", strings.Replace(validBooking, "2026-12-11T10:30:00+02:00", "11.12.2026 10:30", 1),
			"times must be RFC 3339, e.g. 2026-12-11T10:30:00+02:00"},
		{"unknown field", strings.Replace(validBooking, `"comment"`, `"email": "a@b.c", "comment"`, 1),
			`unknown field "email"`},
		{"wrong type", strings.Replace(validBooking, `"Ivana"`, `42`, 1), "name has the wrong type"},
		{"too large", `{"comment": "` + strings.Repeat("a", maxBodyBytes) + `"}`, "request body is too large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bookings := &fakeBookings{}
			rec := do(newTestServer(bookings), http.MethodPost, "/bookings", tt.body)

			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.JSONEq(t, `{"error": `+quote(tt.want)+`}`, rec.Body.String())
			require.Nil(t, bookings.got, "the service is not called")
		})
	}
}

func TestCreateBookingServiceErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
	}{
		{"rule broken", apperr.New(apperr.InvalidArgument, "the visit must fit within opening hours"),
			http.StatusBadRequest, "the visit must fit within opening hours"},
		{"slot taken", apperr.New(apperr.AlreadyExists, "this time is already taken"),
			http.StatusConflict, "this time is already taken"},
		{"database down", errors.New("dial tcp 127.0.0.1:5435: connection refused"),
			http.StatusInternalServerError, "internal error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(newTestServer(&fakeBookings{err: tt.err}), http.MethodPost, "/bookings", validBooking)

			require.Equal(t, tt.wantStatus, rec.Code)
			require.JSONEq(t, `{"error": `+quote(tt.wantError)+`}`, rec.Body.String())
		})
	}
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// mustServer is NewServer for a configuration known to be valid.
func mustServer(cfg config.Config, deps Services) *Server {
	s, err := NewServer(cfg, deps)
	if err != nil {
		panic(err)
	}
	return s
}
