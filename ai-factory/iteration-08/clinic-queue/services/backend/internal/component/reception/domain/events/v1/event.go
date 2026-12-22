// Package v1 contains the immutable version 1 domain events of the reception bounded context.
package v1

// Event is the sealed union of reception domain events persisted to the event store.
type Event interface {
	isReceptionEvent()
}
