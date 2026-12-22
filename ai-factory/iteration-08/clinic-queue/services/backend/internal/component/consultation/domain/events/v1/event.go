// Package v1 contains the immutable version 1 domain events of the consultation bounded context.
package v1

// Event is the sealed union of consultation domain events persisted to the event store.
type Event interface {
	isConsultationEvent()
}
