// Package masters_service manages the people who perform services.
package masters_service

import (
	"context"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
)

const (
	minNameLength = 2
	// Matches masters_name_length_check in the migration.
	maxNameLength = 100
)

// Repository is the slice of storage this service uses.
type Repository interface {
	List(ctx context.Context, onlyActive bool) ([]domain.Master, error)
	Create(ctx context.Context, m domain.Master) (domain.Master, error)
	Update(ctx context.Context, m domain.Master) (domain.Master, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// CreateParams is a new master; they start active.
type CreateParams struct {
	Name       string
	ServiceIDs []uuid.UUID
}

// UpdateParams is the complete desired state of a master.
type UpdateParams struct {
	ID         uuid.UUID
	Name       string
	Active     bool
	ServiceIDs []uuid.UUID
}
