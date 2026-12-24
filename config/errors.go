package config

import "errors"

var (
	// ErrTripNotFound indicates that no trip has the requested alias.
	ErrTripNotFound = errors.New("trip not found")
	// ErrDuplicateTrip indicates that a trip with the same alias already exists.
	ErrDuplicateTrip = errors.New("trip alias already exists")
	// ErrTripAliasRequired indicates that a trip was created without an alias.
	ErrTripAliasRequired = errors.New("trip alias is required")
)
