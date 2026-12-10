package auth_service

import (
	"context"
	"crypto/subtle"
	"fmt"

	"github.com/alexedwards/argon2id"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/token"
)

// Login checks the admin's credentials and returns an access token.
//
// A wrong login and a wrong password fail with the same message and take
// about the same time: the password is checked even when the login is wrong,
// so neither the answer nor its timing tells which half was right.
func (s *Service) Login(_ context.Context, login, password string) (Token, error) {
	loginOK := subtle.ConstantTimeCompare([]byte(login), []byte(s.admin.Login)) == 1

	passwordOK, err := argon2id.ComparePasswordAndHash(password, s.admin.PasswordHash)
	if err != nil {
		// A malformed hash is a configuration fault, not a failed login.
		return Token{}, fmt.Errorf("check admin password: %w", err)
	}
	if !loginOK || !passwordOK {
		return Token{}, apperr.New(apperr.Unauthenticated, authError)
	}

	accessToken, payload, err := s.tokenMaker.CreateToken(s.admin.Login, token.RoleAdmin, s.accessDuration)
	if err != nil {
		return Token{}, fmt.Errorf("create access token: %w", err)
	}
	return Token{AccessToken: accessToken, ExpiresAt: payload.ExpiresAt.Time}, nil
}
