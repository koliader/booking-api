// Package app wires the service together and runs it until the process is
// asked to stop.
package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/koliader/booking-api/internal/config"
	auth_service "github.com/koliader/booking-api/internal/service/auth"
	bookings_service "github.com/koliader/booking-api/internal/service/bookings"
	masters_service "github.com/koliader/booking-api/internal/service/masters"
	services_service "github.com/koliader/booking-api/internal/service/services"
	"github.com/koliader/booking-api/internal/store/db"
	sqlc "github.com/koliader/booking-api/internal/store/db/sqlc"
	"github.com/koliader/booking-api/internal/token"
	"github.com/koliader/booking-api/internal/transport/api"
)

func Run(cfg config.Config) error {
	setupLogger(cfg.Environment)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hours, err := bookings_service.NewWorkingHours(cfg.SalonTimezone, cfg.OpensAt, cfg.ClosesAt)
	if err != nil {
		return fmt.Errorf("invalid working hours: %w", err)
	}

	tokenMaker, err := token.NewJWTMaker(cfg.TokenKey)
	if err != nil {
		return fmt.Errorf("cannot create token maker: %w", err)
	}

	connPool, err := pgxpool.New(ctx, cfg.DBSource)
	if err != nil {
		return fmt.Errorf("cannot connect to db: %w", err)
	}
	defer connPool.Close()
	store := sqlc.NewStore(connPool)

	serviceRepo := db.NewPostgresServiceRepository(store)
	masterRepo := db.NewPostgresMasterRepository(store)
	bookingRepo := db.NewPostgresBookingRepository(store, nil)

	server, err := api.NewServer(cfg, api.Services{
		Services: services_service.NewService(serviceRepo),
		Masters:  masters_service.NewService(masterRepo),
		Bookings: bookings_service.NewService(bookingRepo, serviceRepo, masterRepo, hours),
		Auth: auth_service.NewService(
			auth_service.Admin{Login: cfg.AdminLogin, PasswordHash: cfg.AdminPasswordHash},
			tokenMaker,
			cfg.AccessTokenDuration,
		),
		Tokens: tokenMaker,
		Health: connPool.Ping,
	})
	if err != nil {
		return fmt.Errorf("cannot create server: %w", err)
	}
	if err := server.Serve(ctx, cfg.ServerAddress); err != nil {
		return fmt.Errorf("cannot serve: %w", err)
	}
	log.Info().Msg("booking-api stopped")
	return nil
}

// setupLogger writes readable lines in development and JSON everywhere else.
func setupLogger(environment string) {
	if environment == "dev" {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	}
	zerolog.DefaultContextLogger = &log.Logger
}
