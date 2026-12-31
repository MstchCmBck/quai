package config

import "errors"

var (
	// ErrProviderRequired indicates that a provider name was not supplied.
	ErrProviderRequired = errors.New("provider is required")
	// ErrTripNotFound indicates that no trip has the requested alias.
	ErrTripNotFound = errors.New("trip not found")
	// ErrDuplicateTrip indicates that a trip with the same alias already exists.
	ErrDuplicateTrip = errors.New("trip alias already exists")
	// ErrTripAliasRequired indicates that a trip was created without an alias.
	ErrTripAliasRequired = errors.New("trip alias is required")
)
