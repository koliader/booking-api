package bookings_service

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

// What a new booking and a moved one are refused for alike.
var (
	errOutsideHours   = apperr.New(apperr.InvalidArgument, "the visit must fit within opening hours")
	errTaken          = apperr.New(apperr.AlreadyExists, "this time is already taken")
	errDoesNotPerform = apperr.New(apperr.InvalidArgument, "this master does not perform this service")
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
		return domain.Booking{}, errOutsideHours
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

// Reschedule moves a live, future booking. The new time follows the rules of
// Create, but the visit keeps the length it was booked with, and the service may
// have been switched off since. Asking for the time and master the booking
// already has changes nothing.
func (s *Service) Reschedule(ctx context.Context, p RescheduleParams) (domain.Booking, error) {
	booking, err := s.bookings.Get(ctx, p.BookingID)
	if err != nil {
		return domain.Booking{}, err
	}
	if booking.Status == domain.BookingCancelled {
		return domain.Booking{}, apperr.New(apperr.FailedPrecondition, "a cancelled booking cannot be moved")
	}
	if !booking.StartsAt.After(s.now()) {
		return domain.Booking{}, apperr.New(apperr.FailedPrecondition, "a past booking cannot be moved")
	}

	masterID := booking.MasterID
	if p.MasterID != nil {
		masterID = *p.MasterID
	}
	if masterID == booking.MasterID && p.StartsAt.Equal(booking.StartsAt) {
		return booking, nil
	}

	if err := s.checkStart(p.StartsAt); err != nil {
		return domain.Booking{}, err
	}
	startsAt := p.StartsAt.UTC()
	endsAt := startsAt.Add(booking.EndsAt.Sub(booking.StartsAt))
	if !s.hours.Fits(startsAt, endsAt) {
		return domain.Booking{}, errOutsideHours
	}
	if masterID != booking.MasterID {
		if err := s.checkPerforms(ctx, masterID, booking.ServiceID); err != nil {
			return domain.Booking{}, err
		}
	}

	busy, err := s.bookings.BusyIntervals(ctx, []uuid.UUID{masterID}, startsAt, endsAt)
	if err != nil {
		return domain.Booking{}, err
	}
	for _, b := range busy {
		// The booking does not stand in its own way: 10:00 can become 10:30.
		if b.BookingID != booking.ID {
			return domain.Booking{}, errTaken
		}
	}
	return s.bookings.Reschedule(ctx, domain.Reschedule{
		BookingID: booking.ID,
		Version:   booking.Version,
		MasterID:  masterID,
		StartsAt:  startsAt,
		EndsAt:    endsAt,
	})
}

// checkPerforms reports whether the master works and performs the service,
// whether or not the service can still be booked.
func (s *Service) checkPerforms(ctx context.Context, masterID, serviceID uuid.UUID) error {
	master, err := s.masters.Get(ctx, masterID)
	if apperr.CodeOf(err) == apperr.NotFound ||
		(err == nil && (!master.Active || !slices.Contains(master.ServiceIDs, serviceID))) {
		return errDoesNotPerform
	}
	return err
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
	return uuid.Nil, errTaken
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
			return nil, errDoesNotPerform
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
