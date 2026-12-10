package bookings_service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

// Slots returns the start times on the salon's local date (YYYY-MM-DD) at
// which the service can be booked: on the half-hour grid, in the future,
// inside opening hours, and with the requested master, or at least one master
// who performs the service, free for the whole visit. Times are UTC, earliest
// first. Create applies the same rules, so a listed slot is bookable unless
// someone takes it first.
func (s *Service) Slots(ctx context.Context, serviceID uuid.UUID, masterID *uuid.UUID, date string) ([]time.Time, error) {
	day, err := time.ParseInLocation(time.DateOnly, date, s.hours.Location)
	if err != nil {
		return nil, apperr.New(apperr.InvalidArgument, "date must be YYYY-MM-DD")
	}

	service, err := s.services.Get(ctx, serviceID)
	if apperr.CodeOf(err) == apperr.NotFound || (err == nil && !service.Active) {
		return nil, apperr.New(apperr.InvalidArgument, "this service is not available")
	}
	if err != nil {
		return nil, err
	}

	candidates, err := s.candidates(ctx, service.ID, masterID)
	if err != nil {
		return nil, err
	}

	opens, closes := s.hours.Day(day)
	busy, err := s.bookings.BusyIntervals(ctx, candidates, opens, closes)
	if err != nil {
		return nil, err
	}
	byMaster := make(map[uuid.UUID][]domain.Interval, len(candidates))
	for _, b := range busy {
		byMaster[b.MasterID] = append(byMaster[b.MasterID], b)
	}

	now := s.now()
	slots := []time.Time{}
	for start := opens; ; start = start.Add(slotStep) {
		end := start.Add(service.Duration())
		if end.After(closes) {
			break
		}
		if !start.After(now) {
			continue
		}
		for _, id := range candidates {
			if free(byMaster[id], start, end) {
				slots = append(slots, start.UTC())
				break
			}
		}
	}
	return slots, nil
}

// free reports whether [start, end) overlaps none of the busy intervals.
func free(busy []domain.Interval, start, end time.Time) bool {
	for _, b := range busy {
		if start.Before(b.EndsAt) && b.StartsAt.Before(end) {
			return false
		}
	}
	return true
}
