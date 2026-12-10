package masters_service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

type fakeRepo struct {
	saved []domain.Master
}

func (f *fakeRepo) List(context.Context, bool) ([]domain.Master, error) {
	return []domain.Master{}, nil
}

func (f *fakeRepo) Create(_ context.Context, m domain.Master) (domain.Master, error) {
	f.saved = append(f.saved, m)
	return m, nil
}

func (f *fakeRepo) Update(_ context.Context, m domain.Master) (domain.Master, error) {
	f.saved = append(f.saved, m)
	return m, nil
}

func TestCreateDropsRepeatedServices(t *testing.T) {
	repo := &fakeRepo{}
	a, b := uuid.New(), uuid.New()

	_, err := NewService(repo).Create(context.Background(), CreateParams{
		Name:       " Maria ",
		ServiceIDs: []uuid.UUID{a, b, a},
	})
	require.NoError(t, err)
	require.Equal(t, "Maria", repo.saved[0].Name)
	require.Equal(t, []uuid.UUID{a, b}, repo.saved[0].ServiceIDs)
}

func TestUpdateRejectsShortName(t *testing.T) {
	repo := &fakeRepo{}

	_, err := NewService(repo).Update(context.Background(), UpdateParams{ID: uuid.New(), Name: "M"})
	require.Equal(t, apperr.InvalidArgument, apperr.CodeOf(err))
	require.Empty(t, repo.saved)
}
