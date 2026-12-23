package appie

import (
	"errors"
	"net/http"
)

var (
	// ErrNotFound is wrapped by errors for something that AH does not know.
	ErrNotFound = errors.New("not found")
	// ErrNotAuthenticated is wrapped by errors for a missing or rejected login.
	ErrNotAuthenticated = errors.New("not authenticated")
)

// statusError is an error response with its HTTP status.
type statusError struct {
	error
	status int
}

func (e *statusError) Unwrap() error { return e.error }

// Is matches ErrNotAuthenticated. A 404 is not ErrNotFound here, because AH also
// returns it for endpoints that it has removed. See isStatus.
func (e *statusError) Is(target error) bool {
	return target == ErrNotAuthenticated && e.status == http.StatusUnauthorized
}

// isStatus reports whether err is an error response with the HTTP status.
func isStatus(err error, status int) bool {
	e, ok := errors.AsType[*statusError](err)
	return ok && e.status == status
}
