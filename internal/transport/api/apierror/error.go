// Package apierror turns failures into the HTTP status and body the client
// reads: always {"error": "<message>"}.
package apierror

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/koliader/booking-api/internal/apperr"
)

func ErrorResponse(message string) gin.H {
	return gin.H{"error": message}
}

// Status maps an error code to the HTTP status that tells the client what to
// do next.
func Status(code apperr.Code) int {
	switch code {
	case apperr.InvalidArgument:
		return http.StatusBadRequest
	case apperr.Unauthenticated:
		return http.StatusUnauthorized
	case apperr.PermissionDenied:
		// Authenticated, but not allowed: 403 rather than 401, so a client
		// does not take it for an expired session.
		return http.StatusForbidden
	case apperr.NotFound:
		return http.StatusNotFound
	case apperr.AlreadyExists, apperr.FailedPrecondition:
		// A taken slot, a duplicate name, a cancelled booking to be moved: the
		// request was fine, the state conflicts with it.
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// InvalidArguments reports a request that failed binding, in terms the
// person filling in the form can act on, rather than the validator's own
// wording ("Key: 'createBookingRequest.Phone' Error:Field validation...").
func InvalidArguments(err error) gin.H {
	var invalid validator.ValidationErrors
	if errors.As(err, &invalid) {
		// One at a time: a form highlights one field at a time anyway.
		return ErrorResponse(describeValidation(invalid[0]))
	}
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var maxBytes *http.MaxBytesError
	switch {
	case errors.Is(err, io.EOF):
		return ErrorResponse("request body is empty")
	case errors.As(err, &syntax), errors.Is(err, io.ErrUnexpectedEOF):
		return ErrorResponse("request body is not valid JSON")
	case errors.As(err, &typeErr):
		return ErrorResponse(humanName(typeErr.Field) + " has the wrong type")
	case errors.As(err, &maxBytes):
		return ErrorResponse("request body is too large")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return ErrorResponse("unknown field " + strings.TrimPrefix(err.Error(), "json: unknown field "))
	case strings.Contains(err.Error(), "parsing time"):
		return ErrorResponse("times must be RFC 3339, e.g. 2026-12-11T10:30:00+02:00")
	}
	return ErrorResponse(err.Error())
}

// describeValidation turns one failed rule into a sentence.
func describeValidation(field validator.FieldError) string {
	label := humanName(field.Field())
	param := field.Param()

	switch field.Tag() {
	case "required":
		return label + " is required"
	case "uuid":
		return label + " must be an id"
	case "min":
		if field.Kind() == reflect.String {
			return label + " must be at least " + param + " characters"
		}
		return label + " must be at least " + param
	case "max":
		if field.Kind() == reflect.String {
			return label + " must be at most " + param + " characters"
		}
		return label + " must be at most " + param
	case "oneof":
		return label + " must be one of: " + param
	default:
		// An unrecognised rule is still a real failure, so it is reported as
		// the validator names it rather than dropped.
		return label + " is not valid (" + field.Tag() + ")"
	}
}

// humanName renders a JSON field name ("service_id") for a sentence.
func humanName(field string) string {
	if field == "" {
		return "a field"
	}
	return strings.ReplaceAll(field, "_", " ")
}
