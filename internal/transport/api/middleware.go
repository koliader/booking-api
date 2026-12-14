package api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// requestLogger logs every request once it has been answered, with the reason
// of a failure: the handlers leave it in c.Errors. Bodies, query strings and
// headers are never logged, because they hold clients' details and passwords.
func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		status := c.Writer.Status()
		if c.Request.URL.Path == "/health" && status == http.StatusOK {
			return // the host probes it every few seconds
		}
		event := log.Info()
		switch {
		case status >= http.StatusInternalServerError:
			event = log.Error()
		case status >= http.StatusBadRequest:
			event = log.Warn()
		}
		if last := c.Errors.Last(); last != nil {
			event = event.AnErr("reason", last.Err)
		}
		if status == http.StatusTooManyRequests {
			event = event.Str("client_ip", c.ClientIP()) // who to block
		}
		event.
			Str("method", c.Request.Method).
			Str("path", c.Request.URL.Path).
			Int("status", status).
			Dur("duration", time.Since(start)).
			Msg("request")
	}
}

// requestTimeout bounds every request, database calls included. Handlers read
// the deadline from the request context (ContextWithFallback).
func requestTimeout(d time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), d)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
