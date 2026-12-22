package reactors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/messaging"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/events"
)

// LoanReturnedLateOutbox publishes the encrypted late-return integration contract.
type LoanReturnedLateOutbox struct {
	writer persistence.OutboxWriter
	crypto *persistence.OutboxCrypto
}

// NewLoanReturnedLateOutbox creates the LoanReturnedLate outbox reactor.
func NewLoanReturnedLateOutbox(writer persistence.OutboxWriter, crypto *persistence.OutboxCrypto) *LoanReturnedLateOutbox {
	return &LoanReturnedLateOutbox{writer: writer, crypto: crypto}
}

// ApplyCopyEvent encodes, encrypts for the patron entity, and enqueues LoanReturnedLate.
func (r *LoanReturnedLateOutbox) ApplyCopyEvent(ctx context.Context, tx pgx.Tx, eventID string, event domain.CopyEvent) error {
	ev, ok := event.(v1.LoanReturnedLate)
	if !ok {
		return nil
	}
	returnedAt := timestamppb.New(ev.ReturnedAt.UTC())
	dueAt := timestamppb.New(ev.DueAt.UTC())
	if !returnedAt.IsValid() || !dueAt.IsValid() {
		return fmt.Errorf("invalid loan returned late timestamps for copy %s", ev.CopyID)
	}
	payload, err := proto.Marshal(&events.LoanReturnedLate{
		CopyId:      ev.CopyID,
		PatronId:    ev.PatronID,
		CheckoutRef: ev.CheckoutRef,
		ReturnRef:   ev.ReturnRef,
		ReturnedAt:  returnedAt,
		DueAt:       dueAt,
		DaysLate:    ev.DaysLate,
		FeeCents:    ev.FeeCents,
	})
	if err != nil {
		return fmt.Errorf("marshal loan returned late contract: %w", err)
	}
	aad, err := messaging.BuildAAD(eventID, events.LoanReturnedLateV1, boundedContext)
	if err != nil {
		return fmt.Errorf("build loan returned late aad: %w", err)
	}
	ciphertext, keyVersion, err := r.crypto.EncryptEntity(
		ctx,
		tx,
		persistence.EntityScopePatron,
		ev.PatronID,
		payload,
		aad,
	)
	if err != nil {
		return fmt.Errorf("encrypt loan returned late payload: %w", err)
	}
	meta, err := stampContractEnvelope(
		ctx,
		events.LoanReturnedLateV1,
		eventID,
		messaging.EncryptionEntity,
		messaging.EncryptionHeader{
			Version:    "1",
			Scope:      persistence.EntityScopePatron,
			ScopeID:    ev.PatronID,
			KeyVersion: keyVersion,
		},
	)
	if err != nil {
		return fmt.Errorf("stamp loan returned late metadata: %w", err)
	}
	return r.writer.Write(ctx, tx, persistence.OutboxMessage{
		Topic:    events.LoanReturnedLateV1,
		UUID:     eventID,
		Payload:  ciphertext,
		Metadata: meta,
	})
}
