package v1

// Event is the sealed union of reception domain events persisted on aggregate streams.
type Event interface {
	eventName() string
}
