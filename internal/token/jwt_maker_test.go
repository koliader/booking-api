package token

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const testKey = "test-signing-key-at-least-32-characters"

func newTestMaker(t *testing.T, now time.Time) *JWTMaker {
	t.Helper()
	m, err := NewJWTMaker(testKey)
	require.NoError(t, err)
	m.now = func() time.Time { return now }
	return m
}

func TestCreateAndVerify(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	m := newTestMaker(t, now)

	signed, created, err := m.CreateToken("admin", RoleAdmin, time.Hour)
	require.NoError(t, err)
	require.True(t, now.Add(time.Hour).Equal(created.ExpiresAt.Time))

	payload, err := m.VerifyToken(signed)
	require.NoError(t, err)
	require.Equal(t, "admin", payload.Subject)
	require.True(t, payload.IsAdmin())
}

func TestVerifyRejects(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	m := newTestMaker(t, now)
	valid, _, err := m.CreateToken("admin", RoleAdmin, time.Hour)
	require.NoError(t, err)

	t.Run("expired", func(t *testing.T) {
		later := newTestMaker(t, now.Add(time.Hour+time.Second))
		_, err := later.VerifyToken(valid)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("signed with another key", func(t *testing.T) {
		other, err := NewJWTMaker("another-signing-key-at-least-32-chars!!")
		require.NoError(t, err)
		_, err = other.VerifyToken(valid)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("alg none", func(t *testing.T) {
		unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, newPayload("admin", RoleAdmin, now, time.Hour)).
			SignedString(jwt.UnsafeAllowNoneSignatureType)
		require.NoError(t, err)
		_, err = m.VerifyToken(unsigned)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("another HMAC algorithm with the right key", func(t *testing.T) {
		hs512, err := jwt.NewWithClaims(jwt.SigningMethodHS512, newPayload("admin", RoleAdmin, now, time.Hour)).
			SignedString([]byte(testKey))
		require.NoError(t, err)
		_, err = m.VerifyToken(hs512)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("no expiry", func(t *testing.T) {
		forever, err := jwt.NewWithClaims(jwt.SigningMethodHS256, &Payload{Role: RoleAdmin}).
			SignedString([]byte(testKey))
		require.NoError(t, err)
		_, err = m.VerifyToken(forever)
		require.ErrorIs(t, err, ErrInvalidToken)
	})

	t.Run("garbage", func(t *testing.T) {
		_, err := m.VerifyToken("not.a.token")
		require.ErrorIs(t, err, ErrInvalidToken)
	})
}

func TestNewJWTMakerRejectsShortKey(t *testing.T) {
	_, err := NewJWTMaker("short")
	require.Error(t, err)
}
