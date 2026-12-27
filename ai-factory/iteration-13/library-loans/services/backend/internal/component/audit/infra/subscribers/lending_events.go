// Package subscribers implements audit inbound ACL handlers for lending integration events.
package subscribers

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	lendingpub "github.com/example/library-loans/services/backend/internal/component/lending/public"
	lendingevents "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

// LendingEventsHandler translates lending.integration.loan_returned.v1 into RecordLoanReturnAudit.
type LendingEventsHandler struct {
	Bus *command.Bus
}

// HandleLoanReturned records an immutable audit entry unconditionally on every return.
func (h LendingEventsHandler) HandleLoanReturned(msg *message.Message) error {
	env, err := cqrsmsg.ParseFromMap(msg.Metadata)
	if err != nil {
		return msgkit.Permanent(fmt.Errorf("audit invalid loan_returned envelope: %w", err))
	}
	if env.Type != lendingpub.TopicLoanReturnedV1 {
		return msgkit.Permanent(fmt.Errorf("audit unexpected type %q on loan_returned", env.Type))
	}
	var pb lendingevents.LoanReturned
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("audit unmarshal loan_returned: %w", err))
	}
	if pb.GetLoanId() == "" || pb.GetPatronId() == "" || pb.GetCopyId() == "" {
		return msgkit.Permanent(fmt.Errorf("audit loan_returned missing identifiers"))
	}
	if pb.GetReturnedAt() == nil || pb.GetDueAt() == nil {
		return msgkit.Permanent(fmt.Errorf("audit loan_returned missing timestamps"))
	}
	auditID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("audit:"+pb.GetLoanId())).String()
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	return h.Bus.Dispatch(ctx, domain.RecordLoanReturnAudit{
		AuditID:     auditID,
		LoanID:      pb.GetLoanId(),
		PatronID:    pb.GetPatronId(),
		CopyID:      pb.GetCopyId(),
		Condition:   pb.GetCondition(),
		OverdueDays: pb.GetOverdueDays(),
		ReturnedAt:  pb.GetReturnedAt().AsTime().UTC(),
		DueAt:       pb.GetDueAt().AsTime().UTC(),
		RecordedAt:  time.Now().UTC(),
	})
}
