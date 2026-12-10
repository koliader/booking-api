package db

import (
	"context"

	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/domain"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
)

const masterNotFound = "master not found"

type PostgresMasterRepository struct {
	store *sqlc.Store
}

func NewPostgresMasterRepository(store *sqlc.Store) *PostgresMasterRepository {
	return &PostgresMasterRepository{store: store}
}

// List returns the masters by name with the services each performs;
// onlyActive leaves out the inactive ones.
func (r *PostgresMasterRepository) List(ctx context.Context, onlyActive bool) ([]domain.Master, error) {
	rows, err := r.store.ListMasters(ctx, onlyActive)
	if err != nil {
		return nil, translate(err, "list masters", masterNotFound)
	}
	links, err := r.store.ListMasterServices(ctx)
	if err != nil {
		return nil, translate(err, "list master services", masterNotFound)
	}

	serviceIDs := make(map[uuid.UUID][]uuid.UUID, len(rows))
	for _, link := range links {
		serviceIDs[link.MasterID] = append(serviceIDs[link.MasterID], link.ServiceID)
	}
	masters := make([]domain.Master, len(rows))
	for i, row := range rows {
		masters[i] = toMaster(row, serviceIDs[row.ID])
	}
	return masters, nil
}

func (r *PostgresMasterRepository) Get(ctx context.Context, id uuid.UUID) (domain.Master, error) {
	row, err := r.store.GetMaster(ctx, id)
	if err != nil {
		return domain.Master{}, translate(err, "get master", masterNotFound)
	}
	serviceIDs, err := r.store.ListServiceIDsOfMaster(ctx, id)
	if err != nil {
		return domain.Master{}, translate(err, "list master services", masterNotFound)
	}
	return toMaster(row, serviceIDs), nil
}

// ListForService returns the active masters who perform an active service,
// without their service lists.
func (r *PostgresMasterRepository) ListForService(ctx context.Context, serviceID uuid.UUID) ([]domain.Master, error) {
	rows, err := r.store.ListMastersForService(ctx, serviceID)
	if err != nil {
		return nil, translate(err, "list masters for service", masterNotFound)
	}
	masters := make([]domain.Master, len(rows))
	for i, row := range rows {
		masters[i] = toMaster(row, nil)
	}
	return masters, nil
}

// Create stores a new, active master with the services they perform, in one
// transaction; m.ID and m.Active are ignored.
func (r *PostgresMasterRepository) Create(ctx context.Context, m domain.Master) (domain.Master, error) {
	var created domain.Master
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.CreateMaster(ctx, m.Name)
		if err != nil {
			return err
		}
		if err := setServices(ctx, q, row.ID, m.ServiceIDs); err != nil {
			return err
		}
		created = toMaster(row, m.ServiceIDs)
		return nil
	})
	if err != nil {
		return domain.Master{}, translate(err, "create master", masterNotFound)
	}
	return created, nil
}

// Update replaces the name, active flag and services of the master with m.ID,
// in one transaction.
func (r *PostgresMasterRepository) Update(ctx context.Context, m domain.Master) (domain.Master, error) {
	var updated domain.Master
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.UpdateMaster(ctx, sqlc.UpdateMasterParams{ID: m.ID, Name: m.Name, Active: m.Active})
		if err != nil {
			return err
		}
		if err := q.DeleteMasterServices(ctx, m.ID); err != nil {
			return err
		}
		if err := setServices(ctx, q, m.ID, m.ServiceIDs); err != nil {
			return err
		}
		updated = toMaster(row, m.ServiceIDs)
		return nil
	})
	if err != nil {
		return domain.Master{}, translate(err, "update master", masterNotFound)
	}
	return updated, nil
}

func setServices(ctx context.Context, q *sqlc.Queries, masterID uuid.UUID, serviceIDs []uuid.UUID) error {
	for _, serviceID := range serviceIDs {
		err := q.AddMasterService(ctx, sqlc.AddMasterServiceParams{MasterID: masterID, ServiceID: serviceID})
		if err != nil {
			return err
		}
	}
	return nil
}

func toMaster(row sqlc.Master, serviceIDs []uuid.UUID) domain.Master {
	if serviceIDs == nil {
		serviceIDs = []uuid.UUID{}
	}
	return domain.Master{
		ID:         row.ID,
		Name:       row.Name,
		Active:     row.Active,
		ServiceIDs: serviceIDs,
	}
}
