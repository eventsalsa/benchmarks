package subscribers

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	finespubv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	"github.com/example/library-loans/services/backend/internal/shared/dlqhook"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

// NewFineAssessedHandler handles fines.integration.fine_assessed.v1 via UnpaidFinesSuspensionPolicy.
func NewFineAssessedHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb finespubv1.FineAssessed
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal FineAssessed: %w", err))
		}
		assessedAt := protohelp.TimeFromProto(pb.GetAssessedAt())
		if pb.GetFineId() == "" || pb.GetLoanId() == "" || pb.GetPatronId() == "" || assessedAt.IsZero() || pb.GetAmountCents() <= 0 || pb.GetTotalUnpaidCents() < 0 || pb.GetCurrency() != "USD" {
			return dlqhook.Permanent(fmt.Errorf("invalid FineAssessed payload"))
		}
		cmd := domain.UnpaidFinesSuspensionPolicy(domain.FineAssessedNotice{
			PatronID:         pb.GetPatronId(),
			TotalUnpaidCents: pb.GetTotalUnpaidCents(),
			AssessedAt:       assessedAt,
		})
		if cmd == nil {
			return nil
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     env.TraceID,
			CausationID: env.EventID,
		})
		return cmdBus.Dispatch(ctx, *cmd)
	}
}
