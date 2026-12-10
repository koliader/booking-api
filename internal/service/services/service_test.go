package services_service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/domain"
)

type fakeRepo struct {
	onlyActive bool
	saved      []domain.Service
}

func (f *fakeRepo) List(_ context.Context, onlyActive bool) ([]domain.Service, error) {
	f.onlyActive = onlyActive
	return []domain.Service{}, nil
}

func (f *fakeRepo) Create(_ context.Context, s domain.Service) (domain.Service, error) {
	f.saved = append(f.saved, s)
	s.ID = uuid.New()
	s.Active = true
	return s, nil
}

func (f *fakeRepo) Update(_ context.Context, s domain.Service) (domain.Service, error) {
	f.saved = append(f.saved, s)
	return s, nil
}

func TestList(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)

	_, err := svc.ListActive(context.Background())
	require.NoError(t, err)
	require.True(t, repo.onlyActive)

	_, err = svc.ListAll(context.Background())
	require.NoError(t, err)
	require.False(t, repo.onlyActive)
}

func TestCreateTrimsName(t *testing.T) {
	repo := &fakeRepo{}
	created, err := NewService(repo).Create(context.Background(), CreateParams{
		Name: "  Pedicure ", DurationMin: 60, PriceCents: 2300,
	})
	require.NoError(t, err)
	require.Equal(t, "Pedicure", created.Name)
}

func TestValidation(t *testing.T) {
	tests := []struct {
		name    string
		params  UpdateParams
		message string
	}{
		{"short name", UpdateParams{Name: " a ", DurationMin: 30}, "name must be between 2 and 100 characters"},
		{"long name", UpdateParams{Name: strings.Repeat("x", 101), DurationMin: 30}, "name must be between 2 and 100 characters"},
		{"zero duration", UpdateParams{Name: "Manicure"}, "duration must be between 1 and 480 minutes"},
		{"day-long duration", UpdateParams{Name: "Manicure", DurationMin: 481}, "duration must be between 1 and 480 minutes"},
		{"negative price", UpdateParams{Name: "Manicure", DurationMin: 30, PriceCents: -1}, "price cannot be negative"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{}
			_, err := NewService(repo).Update(context.Background(), tt.params)
			e, ok := apperr.As(err)
			require.True(t, ok, "want *apperr.Error, got %v", err)
			require.Equal(t, apperr.InvalidArgument, e.Code)
			require.Equal(t, tt.message, e.Message)
			require.Empty(t, repo.saved, "nothing is stored")
		})
	}
}
