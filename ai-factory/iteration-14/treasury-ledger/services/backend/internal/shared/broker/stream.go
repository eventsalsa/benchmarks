package broker

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nats-io/nats.go"
)

// StreamName is the JetStream stream owning all treasury-ledger integration subjects.
const StreamName = "TREASURY_EVENTS"

// DefaultSubjects returns the canonical integration subjects covered by TREASURY_EVENTS.
func DefaultSubjects() []string {
	return []string{
		"transfers.integration.transfer_settled.v1",
		"transfers.integration.customer_notified.v1",
		"transfers.integration.transfer_reversed.v1",
		"transfers.integration.customer_reversal_notified.v1",
		"ledger.integration.journal_entry_posted.v1",
		"ledger.integration.journal_entry_posted.v2",
	}
}

// EnsureStream connects to NATS and idempotently ensures TREASURY_EVENTS exists.
func EnsureStream(natsURL string, subjects []string) error {
	nc, err := nats.Connect(natsURL, nats.Timeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("connect nats for stream setup: %w", err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		return fmt.Errorf("jetstream context: %w", err)
	}

	cfg := &nats.StreamConfig{
		Name:      StreamName,
		Subjects:  subjects,
		Storage:   nats.FileStorage,
		Retention: nats.LimitsPolicy,
		MaxAge:    7 * 24 * time.Hour,
	}

	info, err := js.StreamInfo(StreamName)
	if err != nil {
		if errors.Is(err, nats.ErrStreamNotFound) {
			if _, addErr := js.AddStream(cfg); addErr != nil {
				return fmt.Errorf("create jetstream stream %s: %w", StreamName, addErr)
			}
			return nil
		}
		return fmt.Errorf("inspect jetstream stream %s: %w", StreamName, err)
	}

	// Update stream if subjects drifted (idempotent).
	if !slices.Equal(info.Config.Subjects, subjects) {
		if _, updErr := js.UpdateStream(cfg); updErr != nil {
			return fmt.Errorf("update jetstream stream %s: %w", StreamName, updErr)
		}
	}
	return nil
}
