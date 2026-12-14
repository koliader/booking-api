package bookings_service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

// fakeBookings records what the service stores and answers busy-interval
// queries from a fixed list.
type fakeBookings struct {
	busy      []domain.Interval
	busyArgs  []uuid.UUID
	created   []domain.NewBooking
	createErr error
	listFrom  time.Time
	listTo    time.Time
	stored    map[uuid.UUID]domain.Booking
	moved     []domain.Reschedule
}

func (f *fakeBookings) Get(_ context.Context, id uuid.UUID) (domain.Booking, error) {
	b, ok := f.stored[id]
	if !ok {
		return domain.Booking{}, apperr.New(apperr.NotFound, "booking not found")
	}
	return b, nil
}

func (f *fakeBookings) Reschedule(_ context.Context, p domain.Reschedule) (domain.Booking, error) {
	f.moved = append(f.moved, p)
	return f.stored[p.BookingID], nil
}

func (f *fakeBookings) Create(_ context.Context, b domain.NewBooking) (domain.Booking, error) {
	if f.createErr != nil {
		return domain.Booking{}, f.createErr
	}
	f.created = append(f.created, b)
	return domain.Booking{
		ID: uuid.New(), ServiceID: b.ServiceID, MasterID: b.MasterID,
		ClientName: b.ClientName, Phone: b.Phone, Comment: b.Comment,
		StartsAt: b.StartsAt, EndsAt: b.EndsAt, Status: domain.BookingNew,
	}, nil
}

func (f *fakeBookings) List(_ context.Context, from, to time.Time) ([]domain.Booking, error) {
	f.listFrom, f.listTo = from, to
	return []domain.Booking{}, nil
}

func (f *fakeBookings) UpdateStatus(_ context.Context, id uuid.UUID, status domain.BookingStatus) (domain.Booking, error) {
	return domain.Booking{ID: id, Status: status}, nil
}

func (f *fakeBookings) BusyIntervals(_ context.Context, masterIDs []uuid.UUID, from, to time.Time) ([]domain.Interval, error) {
	f.busyArgs = masterIDs
	var out []domain.Interval
	for _, b := range f.busy {
		if slices.Contains(masterIDs, b.MasterID) && b.StartsAt.Before(to) && from.Before(b.EndsAt) {
			out = append(out, b)
		}
	}
	return out, nil
}

type fakeServices map[uuid.UUID]domain.Service

func (f fakeServices) Get(_ context.Context, id uuid.UUID) (domain.Service, error) {
	s, ok := f[id]
	if !ok {
		return domain.Service{}, apperr.New(apperr.NotFound, "service not found")
	}
	return s, nil
}

type fakeMasters map[uuid.UUID][]domain.Master

func (f fakeMasters) ListForService(_ context.Context, serviceID uuid.UUID) ([]domain.Master, error) {
	return f[serviceID], nil
}

func (f fakeMasters) Get(_ context.Context, id uuid.UUID) (domain.Master, error) {
	for serviceID, masters := range f {
		for _, m := range masters {
			if m.ID == id {
				m.ServiceIDs = []uuid.UUID{serviceID}
				return m, nil
			}
		}
	}
	return domain.Master{}, apperr.New(apperr.NotFound, "master not found")
}

var sofia = mustLocation("Europe/Sofia")

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// at is a time on 11 December 2026 in Sofia, the day after the test clock.
func at(hour, minute int) time.Time {
	return time.Date(2026, 12, 11, hour, minute, 0, 0, sofia)
}

type env struct {
	svc      *Service
	bookings *fakeBookings
	haircut  domain.Service
	maria    domain.Master
	elena    domain.Master
}

// newEnv is a salon open 09:00-19:00 in Sofia with one 45-minute service that
// two masters perform, and a clock at 10:00 on 10 December 2026.
func newEnv(t *testing.T) env {
	t.Helper()
	hours, err := NewWorkingHours("Europe/Sofia", "09:00", "19:00")
	require.NoError(t, err)

	haircut := domain.Service{ID: uuid.New(), Name: "Haircut", DurationMin: 45, Active: true}
	maria := domain.Master{ID: uuid.New(), Name: "Maria", Active: true}
	elena := domain.Master{ID: uuid.New(), Name: "Elena", Active: true}
	bookings := &fakeBookings{}
	svc := NewService(
		bookings,
		fakeServices{haircut.ID: haircut},
		fakeMasters{haircut.ID: {maria, elena}},
		hours,
	)
	svc.now = func() time.Time { return time.Date(2026, 12, 10, 10, 0, 0, 0, sofia) }
	return env{svc: svc, bookings: bookings, haircut: haircut, maria: maria, elena: elena}
}

func (e env) params(startsAt time.Time) CreateParams {
	return CreateParams{
		ServiceID:  e.haircut.ID,
		StartsAt:   startsAt,
		ClientName: "  Ivana  ",
		Phone:      "+359 88 812 3456",
		Comment:    " first visit ",
	}
}

func TestCreateBooking(t *testing.T) {
	e := newEnv(t)

	booking, err := e.svc.Create(context.Background(), e.params(at(10, 30)))
	require.NoError(t, err)

	require.Len(t, e.bookings.created, 1)
	stored := e.bookings.created[0]
	require.Equal(t, e.maria.ID, stored.MasterID, "the first free master is taken")
	require.Equal(t, "Ivana", stored.ClientName)
	require.Equal(t, "first visit", stored.Comment)
	require.True(t, at(10, 30).Equal(stored.StartsAt))
	require.True(t, at(11, 15).Equal(stored.EndsAt), "ends after the service's duration")
	require.Equal(t, time.UTC, stored.StartsAt.Location(), "stored in UTC")
	require.Equal(t, domain.BookingNew, booking.Status)
}

func TestCreateBookingPicksMaster(t *testing.T) {
	t.Run("skips a busy master", func(t *testing.T) {
		e := newEnv(t)
		e.bookings.busy = []domain.Interval{{MasterID: e.maria.ID, StartsAt: at(10, 0), EndsAt: at(11, 0)}}

		_, err := e.svc.Create(context.Background(), e.params(at(10, 30)))
		require.NoError(t, err)
		require.Equal(t, e.elena.ID, e.bookings.created[0].MasterID)
	})

	t.Run("all masters busy", func(t *testing.T) {
		e := newEnv(t)
		e.bookings.busy = []domain.Interval{
			{MasterID: e.maria.ID, StartsAt: at(10, 0), EndsAt: at(11, 0)},
			{MasterID: e.elena.ID, StartsAt: at(11, 0), EndsAt: at(12, 0)},
		}

		_, err := e.svc.Create(context.Background(), e.params(at(10, 30)))
		requireError(t, err, apperr.AlreadyExists, "this time is already taken")
		require.Empty(t, e.bookings.created)
	})

	t.Run("requested master is the only candidate", func(t *testing.T) {
		e := newEnv(t)
		p := e.params(at(10, 30))
		p.MasterID = &e.elena.ID

		_, err := e.svc.Create(context.Background(), p)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{e.elena.ID}, e.bookings.busyArgs)
		require.Equal(t, e.elena.ID, e.bookings.created[0].MasterID)
	})

	t.Run("requested master is busy", func(t *testing.T) {
		e := newEnv(t)
		e.bookings.busy = []domain.Interval{{MasterID: e.elena.ID, StartsAt: at(10, 0), EndsAt: at(11, 0)}}
		p := e.params(at(10, 30))
		p.MasterID = &e.elena.ID

		_, err := e.svc.Create(context.Background(), p)
		requireError(t, err, apperr.AlreadyExists, "this time is already taken")
	})

	t.Run("requested master does not perform the service", func(t *testing.T) {
		e := newEnv(t)
		p := e.params(at(10, 30))
		other := uuid.New()
		p.MasterID = &other

		_, err := e.svc.Create(context.Background(), p)
		requireError(t, err, apperr.InvalidArgument, "this master does not perform this service")
	})
}

func TestCreateBookingRejects(t *testing.T) {
	tests := []struct {
		name    string
		change  func(e env, p *CreateParams)
		code    apperr.Code
		message string
	}{
		{"short name", func(_ env, p *CreateParams) { p.ClientName = " I " },
			apperr.InvalidArgument, "name must be between 2 and 100 characters"},
		{"long name", func(_ env, p *CreateParams) { p.ClientName = strings.Repeat("я", 101) },
			apperr.InvalidArgument, "name must be between 2 and 100 characters"},
		{"letters in phone", func(_ env, p *CreateParams) { p.Phone = "call me" },
			apperr.InvalidArgument, "phone must be a phone number, e.g. +359 88 812 3456"},
		{"too few digits", func(_ env, p *CreateParams) { p.Phone = "+12 34" },
			apperr.InvalidArgument, "phone must be a phone number, e.g. +359 88 812 3456"},
		{"plus in the middle", func(_ env, p *CreateParams) { p.Phone = "0888+123456" },
			apperr.InvalidArgument, "phone must be a phone number, e.g. +359 88 812 3456"},
		{"long comment", func(_ env, p *CreateParams) { p.Comment = strings.Repeat("a", 501) },
			apperr.InvalidArgument, "comment must be at most 500 characters"},
		{"no start time", func(_ env, p *CreateParams) { p.StartsAt = time.Time{} },
			apperr.InvalidArgument, "start time is required"},
		{"in the past", func(_ env, p *CreateParams) { p.StartsAt = time.Date(2026, 12, 9, 10, 0, 0, 0, sofia) },
			apperr.InvalidArgument, "start time must be in the future"},
		{"off the half hour", func(_ env, p *CreateParams) { p.StartsAt = at(10, 15) },
			apperr.InvalidArgument, "start time must be on the hour or half hour"},
		{"before opening", func(_ env, p *CreateParams) { p.StartsAt = at(8, 30) },
			apperr.InvalidArgument, "the visit must fit within opening hours"},
		{"ends after closing", func(_ env, p *CreateParams) { p.StartsAt = at(18, 30) },
			apperr.InvalidArgument, "the visit must fit within opening hours"},
		{"unknown service", func(_ env, p *CreateParams) { p.ServiceID = uuid.New() },
			apperr.InvalidArgument, "this service is not available"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			p := e.params(at(10, 30))
			tt.change(e, &p)

			_, err := e.svc.Create(context.Background(), p)
			requireError(t, err, tt.code, tt.message)
			require.Empty(t, e.bookings.created)
		})
	}
}

func TestCreateBookingInactiveService(t *testing.T) {
	e := newEnv(t)
	inactive := e.haircut
	inactive.Active = false
	e.svc.services = fakeServices{inactive.ID: inactive}

	_, err := e.svc.Create(context.Background(), e.params(at(10, 30)))
	requireError(t, err, apperr.InvalidArgument, "this service is not available")
}

func TestCreateBookingLastSlotOfTheDay(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Create(context.Background(), e.params(at(18, 0)))
	require.NoError(t, err, "18:00 + 45 min ends before 19:00")
}

func TestCreateBookingPassesStoreErrorsThrough(t *testing.T) {
	e := newEnv(t)
	e.bookings.createErr = apperr.New(apperr.AlreadyExists, "this time is already taken")

	_, err := e.svc.Create(context.Background(), e.params(at(10, 30)))
	requireError(t, err, apperr.AlreadyExists, "this time is already taken")
}

func TestListDay(t *testing.T) {
	e := newEnv(t)

	_, err := e.svc.ListDay(context.Background(), "2026-12-11")
	require.NoError(t, err)
	require.True(t, time.Date(2026, 12, 11, 0, 0, 0, 0, sofia).Equal(e.bookings.listFrom))
	require.True(t, time.Date(2026, 12, 12, 0, 0, 0, 0, sofia).Equal(e.bookings.listTo))

	_, err = e.svc.ListDay(context.Background(), "11.12.2026")
	requireError(t, err, apperr.InvalidArgument, "date must be YYYY-MM-DD")
}

func TestUpdateStatus(t *testing.T) {
	e := newEnv(t)

	b, err := e.svc.UpdateStatus(context.Background(), uuid.New(), domain.BookingConfirmed)
	require.NoError(t, err)
	require.Equal(t, domain.BookingConfirmed, b.Status)

	_, err = e.svc.UpdateStatus(context.Background(), uuid.New(), "done")
	requireError(t, err, apperr.InvalidArgument, "status must be new, confirmed or cancelled")
}

func requireError(t *testing.T, err error, code apperr.Code, message string) {
	t.Helper()
	require.Error(t, err)
	var appErr *apperr.Error
	require.True(t, errors.As(err, &appErr), "want *apperr.Error, got %T: %v", err, err)
	require.Equal(t, code, appErr.Code)
	require.Equal(t, message, appErr.Message)
}
