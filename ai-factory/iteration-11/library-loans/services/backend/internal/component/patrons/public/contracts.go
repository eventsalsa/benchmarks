package public

import "time"

const (
	TopicPatronRegistered  = "patrons.integration.patron_registered.v1"
	TopicPatronSuspended   = "patrons.integration.patron_suspended.v1"
	TopicPatronReactivated = "patrons.integration.patron_reactivated.v1"
	TopicPatronErased      = "patrons.integration.patron_erased.v1"
)

type RegisterPatron struct {
	PatronID string
	FullName string
	Email    string
	Phone    string
	Address  string
}

type UpdatePatronContact struct {
	PatronID string
	Email    string
	Phone    string
	Address  string
}

type SuspendPatron struct {
	PatronID string
	Reason   string
}

type ReactivatePatron struct {
	PatronID string
}

type ErasePatron struct {
	PatronID string
}

type GetPatron struct {
	PatronID string
}

type ListPatrons struct{}

type PatronView struct {
	PatronID         string     `json:"patron_id"`
	FullName         string     `json:"full_name"`
	Status           string     `json:"status"`
	Email            string     `json:"email"`
	Phone            string     `json:"phone"`
	Address          string     `json:"address"`
	SuspensionReason string     `json:"suspension_reason,omitempty"`
	RegisteredAt     time.Time  `json:"registered_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	ErasedAt         *time.Time `json:"erased_at,omitempty"`
}

// PatronStatusContract is the PII-free integration contract published to NATS JetStream.
type PatronStatusContract struct {
	PatronID   string    `json:"patron_id"`
	Status     string    `json:"status"`
	OccurredAt time.Time `json:"occurred_at"`
}
