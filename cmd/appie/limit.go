package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
)

// limitFlag is the value of -n/--limit.
type limitFlag int

// UnmarshalFlag implements flags.Unmarshaler.
func (l *limitFlag) UnmarshalFlag(value string) error {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return errors.New("must be at least 1")
	}
	*l = limitFlag(n)
	return nil
}

// limitTo returns the first limit items, and a function that says on stderr that
// results were cut off. Request one item more than the limit to know if there are.
func limitTo[T any](stderr io.Writer, items []T, limit limitFlag) ([]T, func()) {
	if len(items) <= int(limit) {
		return items, func() {}
	}
	return items[:limit], func() {
		fmt.Fprintf(stderr, "Only the first %d are shown, use --limit for more.\n", limit) //nolint:errcheck
	}
}
