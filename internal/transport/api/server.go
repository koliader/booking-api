// Package api is the HTTP transport: routing, request binding and the
// mapping of service results to responses.
package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/koliader/booking-api/internal/config"
)

// timeout bounds a whole request, database calls included.
const timeout = 15 * time.Second

// shutdownTimeout is how long in-flight requests get to finish once the
// process is asked to stop.
const shutdownTimeout = 20 * time.Second

// HealthCheck reports whether a dependency the API needs is reachable.
type HealthCheck func(ctx context.Context) error

type Server struct {
	router *gin.Engine
	config config.Config
	health HealthCheck
}

func NewServer(config config.Config, health HealthCheck) *Server {
	if config.Environment != "dev" {
		gin.SetMode(gin.ReleaseMode)
	}
	server := &Server{config: config, health: health}
	server.setupRouter()
	return server
}

func (s *Server) setupRouter() {
	router := gin.New()
	router.ContextWithFallback = true

	// Every middleware that applies to all routes is attached here; the admin
	// check is attached per group.
	router.Use(gin.Recovery(), requestLogger(), requestTimeout(timeout))

	router.GET("/health", s.healthz)

	s.router = router
}

// Serve answers HTTP on address until ctx is cancelled, then stops accepting
// connections and waits for in-flight requests to finish.
func (s *Server) Serve(ctx context.Context, address string) error {
	srv := &http.Server{
		Addr:              address,
		Handler:           s.router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return nil
}
