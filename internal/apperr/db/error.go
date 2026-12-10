// Package errdb reads Postgres errors.
package errdb

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	ForeignKeyViolation = "23503"
	UniqueViolation     = "23505"
	// A CHECK constraint rejected the row: the request itself was malformed.
	CheckViolation = "23514"
	// An EXCLUDE constraint rejected the row: for bookings, an overlapping slot.
	ExclusionViolation = "23P01"
)

// ErrorCode returns the SQLSTATE of a Postgres error, or "" when err is not one.
func ErrorCode(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code
	}
	return ""
}

// ConstraintName returns the constraint a Postgres error violated, or "" when
// err is not a Postgres error. One SQLSTATE covers several constraints, so the
// name is what tells the caller which input to change.
func ConstraintName(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.ConstraintName
	}
	return ""
}
