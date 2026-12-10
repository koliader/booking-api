// Package apperr is the error model of the service.
//
// Business code returns an *Error carrying a Code and the message the caller
// should read. It never builds transport errors itself: the HTTP status is
// derived from the Code in one place, in the transport.
package apperr

import (
	"errors"
	"fmt"
)

// Code classifies a failure by what the caller can do about it.
type Code int

const (
	Internal Code = iota
	InvalidArgument
	NotFound
	AlreadyExists
	PermissionDenied
	Unauthenticated
	FailedPrecondition
)

var codeNames = map[Code]string{
	Internal:           "internal",
	InvalidArgument:    "invalid argument",
	NotFound:           "not found",
	AlreadyExists:      "already exists",
	PermissionDenied:   "permission denied",
	Unauthenticated:    "unauthenticated",
	FailedPrecondition: "failed precondition",
}

func (c Code) String() string {
	if name, ok := codeNames[c]; ok {
		return name
	}
	return fmt.Sprintf("code(%d)", int(c))
}

// Error is a failure with a code and a message meant for the caller.
type Error struct {
	Code    Code
	Message string
	// Err is the underlying cause, when there is one, kept for errors.Is/As.
	Err error
}

func (e *Error) Error() string { return e.Message }

func (e *Error) Unwrap() error { return e.Err }

// New returns an error with the given code and message.
func New(code Code, msg string) *Error {
	return &Error{Code: code, Message: msg}
}

// Wrap returns an error with the given code and message that keeps err as its
// cause. The cause is not part of the message: it may hold details the caller
// must not see.
func Wrap(code Code, msg string, err error) *Error {
	return &Error{Code: code, Message: msg, Err: err}
}

// As returns the *Error in err's chain, if there is one.
func As(err error) (*Error, bool) {
	return errors.AsType[*Error](err)
}

// CodeOf returns the code of the *Error in err's chain, or Internal when there
// is none.
func CodeOf(err error) Code {
	if e, ok := As(err); ok {
		return e.Code
	}
	return Internal
}
