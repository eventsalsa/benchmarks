package v1

// Event is the sealed union of consultation domain events persisted on aggregate streams.
type Event interface {
	eventName() string
}
