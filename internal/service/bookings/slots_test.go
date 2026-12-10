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

func utc(ts ...time.Time) []time.Time {
	out := make([]time.Time, len(ts))
	for i, t := range ts {
		out[i] = t.UTC()
	}
	return out
}

func TestSlotsWholeFreeDay(t *testing.T) {
	e := newEnv(t)

	slots, err := e.svc.Slots(context.Background(), e.haircut.ID, nil, "2026-12-11")
	require.NoError(t, err)

	// 45 minutes from 09:00 every half hour; the last start that ends by 19:00 is 18:00.
	require.Len(t, slots, 19)
	require.Equal(t, at(9, 0).UTC(), slots[0])
	require.Equal(t, at(18, 0).UTC(), slots[len(slots)-1])
}

func TestSlotsSkipThePast(t *testing.T) {
	e := newEnv(t) // the clock is at 10:00 on 10 December

	slots, err := e.svc.Slots(context.Background(), e.haircut.ID, nil, "2026-12-10")
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 12, 10, 10, 30, 0, 0, sofia).UTC(), slots[0], "10:00 itself is not in the future")

	slots, err = e.svc.Slots(context.Background(), e.haircut.ID, nil, "2026-12-09")
	require.NoError(t, err)
	require.Empty(t, slots)
}

func TestSlotsWhenOneMasterIsBusy(t *testing.T) {
	e := newEnv(t)
	e.bookings.busy = []domain.Interval{{MasterID: e.maria.ID, StartsAt: at(10, 0), EndsAt: at(11, 0)}}

	anyMaster, err := e.svc.Slots(context.Background(), e.haircut.ID, nil, "2026-12-11")
	require.NoError(t, err)
	require.Len(t, anyMaster, 19, "Elena is free, so every slot stays")

	withMaria, err := e.svc.Slots(context.Background(), e.haircut.ID, &e.maria.ID, "2026-12-11")
	require.NoError(t, err)
	// 09:30 would end at 10:15 and 10:00, 10:30 overlap; 09:00 ends at 09:45 and 11:00 starts as she frees up.
	require.NotContains(t, withMaria, at(9, 30).UTC())
	require.NotContains(t, withMaria, at(10, 0).UTC())
	require.NotContains(t, withMaria, at(10, 30).UTC())
	require.Contains(t, withMaria, at(9, 0).UTC())
	require.Contains(t, withMaria, at(11, 0).UTC())
	require.Len(t, withMaria, 16)
}

func TestSlotsWhenEveryoneIsBusy(t *testing.T) {
	e := newEnv(t)
	e.bookings.busy = []domain.Interval{
		{MasterID: e.maria.ID, StartsAt: at(9, 0), EndsAt: at(19, 0)},
		{MasterID: e.elena.ID, StartsAt: at(9, 0), EndsAt: at(18, 0)},
	}

	slots, err := e.svc.Slots(context.Background(), e.haircut.ID, nil, "2026-12-11")
	require.NoError(t, err)
	require.Equal(t, utc(at(18, 0)), slots)
}

func TestSlotsAgreeWithCreate(t *testing.T) {
	e := newEnv(t)
	e.bookings.busy = []domain.Interval{{MasterID: e.maria.ID, StartsAt: at(12, 0), EndsAt: at(13, 0)}}

	slots, err := e.svc.Slots(context.Background(), e.haircut.ID, &e.maria.ID, "2026-12-11")
	require.NoError(t, err)
	listed := map[time.Time]bool{}
	for _, s := range slots {
		listed[s] = true
	}

	for start := at(8, 0); start.Before(at(20, 0)); start = start.Add(30 * time.Minute) {
		p := e.params(start)
		p.MasterID = &e.maria.ID
		_, err := e.svc.Create(context.Background(), p)
		require.Equal(t, listed[start.UTC()], err == nil, "slot %s: listed=%v, create err=%v", start, listed[start.UTC()], err)
		e.bookings.created = nil
	}
}

func TestSlotsRejects(t *testing.T) {
	e := newEnv(t)
	inactive := domain.Service{ID: uuid.New(), Name: "Old", DurationMin: 30}
	e.svc.services = fakeServices{e.haircut.ID: e.haircut, inactive.ID: inactive}
	stranger := uuid.New()

	cases := map[string]struct {
		serviceID uuid.UUID
		masterID  *uuid.UUID
		date      string
		want      string
	}{
		"bad date":          {e.haircut.ID, nil, "11.12.2026", "date must be YYYY-MM-DD"},
		"unknown service":   {uuid.New(), nil, "2026-12-11", "this service is not available"},
		"inactive service":  {inactive.ID, nil, "2026-12-11", "this service is not available"},
		"master not for it": {e.haircut.ID, &stranger, "2026-12-11", "this master does not perform this service"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := e.svc.Slots(context.Background(), c.serviceID, c.masterID, c.date)
			ae, ok := apperr.As(err)
			require.True(t, ok, "got %v", err)
			require.Equal(t, apperr.InvalidArgument, ae.Code)
			require.Equal(t, c.want, ae.Message)
		})
	}
}
