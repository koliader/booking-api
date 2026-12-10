package bookings_service

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

// Create books a service for a client. It checks the request, then picks the
// requested master, or the first free one who performs the service. The
// database still has the last word: a slot taken between the check and the
// insert is reported the same way, as apperr.AlreadyExists.
func (s *Service) Create(ctx context.Context, p CreateParams) (domain.Booking, error) {
	client, err := normalizeClient(p)
	if err != nil {
		return domain.Booking{}, err
	}
	if err := s.checkStart(p.StartsAt); err != nil {
		return domain.Booking{}, err
	}

	service, err := s.services.Get(ctx, p.ServiceID)
	if apperr.CodeOf(err) == apperr.NotFound || (err == nil && !service.Active) {
		return domain.Booking{}, apperr.New(apperr.InvalidArgument, "this service is not available")
	}
	if err != nil {
		return domain.Booking{}, err
	}

	startsAt := p.StartsAt.UTC()
	endsAt := startsAt.Add(service.Duration())
	if !s.hours.Fits(startsAt, endsAt) {
		return domain.Booking{}, apperr.New(apperr.InvalidArgument, "the visit must fit within opening hours")
	}

	masterID, err := s.pickMaster(ctx, service.ID, p.MasterID, startsAt, endsAt)
	if err != nil {
		return domain.Booking{}, err
	}

	client.ServiceID = service.ID
	client.MasterID = masterID
	client.StartsAt = startsAt
	client.EndsAt = endsAt
	return s.bookings.Create(ctx, client)
}

// ListDay returns the bookings starting on the salon's local date, given as
// YYYY-MM-DD, earliest first.
func (s *Service) ListDay(ctx context.Context, date string) ([]domain.Booking, error) {
	day, err := time.ParseInLocation(time.DateOnly, date, s.hours.Location)
	if err != nil {
		return nil, apperr.New(apperr.InvalidArgument, "date must be YYYY-MM-DD")
	}
	return s.bookings.List(ctx, day, day.AddDate(0, 0, 1))
}

func (s *Service) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.BookingStatus) (domain.Booking, error) {
	if !status.Valid() {
		return domain.Booking{}, apperr.New(apperr.InvalidArgument, "status must be new, confirmed or cancelled")
	}
	return s.bookings.UpdateStatus(ctx, id, status)
}

func (s *Service) checkStart(startsAt time.Time) error {
	if startsAt.IsZero() {
		return apperr.New(apperr.InvalidArgument, "start time is required")
	}
	if !startsAt.After(s.now()) {
		return apperr.New(apperr.InvalidArgument, "start time must be in the future")
	}
	if !startsAt.Truncate(slotStep).Equal(startsAt) {
		return apperr.New(apperr.InvalidArgument, "start time must be on the hour or half hour")
	}
	return nil
}

// pickMaster returns the requested master when they perform the service and
// are free, or else the first free master who performs it.
func (s *Service) pickMaster(ctx context.Context, serviceID uuid.UUID, requested *uuid.UUID, start, end time.Time) (uuid.UUID, error) {
	candidates, err := s.candidates(ctx, serviceID, requested)
	if err != nil {
		return uuid.Nil, err
	}

	busy, err := s.bookings.BusyIntervals(ctx, candidates, start, end)
	if err != nil {
		return uuid.Nil, err
	}
	taken := make(map[uuid.UUID]bool, len(busy))
	for _, b := range busy {
		taken[b.MasterID] = true
	}
	for _, id := range candidates {
		if !taken[id] {
			return id, nil
		}
	}
	return uuid.Nil, apperr.New(apperr.AlreadyExists, "this time is already taken")
}

// candidates returns the masters who may take the service: the requested one
// when given, or all active masters who perform it.
func (s *Service) candidates(ctx context.Context, serviceID uuid.UUID, requested *uuid.UUID) ([]uuid.UUID, error) {
	masters, err := s.masters.ListForService(ctx, serviceID)
	if err != nil {
		return nil, err
	}

	ids := make([]uuid.UUID, 0, len(masters))
	for _, m := range masters {
		if requested == nil || m.ID == *requested {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		if requested != nil {
			return nil, apperr.New(apperr.InvalidArgument, "this master does not perform this service")
		}
		return nil, apperr.New(apperr.InvalidArgument, "this service is not available")
	}
	return ids, nil
}

// normalizeClient trims the client's details and checks them against the
// limits the database enforces, so the client reads which field to fix.
func normalizeClient(p CreateParams) (domain.NewBooking, error) {
	b := domain.NewBooking{
		ClientName: strings.TrimSpace(p.ClientName),
		Phone:      strings.TrimSpace(p.Phone),
		Comment:    strings.TrimSpace(p.Comment),
	}
	if n := utf8.RuneCountInString(b.ClientName); n < minClientNameLength || n > maxClientNameLength {
		return b, apperr.New(apperr.InvalidArgument, "name must be between 2 and 100 characters")
	}
	if !validPhone(b.Phone) {
		return b, apperr.New(apperr.InvalidArgument, "phone must be a phone number, e.g. +359 88 812 3456")
	}
	if utf8.RuneCountInString(b.Comment) > maxCommentLength {
		return b, apperr.New(apperr.InvalidArgument, "comment must be at most 500 characters")
	}
	return b, nil
}

// validPhone accepts digits with an optional leading + and the usual
// separators (spaces, dashes, brackets). It does not check the number exists.
func validPhone(phone string) bool {
	if len(phone) > maxPhoneLength {
		return false
	}
	digits := 0
	for i, r := range phone {
		switch {
		case unicode.IsDigit(r) && r < utf8.RuneSelf:
			digits++
		case r == '+' && i == 0:
		case r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return false
		}
	}
	return digits >= minPhoneDigits
}
