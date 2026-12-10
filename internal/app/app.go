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
	"github.com/koliader/booking-api/internal/transport/api"
)

func Run(cfg config.Config) error {
	setupLogger(cfg.Environment)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connPool, err := pgxpool.New(ctx, cfg.DBSource)
	if err != nil {
		return fmt.Errorf("cannot connect to db: %w", err)
	}
	defer connPool.Close()

	server := api.NewServer(cfg, connPool.Ping)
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
