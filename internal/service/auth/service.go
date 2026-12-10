// Package auth_service signs the admin in.
package auth_service

import (
	"time"

	"github.com/koliader/booking-api/internal/token"
)

const authError = "invalid login or password"

// TokenMaker issues the access token of a signed-in admin.
type TokenMaker interface {
	CreateToken(subject, role string, duration time.Duration) (string, *token.Payload, error)
}

// Admin is the one account allowed into the admin API.
type Admin struct {
	Login        string
	PasswordHash string
}

type Service struct {
	admin          Admin
	tokenMaker     TokenMaker
	accessDuration time.Duration
}

func NewService(admin Admin, tokenMaker TokenMaker, accessDuration time.Duration) *Service {
	return &Service{admin: admin, tokenMaker: tokenMaker, accessDuration: accessDuration}
}

// Token is an access token and when it stops being accepted.
type Token struct {
	AccessToken string
	ExpiresAt   time.Time
}
