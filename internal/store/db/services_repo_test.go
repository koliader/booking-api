package db_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
	"github.com/koliader/booking-api/internal/store/db"
)

func newServiceRepo() *db.PostgresServiceRepository {
	return db.NewPostgresServiceRepository(testStore)
}

func TestPostgresServiceRepository(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	repo := newServiceRepo()

	created, err := repo.Create(ctx, domain.Service{
		Name:        uniqueName("Haircut"),
		DurationMin: 45,
		PriceCents:  1800,
		PriceFrom:   true,
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, created.ID)
	require.True(t, created.Active, "a new service is active")
	require.True(t, created.PriceFrom)

	got, err := repo.Get(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created, got)

	t.Run("update replaces the editable fields", func(t *testing.T) {
		changed := created
		changed.Name = uniqueName("Haircut long")
		changed.DurationMin = 60
		changed.Active = false

		updated, err := repo.Update(ctx, changed)
		require.NoError(t, err)
		require.Equal(t, changed, updated)
	})

	t.Run("list leaves out inactive services when asked", func(t *testing.T) {
		active, err := repo.List(ctx, true)
		require.NoError(t, err)
		require.NotContains(t, ids(active), created.ID)

		all, err := repo.List(ctx, false)
		require.NoError(t, err)
		require.Contains(t, ids(all), created.ID)
	})

	t.Run("duplicate name", func(t *testing.T) {
		name := uniqueName("Manicure")
		_, err := repo.Create(ctx, domain.Service{Name: name, DurationMin: 30})
		require.NoError(t, err)
		_, err = repo.Create(ctx, domain.Service{Name: name, DurationMin: 30})
		requireCode(t, err, apperr.AlreadyExists)
	})

	t.Run("check constraint is an invalid argument", func(t *testing.T) {
		_, err := repo.Create(ctx, domain.Service{Name: uniqueName("Zero"), DurationMin: 0})
		requireCode(t, err, apperr.InvalidArgument)
	})

	t.Run("missing service", func(t *testing.T) {
		_, err := repo.Get(ctx, uuid.New())
		requireCode(t, err, apperr.NotFound)

		_, err = repo.Update(ctx, domain.Service{ID: uuid.New(), Name: uniqueName("Ghost"), DurationMin: 30})
		requireCode(t, err, apperr.NotFound)
	})
}

func ids(services []domain.Service) []uuid.UUID {
	out := make([]uuid.UUID, len(services))
	for i, s := range services {
		out[i] = s.ID
	}
	return out
}
