package reactors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs/messaging"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/events"
)

// CopyRegisteredOutbox publishes the plaintext copy registration integration contract.
type CopyRegisteredOutbox struct {
	writer persistence.OutboxWriter
}

// NewCopyRegisteredOutbox creates the CopyRegistered outbox reactor.
func NewCopyRegisteredOutbox(writer persistence.OutboxWriter) *CopyRegisteredOutbox {
	return &CopyRegisteredOutbox{writer: writer}
}

// ApplyCopyEvent encodes and enqueues CopyRegistered without encryption.
func (r *CopyRegisteredOutbox) ApplyCopyEvent(ctx context.Context, tx pgx.Tx, eventID string, event domain.CopyEvent) error {
	ev, ok := event.(v1.CopyRegistered)
	if !ok {
		return nil
	}
	payload, err := proto.Marshal(&events.CopyRegistered{
		CopyId:            ev.CopyID,
		Isbn:              ev.ISBN,
		Title:             ev.Title,
		DailyLateFeeCents: ev.DailyLateFeeCents,
		MaxLoanDays:       ev.MaxLoanDays,
	})
	if err != nil {
		return fmt.Errorf("marshal copy registered contract: %w", err)
	}
	meta, err := stampContractEnvelope(ctx, events.CopyRegisteredV1, eventID, messaging.EncryptionNone, messaging.EncryptionHeader{})
	if err != nil {
		return fmt.Errorf("stamp copy registered metadata: %w", err)
	}
	return r.writer.Write(ctx, tx, persistence.OutboxMessage{
		Topic:    events.CopyRegisteredV1,
		UUID:     eventID,
		Payload:  payload,
		Metadata: meta,
	})
}
