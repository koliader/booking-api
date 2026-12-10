package token

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// RoleAdmin is the role allowed to manage the catalogue and bookings.
const RoleAdmin = "ADMIN"

// Payload is what a token says about its holder.
type Payload struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// IsAdmin reports whether the payload belongs to an administrator.
func (p *Payload) IsAdmin() bool {
	return p != nil && p.Role == RoleAdmin
}

func newPayload(subject, role string, now time.Time, duration time.Duration) *Payload {
	return &Payload{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(duration)),
		},
	}
}
