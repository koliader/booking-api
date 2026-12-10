// Package middleware guards the admin routes.
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/koliader/booking-api/internal/token"
	"github.com/koliader/booking-api/internal/transport/api/apierror"
)

const (
	authHeaderKey           = "Authorization"
	authorizationTypeBearer = "bearer"
	// AuthorizationPayloadKey is where the verified token payload is kept on
	// the request context for the handlers behind the middleware.
	AuthorizationPayloadKey = "authorization_payload"
)

// TokenVerifier checks an access token and returns what it says.
type TokenVerifier interface {
	VerifyToken(token string) (*token.Payload, error)
}

type Middleware struct {
	tokens TokenVerifier
}

func NewMiddleware(tokens TokenVerifier) *Middleware {
	return &Middleware{tokens: tokens}
}

// AdminMiddleware lets a request through only with a valid, unexpired admin
// token in "Authorization: Bearer <token>". The reason a token was refused is
// not returned: it would tell a guesser how close they came.
func (m *Middleware) AdminMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		accessToken, ok := bearerToken(ctx.GetHeader(authHeaderKey))
		if !ok {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized,
				apierror.ErrorResponse("missing or malformed bearer token"))
			return
		}
		payload, err := m.tokens.VerifyToken(accessToken)
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized,
				apierror.ErrorResponse("invalid or expired token"))
			return
		}
		if !payload.IsAdmin() {
			ctx.AbortWithStatusJSON(http.StatusForbidden, apierror.ErrorResponse("no access"))
			return
		}
		ctx.Set(AuthorizationPayloadKey, payload)
		ctx.Next()
	}
}

func bearerToken(header string) (string, bool) {
	fields := strings.Fields(header)
	if len(fields) != 2 || strings.ToLower(fields[0]) != authorizationTypeBearer {
		return "", false
	}
	return fields[1], true
}
