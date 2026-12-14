// Package api is the HTTP transport: routing, request binding and the
// mapping of service results to responses.
package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/koliader/booking-api/internal/config"
	"github.com/koliader/booking-api/internal/domain"
	auth_service "github.com/koliader/booking-api/internal/service/auth"
	bookings_service "github.com/koliader/booking-api/internal/service/bookings"
	masters_service "github.com/koliader/booking-api/internal/service/masters"
	services_service "github.com/koliader/booking-api/internal/service/services"
	"github.com/koliader/booking-api/internal/transport/api/middleware"
	"github.com/koliader/booking-api/internal/transport/api/validator"
)

// The business logic the handlers call into. Each is the slice of a service
// this transport uses; requests and responses are converted here.

type ServicesService interface {
	ListActive(ctx context.Context) ([]domain.Service, error)
	ListAll(ctx context.Context) ([]domain.Service, error)
	Create(ctx context.Context, p services_service.CreateParams) (domain.Service, error)
	Update(ctx context.Context, p services_service.UpdateParams) (domain.Service, error)
}

type MastersService interface {
	ListActive(ctx context.Context) ([]domain.Master, error)
	ListAll(ctx context.Context) ([]domain.Master, error)
	Create(ctx context.Context, p masters_service.CreateParams) (domain.Master, error)
	Update(ctx context.Context, p masters_service.UpdateParams) (domain.Master, error)
}

type BookingsService interface {
	Create(ctx context.Context, p bookings_service.CreateParams) (domain.Booking, error)
	ListDay(ctx context.Context, date string) ([]domain.Booking, error)
	Slots(ctx context.Context, serviceID uuid.UUID, masterID *uuid.UUID, date string) ([]time.Time, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status domain.BookingStatus) (domain.Booking, error)
	Reschedule(ctx context.Context, p bookings_service.RescheduleParams) (domain.Booking, error)
}

type AuthService interface {
	Login(ctx context.Context, login, password string) (auth_service.Token, error)
}

// Outbox shows and repeats what the webhook could not deliver.
type Outbox interface {
	Backlog(ctx context.Context) (domain.EventBacklog, error)
	RequeueFailed(ctx context.Context) (int64, error)
}

// Services groups what NewServer needs, so adding one is not a signature change
// at every call site.
type Services struct {
	Services ServicesService
	Masters  MastersService
	Bookings BookingsService
	Auth     AuthService
	Outbox   Outbox
	Tokens   middleware.TokenVerifier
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
	auth     AuthService
	outbox   Outbox
	tokens   middleware.TokenVerifier
}

func NewServer(config config.Config, deps Services) (*Server, error) {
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
		auth:     deps.Auth,
		outbox:   deps.Outbox,
		tokens:   deps.Tokens,
	}
	if err := server.setupRouter(); err != nil {
		return nil, err
	}
	return server, nil
}

// Rate limits per client IP: a person booking makes a few requests; a script
// filling the calendar or guessing the admin password makes many.
var (
	bookingLimit = struct {
		every time.Duration
		burst int
	}{time.Minute, 5}
	loginLimit = struct {
		every time.Duration
		burst int
	}{time.Minute, 5}
)

func (s *Server) setupRouter() error {
	router := gin.New()
	router.ContextWithFallback = true
	if err := router.SetTrustedProxies(config.List(s.config.TrustedProxies)); err != nil {
		return fmt.Errorf("trusted proxies: %w", err)
	}

	// The logger is outside the recovery, so a panic is logged as a 500 too.
	// Every middleware that applies to all routes is attached here; the admin
	// check and the rate limits are attached per route below.
	router.Use(requestLogger(), gin.Recovery(), corsPolicy(config.List(s.config.CORSOrigins)),
		requestTimeout(timeout), limitBody())

	router.GET("/health", s.healthz)

	// public
	router.GET("/services", s.listServices)
	router.GET("/masters", s.listMasters)
	router.GET("/slots", s.listSlots)
	router.POST("/bookings", newIPLimiter(bookingLimit.every, bookingLimit.burst).middleware(), s.createBooking)
	router.POST("/auth/login", newIPLimiter(loginLimit.every, loginLimit.burst).middleware(), s.login)

	// admin
	admin := router.Group("/").Use(middleware.NewMiddleware(s.tokens).AdminMiddleware())
	admin.GET("/services/all", s.listAllServices)
	admin.POST("/services", s.createService)
	admin.PUT("/services/:id", s.updateService)
	admin.GET("/masters/all", s.listAllMasters)
	admin.POST("/masters", s.createMaster)
	admin.PUT("/masters/:id", s.updateMaster)
	admin.GET("/bookings", s.listBookings)
	admin.PATCH("/bookings/:id/status", s.updateBookingStatus)
	admin.PATCH("/bookings/:id/time", s.rescheduleBooking)
	admin.GET("/webhook/status", s.webhookStatus)
	admin.POST("/webhook/retry", s.retryWebhook)

	s.router = router
	return nil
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
