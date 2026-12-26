package subscribers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

type LateFeeEventHandlers struct {
	pool *pgxpool.Pool
	bus  *command.Bus
}

func NewLateFeeEventHandlers(pool *pgxpool.Pool, bus *command.Bus) *LateFeeEventHandlers {
	return &LateFeeEventHandlers{pool: pool, bus: bus}
}

// HandleLateFeeAssessed reacts to LateFeeAssessed by counting all assessed late
// fees for the patron since registration or the most recent suspension lift
// (regardless of payment status), invoking PatronStandingPolicy, and
// dispatching SuspendPatron when the threshold (>= 2) is reached.
func (h *LateFeeEventHandlers) HandleLateFeeAssessed(msg *message.Message) error {
	var ev eventsv1.LateFeeAssessed
	if err := json.Unmarshal(msg.Payload, &ev); err != nil {
		return failure.Permanent(fmt.Errorf("decode LateFeeAssessed: %w", err))
	}
	if strings.TrimSpace(ev.LateFeeID) == "" ||
		strings.TrimSpace(ev.LoanID) == "" ||
		strings.TrimSpace(ev.PatronID) == "" ||
		ev.OverdueDays <= 0 ||
		ev.AmountCents <= 0 ||
		ev.AssessedAt.IsZero() {
		return failure.Permanent(fmt.Errorf("malformed LateFeeAssessed event: missing or invalid required fields"))
	}

	ctx := restoreCausation(msg)
	count, err := h.countLateFeesSinceLift(ctx, ev.PatronID)
	if err != nil {
		return err
	}
	for _, cmd := range domain.PatronStandingPolicy(ev, count) {
		if err := h.bus.Dispatch(ctx, cmd); err != nil {
			if command.IsRejected(err) {
				log.Printf("policy PatronStandingPolicy rejected %T: %v", cmd, err)
				continue
			}
			return err
		}
	}
	return nil
}

func (h *LateFeeEventHandlers) countLateFeesSinceLift(ctx context.Context, patronID string) (int64, error) {
	var count int64
	err := h.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM late_fees lf
		JOIN patrons p ON p.patron_id = lf.patron_id
		WHERE lf.patron_id = $1
		  AND lf.assessed_seq > p.suspension_lifted_after_seq`,
		patronID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count late fees for patron %s: %w", patronID, err)
	}
	return count, nil
}
