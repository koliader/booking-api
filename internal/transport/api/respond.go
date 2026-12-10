package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"github.com/koliader/booking-api/internal/apperr"
	"github.com/koliader/booking-api/internal/transport/api/apierror"
)

// The helpers every handler answers through, so a failure is reported the
// same way on every route.

// maxBodyBytes bounds a request body. A booking is well under 1 KiB; the
// limit keeps a hostile body from being read into memory.
const maxBodyBytes = 16 << 10

// badRequest reports a request that failed binding or validation.
func badRequest(ctx *gin.Context, err error) {
	ctx.JSON(http.StatusBadRequest, apierror.InvalidArguments(err))
}

// fail reports an error from a service. An *apperr.Error is shown to the
// client as it is; anything else is logged and reported as an internal error,
// so database or driver details never reach the response.
func fail(ctx *gin.Context, err error) {
	appErr, ok := apperr.As(err)
	if !ok || appErr.Code == apperr.Internal {
		log.Error().Err(err).
			Str("method", ctx.Request.Method).
			Str("path", ctx.Request.URL.Path).
			Msg("request failed")
		ctx.JSON(http.StatusInternalServerError, apierror.ErrorResponse("internal error"))
		return
	}
	ctx.JSON(apierror.Status(appErr.Code), apierror.ErrorResponse(appErr.Message))
}

// limitBody caps every request body at maxBodyBytes.
func limitBody() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
		c.Next()
	}
}
