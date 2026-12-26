package subscribers

import (
	"fmt"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/query"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	fineseventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/events/v1"
	finesqueriesv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
)

func HandleLateFeeAssessed(cmdBus *command.Bus, qryBus *query.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		var ev fineseventsv1.LateFeeAssessed
		if err := proto.Unmarshal(msg.Payload, &ev); err != nil {
			return fmt.Errorf("unmarshal LateFeeAssessed: %w", err)
		}
		if ev.GetPatronId() == "" {
			return fmt.Errorf("LateFeeAssessed missing patron_id")
		}
		finesList, err := query.Execute[*finesqueriesv1.FineList](msg.Context(), qryBus, &finesqueriesv1.ListPatronFines{
			PatronId: ev.GetPatronId(),
		})
		if err != nil {
			return fmt.Errorf("list patron fines: %w", err)
		}
		var totalUnpaid int64
		for _, f := range finesList.GetFines() {
			if f.GetStatus() == "outstanding" {
				totalUnpaid += f.GetAmountCents()
			}
		}
		cmd, shouldSuspend := domain.FineSuspensionPolicy(domain.LateFeeAssessedNotice{
			PatronID:         ev.GetPatronId(),
			TotalUnpaidCents: totalUnpaid,
		})
		if !shouldSuspend {
			return nil
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		return cmdBus.Dispatch(ctx, cmd)
	}
}
