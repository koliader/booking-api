// Package token issues and checks the access tokens of the admin API.
package token

import "time"

// Maker creates and verifies signed access tokens.
type Maker interface {
	CreateToken(subject, role string, duration time.Duration) (string, *Payload, error)
	VerifyToken(token string) (*Payload, error)
}
