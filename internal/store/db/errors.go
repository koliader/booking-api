// Package db holds the Postgres repositories: each implements a repository
// interface declared by the service that uses it, over the generated queries
// in db/sqlc, and speaks only domain types to its caller.
package db

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/koliader/booking-api/internal/apperr"
	errdb "github.com/koliader/booking-api/internal/apperr/db"
)

// constraintErrors names, by constraint, the failures a caller can fix. The
// service validates first, so these are the backstop for races and for rules
// only the database can check (uniqueness, overlap).
var constraintErrors = map[string]*apperr.Error{
	"bookings_no_overlap":             apperr.New(apperr.AlreadyExists, "this time is already taken"),
	"services_name_key":               apperr.New(apperr.AlreadyExists, "a service with this name already exists"),
	"bookings_service_id_fkey":        apperr.New(apperr.InvalidArgument, "unknown service"),
	"bookings_master_id_fkey":         apperr.New(apperr.InvalidArgument, "unknown master"),
	"master_services_service_id_fkey": apperr.New(apperr.InvalidArgument, "unknown service"),
	"master_services_master_id_fkey":  apperr.New(apperr.NotFound, "master not found"),
}

// translate turns a database error into an *apperr.Error the caller can act
// on, keeping the original as its cause. notFound is the message for a
// missing row. Anything unrecognised stays an internal error.
func translate(err error, op, notFound string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Wrap(apperr.NotFound, notFound, err)
	}
	if known, ok := constraintErrors[errdb.ConstraintName(err)]; ok {
		return apperr.Wrap(known.Code, known.Message, err)
	}
	if errdb.ErrorCode(err) == errdb.CheckViolation {
		return apperr.Wrap(apperr.InvalidArgument, "value out of the allowed range", err)
	}
	return fmt.Errorf("%s: %w", op, err)
}
