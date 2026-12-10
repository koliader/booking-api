package masters_service

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

// ListActive returns the masters clients can book, by name.
func (s *Service) ListActive(ctx context.Context) ([]domain.Master, error) {
	return s.repo.List(ctx, true)
}

// ListAll returns every master, inactive ones included, by name.
func (s *Service) ListAll(ctx context.Context) ([]domain.Master, error) {
	return s.repo.List(ctx, false)
}

func (s *Service) Create(ctx context.Context, p CreateParams) (domain.Master, error) {
	master := domain.Master{
		Name:       strings.TrimSpace(p.Name),
		ServiceIDs: uniqueIDs(p.ServiceIDs),
	}
	if err := validate(master); err != nil {
		return domain.Master{}, err
	}
	return s.repo.Create(ctx, master)
}

func (s *Service) Update(ctx context.Context, p UpdateParams) (domain.Master, error) {
	master := domain.Master{
		ID:         p.ID,
		Name:       strings.TrimSpace(p.Name),
		Active:     p.Active,
		ServiceIDs: uniqueIDs(p.ServiceIDs),
	}
	if err := validate(master); err != nil {
		return domain.Master{}, err
	}
	return s.repo.Update(ctx, master)
}

func validate(m domain.Master) error {
	n := utf8.RuneCountInString(m.Name)
	if n < minNameLength || n > maxNameLength {
		return apperr.New(apperr.InvalidArgument, "name must be between 2 and 100 characters")
	}
	return nil
}

// uniqueIDs drops repeats, which would otherwise hit the master_services
// primary key and fail the whole save.
func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
