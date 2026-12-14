package bookings_service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

// book stores a visit to Maria, an hour long although the service now takes 45
// minutes, and makes it stand in the way like any other.
func (e env) book(startsAt time.Time) domain.Booking {
	b := domain.Booking{
		ID: uuid.New(), ServiceID: e.haircut.ID, MasterID: e.maria.ID,
		StartsAt: startsAt.UTC(), EndsAt: startsAt.Add(time.Hour).UTC(),
		Status: domain.BookingConfirmed, Version: 4,
	}
	e.bookings.stored = map[uuid.UUID]domain.Booking{b.ID: b}
	e.bookings.busy = []domain.Interval{{BookingID: b.ID, MasterID: b.MasterID, StartsAt: b.StartsAt, EndsAt: b.EndsAt}}
	return b
}

func TestReschedule(t *testing.T) {
	t.Run("keeps the master and the length, and ignores its own time", func(t *testing.T) {
		e := newEnv(t)
		b := e.book(at(10, 0))
		_, err := e.svc.Reschedule(context.Background(), RescheduleParams{BookingID: b.ID, StartsAt: at(10, 30)})
		require.NoError(t, err)
		require.Equal(t, []domain.Reschedule{{
			BookingID: b.ID, Version: 4, MasterID: e.maria.ID, StartsAt: at(10, 30).UTC(), EndsAt: at(11, 30).UTC(),
		}}, e.bookings.moved)
	})

	t.Run("changes only the master", func(t *testing.T) {
		e := newEnv(t)
		b := e.book(at(10, 0))
		_, err := e.svc.Reschedule(context.Background(), RescheduleParams{BookingID: b.ID, StartsAt: at(10, 0), MasterID: &e.elena.ID})
		require.NoError(t, err)
		require.Len(t, e.bookings.moved, 1)
		require.Equal(t, e.elena.ID, e.bookings.moved[0].MasterID)
	})

	t.Run("a service switched off since", func(t *testing.T) {
		e := newEnv(t)
		b := e.book(at(10, 0))
		e.svc.services = fakeServices{}
		_, err := e.svc.Reschedule(context.Background(), RescheduleParams{BookingID: b.ID, StartsAt: at(12, 0), MasterID: &e.elena.ID})
		require.NoError(t, err)
	})

	t.Run("the same time and master change nothing", func(t *testing.T) {
		e := newEnv(t)
		b := e.book(at(10, 0))
		for _, masterID := range []*uuid.UUID{nil, &e.maria.ID} {
			got, err := e.svc.Reschedule(context.Background(), RescheduleParams{BookingID: b.ID, StartsAt: at(10, 0), MasterID: masterID})
			require.NoError(t, err)
			require.Equal(t, b, got)
		}
		require.Empty(t, e.bookings.moved)
	})
}

func TestRescheduleRejects(t *testing.T) {
	const cannotPerform = "this master does not perform this service"
	tests := []struct {
		name    string
		change  func(e env, b *domain.Booking, p *RescheduleParams)
		code    apperr.Code
		message string
	}{
		{"cancelled", func(_ env, b *domain.Booking, _ *RescheduleParams) { b.Status = domain.BookingCancelled },
			apperr.FailedPrecondition, "a cancelled booking cannot be moved"},
		{"cancelled, to its own time", func(_ env, b *domain.Booking, p *RescheduleParams) {
			b.Status, p.StartsAt = domain.BookingCancelled, b.StartsAt
		}, apperr.FailedPrecondition, "a cancelled booking cannot be moved"},
		{"past", func(_ env, b *domain.Booking, _ *RescheduleParams) { b.StartsAt = b.StartsAt.AddDate(0, 0, -2) },
			apperr.FailedPrecondition, "a past booking cannot be moved"},
		{"unknown booking", func(_ env, _ *domain.Booking, p *RescheduleParams) { p.BookingID = uuid.New() },
			apperr.NotFound, "booking not found"},
		{"into the past", func(_ env, _ *domain.Booking, p *RescheduleParams) { p.StartsAt = at(12, 0).AddDate(0, 0, -2) },
			apperr.InvalidArgument, "start time must be in the future"},
		{"off the half hour", func(_ env, _ *domain.Booking, p *RescheduleParams) { p.StartsAt = at(12, 15) },
			apperr.InvalidArgument, "start time must be on the hour or half hour"},
		{"before opening", func(_ env, _ *domain.Booking, p *RescheduleParams) { p.StartsAt = at(8, 30) },
			apperr.InvalidArgument, "the visit must fit within opening hours"},
		{"its own length ends after closing", func(_ env, _ *domain.Booking, p *RescheduleParams) { p.StartsAt = at(18, 30) },
			apperr.InvalidArgument, "the visit must fit within opening hours"},
		{"unknown master", func(_ env, _ *domain.Booking, p *RescheduleParams) { id := uuid.New(); p.MasterID = &id },
			apperr.InvalidArgument, cannotPerform},
		{"master of other services", func(e env, _ *domain.Booking, p *RescheduleParams) {
			p.MasterID = &e.elena.ID
			e.svc.masters = fakeMasters{uuid.New(): {e.elena}}
		}, apperr.InvalidArgument, cannotPerform},
		{"master who left", func(e env, _ *domain.Booking, p *RescheduleParams) {
			p.MasterID = &e.elena.ID
			e.elena.Active = false
			e.svc.masters = fakeMasters{e.haircut.ID: {e.elena}}
		}, apperr.InvalidArgument, cannotPerform},
		{"taken", func(e env, _ *domain.Booking, _ *RescheduleParams) {
			e.bookings.busy = append(e.bookings.busy, domain.Interval{
				BookingID: uuid.New(), MasterID: e.maria.ID, StartsAt: at(12, 30), EndsAt: at(13, 0),
			})
		}, apperr.AlreadyExists, "this time is already taken"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			b := e.book(at(10, 0))
			p := RescheduleParams{BookingID: b.ID, StartsAt: at(12, 0)}
			tt.change(e, &b, &p)
			e.bookings.stored[b.ID] = b

			_, err := e.svc.Reschedule(context.Background(), p)
			requireError(t, err, tt.code, tt.message)
			require.Empty(t, e.bookings.moved)
		})
	}
}
