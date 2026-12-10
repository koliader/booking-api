package auth_service

import (
	"context"
	"testing"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/token"
)

// cheapParams keep the test fast. Verification uses the parameters stored in
// the hash, so the service is exercised the same way as with a real one.
var cheapParams = &argon2id.Params{Memory: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}

var expiresAt = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

type fakeTokens struct {
	subject, role string
	duration      time.Duration
}

func (f *fakeTokens) CreateToken(subject, role string, duration time.Duration) (string, *token.Payload, error) {
	f.subject, f.role, f.duration = subject, role, duration
	p := &token.Payload{Role: role}
	p.Subject = subject
	p.ExpiresAt = jwt.NewNumericDate(expiresAt)
	return "signed", p, nil
}

func newTestService(t *testing.T) (*Service, *fakeTokens) {
	t.Helper()
	hash, err := argon2id.CreateHash("correct horse battery", cheapParams)
	require.NoError(t, err)
	tokens := &fakeTokens{}
	return NewService(Admin{Login: "admin", PasswordHash: hash}, tokens, 12*time.Hour), tokens
}

func TestLogin(t *testing.T) {
	svc, tokens := newTestService(t)

	got, err := svc.Login(context.Background(), "admin", "correct horse battery")
	require.NoError(t, err)
	require.Equal(t, "signed", got.AccessToken)
	require.True(t, expiresAt.Equal(got.ExpiresAt))
	require.Equal(t, "admin", tokens.subject)
	require.Equal(t, token.RoleAdmin, tokens.role)
	require.Equal(t, 12*time.Hour, tokens.duration)
}

func TestLoginRejects(t *testing.T) {
	for name, creds := range map[string][2]string{
		"wrong password": {"admin", "Tr0ub4dor&3"},
		"wrong login":    {"root", "correct horse battery"},
		"empty":          {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			svc, tokens := newTestService(t)

			_, err := svc.Login(context.Background(), creds[0], creds[1])
			e, ok := apperr.As(err)
			require.True(t, ok, "want *apperr.Error, got %v", err)
			require.Equal(t, apperr.Unauthenticated, e.Code)
			require.Equal(t, "invalid login or password", e.Message, "the same message for login and password")
			require.Empty(t, tokens.role, "no token is issued")
		})
	}
}

func TestLoginWithBrokenHashIsAnInternalError(t *testing.T) {
	svc := NewService(Admin{Login: "admin", PasswordHash: "not-a-hash"}, &fakeTokens{}, time.Hour)

	_, err := svc.Login(context.Background(), "admin", "anything")
	require.Error(t, err)
	require.Equal(t, apperr.Internal, apperr.CodeOf(err), "a config fault is not reported as a bad password")
}
