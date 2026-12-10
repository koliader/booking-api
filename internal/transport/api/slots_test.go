package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
)

func TestListSlots(t *testing.T) {
	serviceID, masterID := uuid.New(), uuid.New()
	bookings := &fakeBookings{slots: []time.Time{
		time.Date(2026, 12, 11, 7, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 11, 7, 30, 0, 0, time.UTC),
	}}
	s := newTestServer(bookings)

	rec := do(s, http.MethodGet, "/slots?service_id="+serviceID.String()+"&date=2026-12-11", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"slots": ["2026-12-11T07:00:00Z", "2026-12-11T07:30:00Z"]}`, rec.Body.String())
	require.Equal(t, serviceID, bookings.slotsArgs.serviceID)
	require.Nil(t, bookings.slotsArgs.masterID)
	require.Equal(t, "2026-12-11", bookings.slotsArgs.date)

	rec = do(s, http.MethodGet, "/slots?service_id="+serviceID.String()+"&master_id="+masterID.String()+"&date=2026-12-11", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, masterID, *bookings.slotsArgs.masterID)
}

func TestListSlotsEmptyDayIsAnEmptyList(t *testing.T) {
	rec := do(newTestServer(&fakeBookings{slots: []time.Time{}}), http.MethodGet,
		"/slots?service_id="+uuid.NewString()+"&date=2026-12-11", "")

	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"slots": []}`, rec.Body.String())
}

func TestListSlotsBadRequests(t *testing.T) {
	cases := map[string]struct{ query, want string }{
		"no service":  {"date=2026-12-11", "service id is required"},
		"bad service": {"service_id=haircut&date=2026-12-11", "service id must be an id"},
		"bad master":  {"service_id=" + uuid.NewString() + "&master_id=x&date=2026-12-11", "master id must be an id"},
		"no date":     {"service_id=" + uuid.NewString(), "date is required"},
	}
	s := newTestServer(&fakeBookings{})
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rec := do(s, http.MethodGet, "/slots?"+c.query, "")
			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.JSONEq(t, `{"error": `+quote(c.want)+`}`, rec.Body.String())
		})
	}
}

func TestListSlotsServiceError(t *testing.T) {
	bookings := &fakeBookings{err: apperr.New(apperr.InvalidArgument, "date must be YYYY-MM-DD")}

	rec := do(newTestServer(bookings), http.MethodGet, "/slots?service_id="+uuid.NewString()+"&date=tomorrow", "")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"error": "date must be YYYY-MM-DD"}`, rec.Body.String())
}
