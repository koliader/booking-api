package token

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// minSecretKeySize is the HS256 key length below which a key can be guessed.
const minSecretKeySize = 32

var ErrInvalidToken = errors.New("invalid token")

// JWTMaker signs tokens with HS256 and a shared secret.
type JWTMaker struct {
	secretKey []byte
	// now is the clock; tests replace it.
	now func() time.Time
}

func NewJWTMaker(secretKey string) (*JWTMaker, error) {
	if len(secretKey) < minSecretKeySize {
		return nil, fmt.Errorf("invalid key size: must be at least %d characters", minSecretKeySize)
	}
	return &JWTMaker{secretKey: []byte(secretKey), now: time.Now}, nil
}

func (m *JWTMaker) CreateToken(subject, role string, duration time.Duration) (string, *Payload, error) {
	payload := newPayload(subject, role, m.now(), duration)
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, payload).SignedString(m.secretKey)
	if err != nil {
		return "", nil, fmt.Errorf("sign token: %w", err)
	}
	return signed, payload, nil
}

// VerifyToken checks the signature and expiry of a token and returns its
// payload. Only HS256 is accepted: a token naming another algorithm ("none",
// or RS256 with the secret as a public key) is rejected before its signature
// is looked at.
func (m *JWTMaker) VerifyToken(tokenString string) (*Payload, error) {
	payload := &Payload{}
	_, err := jwt.ParseWithClaims(
		tokenString,
		payload,
		func(*jwt.Token) (any, error) { return m.secretKey, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(m.now),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	return payload, nil
}
