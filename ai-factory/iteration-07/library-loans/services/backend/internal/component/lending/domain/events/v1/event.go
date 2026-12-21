// Package v1 defines versioned lending domain events.
package v1

// Event is the sealed domain event contract consumed by the lending Deciders.
type Event interface {
	EventName() string
}
