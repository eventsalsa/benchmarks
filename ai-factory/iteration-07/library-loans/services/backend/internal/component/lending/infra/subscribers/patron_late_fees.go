package subscribers

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	messaging "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	projections "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/projections"
	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
)

// PatronLateFeesProjector consumes LateFeeAssessed internal events and
// idempotently updates the patron_late_fees read model.
type PatronLateFeesProjector struct {
	pool *pgxpool.Pool
}

// NewPatronLateFeesProjector constructs the async projection subscriber.
func NewPatronLateFeesProjector(pool *pgxpool.Pool) *PatronLateFeesProjector {
	return &PatronLateFeesProjector{pool: pool}
}

// Handle processes one LateFeeAssessed internal event.
func (p *PatronLateFeesProjector) Handle(msg *message.Message) error {
	var event publiceventsv1.LateFeeAssessedEvent
	if err := proto.Unmarshal(msg.Payload, &event); err != nil {
		return fmt.Errorf("%w: decode late fee assessed event: %v", messaging.ErrPermanentMessage, err)
	}
	ctx := msg.Context()
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		return projections.UpsertPatronLateFeeAssessment(ctx, tx, &event)
	})
}
