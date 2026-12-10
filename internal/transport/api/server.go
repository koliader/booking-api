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
	"github.com/koliader/booking-api/internal/domain"
	bookings_service "github.com/koliader/booking-api/internal/service/bookings"
	"github.com/koliader/booking-api/internal/transport/api/validator"
)

// The business logic the handlers call into. Each is the slice of a service
// this transport uses; requests and responses are converted here.

type ServicesService interface {
	ListActive(ctx context.Context) ([]domain.Service, error)
}

type MastersService interface {
	ListActive(ctx context.Context) ([]domain.Master, error)
}

type BookingsService interface {
	Create(ctx context.Context, p bookings_service.CreateParams) (domain.Booking, error)
}

// Services groups what NewServer needs, so adding one is not a signature change
// at every call site.
type Services struct {
	Services ServicesService
	Masters  MastersService
	Bookings BookingsService
	Health   HealthCheck
}

// timeout bounds a whole request, database calls included.
const timeout = 15 * time.Second

// shutdownTimeout is how long in-flight requests get to finish once the
// process is asked to stop.
const shutdownTimeout = 20 * time.Second

// HealthCheck reports whether a dependency the API needs is reachable.
type HealthCheck func(ctx context.Context) error

type Server struct {
	router   *gin.Engine
	config   config.Config
	health   HealthCheck
	services ServicesService
	masters  MastersService
	bookings BookingsService
}

func NewServer(config config.Config, deps Services) *Server {
	if config.Environment != "dev" {
		gin.SetMode(gin.ReleaseMode)
	}
	validator.Setup()
	server := &Server{
		config:   config,
		health:   deps.Health,
		services: deps.Services,
		masters:  deps.Masters,
		bookings: deps.Bookings,
	}
	server.setupRouter()
	return server
}

func (s *Server) setupRouter() {
	router := gin.New()
	router.ContextWithFallback = true

	// Every middleware that applies to all routes is attached here; the admin
	// check is attached per group.
	router.Use(gin.Recovery(), requestLogger(), requestTimeout(timeout), limitBody())

	router.GET("/health", s.healthz)

	// public
	router.GET("/services", s.listServices)
	router.GET("/masters", s.listMasters)
	router.POST("/bookings", s.createBooking)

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
