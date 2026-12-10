// Package services_service manages what the salon offers.
package services_service

import (
	"context"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
)

const (
	minNameLength = 2
	// Matches services_name_length_check in the migration, so the database
	// stays the backstop and this is the error the admin actually reads.
	maxNameLength = 100
	// Matches services_duration_check: a working day at most.
	maxDurationMin = 480
)

// Repository is the slice of storage this service uses.
type Repository interface {
	List(ctx context.Context, onlyActive bool) ([]domain.Service, error)
	Create(ctx context.Context, s domain.Service) (domain.Service, error)
	Update(ctx context.Context, s domain.Service) (domain.Service, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// CreateParams is a new service; it starts active.
type CreateParams struct {
	Name        string
	DurationMin int32
	PriceCents  int32
	PriceFrom   bool
}

// UpdateParams is the complete desired state of a service.
type UpdateParams struct {
	ID          uuid.UUID
	Name        string
	DurationMin int32
	PriceCents  int32
	PriceFrom   bool
	Active      bool
}
