package services_service

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

// ListActive returns the services clients can book, by name.
func (s *Service) ListActive(ctx context.Context) ([]domain.Service, error) {
	return s.repo.List(ctx, true)
}

// ListAll returns every service, inactive ones included, by name.
func (s *Service) ListAll(ctx context.Context) ([]domain.Service, error) {
	return s.repo.List(ctx, false)
}

func (s *Service) Create(ctx context.Context, p CreateParams) (domain.Service, error) {
	service := domain.Service{
		Name:        strings.TrimSpace(p.Name),
		DurationMin: p.DurationMin,
		PriceCents:  p.PriceCents,
		PriceFrom:   p.PriceFrom,
	}
	if err := validate(service); err != nil {
		return domain.Service{}, err
	}
	return s.repo.Create(ctx, service)
}

func (s *Service) Update(ctx context.Context, p UpdateParams) (domain.Service, error) {
	service := domain.Service{
		ID:          p.ID,
		Name:        strings.TrimSpace(p.Name),
		DurationMin: p.DurationMin,
		PriceCents:  p.PriceCents,
		PriceFrom:   p.PriceFrom,
		Active:      p.Active,
	}
	if err := validate(service); err != nil {
		return domain.Service{}, err
	}
	return s.repo.Update(ctx, service)
}

func validate(s domain.Service) error {
	n := utf8.RuneCountInString(s.Name)
	if n < minNameLength || n > maxNameLength {
		return apperr.New(apperr.InvalidArgument, "name must be between 2 and 100 characters")
	}
	if s.DurationMin <= 0 || s.DurationMin > maxDurationMin {
		return apperr.New(apperr.InvalidArgument, "duration must be between 1 and 480 minutes")
	}
	if s.PriceCents < 0 {
		return apperr.New(apperr.InvalidArgument, "price cannot be negative")
	}
	return nil
}
