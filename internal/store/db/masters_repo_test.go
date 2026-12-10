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

func newMasterRepo() *db.PostgresMasterRepository {
	return db.NewPostgresMasterRepository(testStore)
}

func TestPostgresMasterRepository(t *testing.T) {
	requireDB(t)
	ctx := context.Background()
	repo := newMasterRepo()
	f := newFixture(t)

	got, err := repo.Get(ctx, f.master.ID)
	require.NoError(t, err)
	require.Equal(t, f.master, got)
	require.True(t, got.Active)
	require.Equal(t, []uuid.UUID{f.service.ID}, got.ServiceIDs)

	t.Run("list carries each master's services", func(t *testing.T) {
		masters, err := repo.List(ctx, true)
		require.NoError(t, err)
		require.Contains(t, masters, f.master)
	})

	t.Run("list for service", func(t *testing.T) {
		masters, err := repo.ListForService(ctx, f.service.ID)
		require.NoError(t, err)
		require.Len(t, masters, 1)
		require.Equal(t, f.master.ID, masters[0].ID)
	})

	t.Run("update replaces the services", func(t *testing.T) {
		other := newFixture(t)
		changed := f.master
		changed.Name = uniqueName("Renamed")
		changed.ServiceIDs = []uuid.UUID{other.service.ID}

		updated, err := repo.Update(ctx, changed)
		require.NoError(t, err)
		require.Equal(t, changed, updated)

		got, err := repo.Get(ctx, f.master.ID)
		require.NoError(t, err)
		require.Equal(t, changed, got)

		forOld, err := repo.ListForService(ctx, f.service.ID)
		require.NoError(t, err)
		require.Empty(t, forOld)
	})

	t.Run("unknown service rolls the whole create back", func(t *testing.T) {
		name := uniqueName("Rolled back")
		_, err := repo.Create(ctx, domain.Master{Name: name, ServiceIDs: []uuid.UUID{uuid.New()}})
		requireCode(t, err, apperr.InvalidArgument)

		all, err := repo.List(ctx, false)
		require.NoError(t, err)
		for _, m := range all {
			require.NotEqual(t, name, m.Name, "the master must not be stored without its services")
		}
	})

	t.Run("missing master", func(t *testing.T) {
		_, err := repo.Get(ctx, uuid.New())
		requireCode(t, err, apperr.NotFound)

		_, err = repo.Update(ctx, domain.Master{ID: uuid.New(), Name: uniqueName("Ghost")})
		requireCode(t, err, apperr.NotFound)
	})
}
