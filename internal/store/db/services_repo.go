package db

import (
	"context"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
)

const serviceNotFound = "service not found"

type PostgresServiceRepository struct {
	store *sqlc.Store
}

func NewPostgresServiceRepository(store *sqlc.Store) *PostgresServiceRepository {
	return &PostgresServiceRepository{store: store}
}

// List returns the services by name; onlyActive leaves out the inactive ones.
func (r *PostgresServiceRepository) List(ctx context.Context, onlyActive bool) ([]domain.Service, error) {
	rows, err := r.store.ListServices(ctx, onlyActive)
	if err != nil {
		return nil, translate(err, "list services", serviceNotFound)
	}
	services := make([]domain.Service, len(rows))
	for i, row := range rows {
		services[i] = toService(row)
	}
	return services, nil
}

func (r *PostgresServiceRepository) Get(ctx context.Context, id uuid.UUID) (domain.Service, error) {
	row, err := r.store.GetService(ctx, id)
	if err != nil {
		return domain.Service{}, translate(err, "get service", serviceNotFound)
	}
	return toService(row), nil
}

// Create stores a new, active service; s.ID and s.Active are ignored.
func (r *PostgresServiceRepository) Create(ctx context.Context, s domain.Service) (domain.Service, error) {
	row, err := r.store.CreateService(ctx, sqlc.CreateServiceParams{
		Name:        s.Name,
		DurationMin: s.DurationMin,
		PriceCents:  s.PriceCents,
		PriceFrom:   s.PriceFrom,
	})
	if err != nil {
		return domain.Service{}, translate(err, "create service", serviceNotFound)
	}
	return toService(row), nil
}

// Update replaces every editable field of the service with s.ID.
func (r *PostgresServiceRepository) Update(ctx context.Context, s domain.Service) (domain.Service, error) {
	row, err := r.store.UpdateService(ctx, sqlc.UpdateServiceParams{
		ID:          s.ID,
		Name:        s.Name,
		DurationMin: s.DurationMin,
		PriceCents:  s.PriceCents,
		PriceFrom:   s.PriceFrom,
		Active:      s.Active,
	})
	if err != nil {
		return domain.Service{}, translate(err, "update service", serviceNotFound)
	}
	return toService(row), nil
}

func toService(row sqlc.Service) domain.Service {
	return domain.Service{
		ID:          row.ID,
		Name:        row.Name,
		DurationMin: row.DurationMin,
		PriceCents:  row.PriceCents,
		PriceFrom:   row.PriceFrom,
		Active:      row.Active,
	}
}
