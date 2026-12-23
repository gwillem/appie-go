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

// statusError adds the kind of failure to an API error without changing its text.
type statusError struct {
	error
	kind error
}

func (e *statusError) Unwrap() []error { return []error{e.error, e.kind} }

// withStatus marks err with the error kind of an HTTP status, if it has one.
func withStatus(status int, err error) error {
	switch status {
	case http.StatusUnauthorized:
		return &statusError{err, ErrNotAuthenticated}
	case http.StatusNotFound:
		return &statusError{err, ErrNotFound}
	}
	return err
}
