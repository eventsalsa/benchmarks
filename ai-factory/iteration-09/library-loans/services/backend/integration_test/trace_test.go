//go:build integration

package integration_test

import (
	"context"
	"encoding/json"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	lendingcqrs "example.com/library-lending/backend/internal/component/lending/infra/cqrs"
	"example.com/library-lending/backend/internal/component/lending/infra/messaging"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	"example.com/library-lending/backend/internal/component/lending/infra/reactors"
	publicevents "example.com/library-lending/backend/internal/component/lending/public/events"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
)

const (
	loanReturnedContract  = "lending.integration.loan_returned.v1"
	lateFeeContract       = "lending.integration.late_fee_assessed.v1"
	loanReturnedACL       = "LoanReturned Outbound ACL"
	lateFeeACL            = "LateFeeAssessed Outbound ACL"
	loanReturnedEventName = "LoanReturned"
	lateFeeEventName      = "LateFeeAssessed"
)

func traceCommandMiddleware(rec *choreo.Recorder) command.Middleware {
	inner := trace.CommandMiddleware(
		rec,
		reactors.BC,
		trace.WithActorExtractor(func(context.Context) string { return "Librarian" }),
		trace.WithRejectionClassifier(func(err error) bool {
			return command.IsRejected(lendingcqrs.ClassifyCommandError(err))
		}),
	)
	return func(next command.UntypedFunc) command.UntypedFunc {
		traced := inner(next)
		return func(ctx context.Context, cmd any) error {
			if choreo.FlowKeyFromContext(ctx) == "" {
				if _, ok := choreo.TraceStateFromContext(ctx); !ok {
					return next(ctx, cmd)
				}
			}
			return traced(ctx, cmd)
		}
	}
}

func traceOutboxDecorator(rec *choreo.Recorder) func(persistence.EventOutbox) persistence.EventOutbox {
	return func(inner persistence.EventOutbox) persistence.EventOutbox {
		return &tracingOutbox{inner: inner, rec: rec}
	}
}

type tracingOutbox struct {
	inner persistence.EventOutbox
	rec   *choreo.Recorder
}

func (o *tracingOutbox) EnqueueEvents(ctx context.Context, tx pgx.Tx, events []eventsv1.Event) error {
	if err := o.inner.EnqueueEvents(ctx, tx, events); err != nil {
		return err
	}
	if o.rec == nil {
		return nil
	}
	if _, ok := choreo.TraceStateFromContext(ctx); !ok {
		return nil
	}
	for _, event := range events {
		trace.RecordEventEmission(
			ctx,
			o.rec,
			reactors.BC,
			eventsv1.Name(event),
			map[string]any{},
			trace.WithEventStepID(messaging.EventID(event)),
		)
	}
	return nil
}

func tracePolicyWrapper(rec *choreo.Recorder) messaging.PolicyHandlerWrapper {
	return func(policyName string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
		return func(msg *message.Message) error {
			tracedCtx := trace.ForMessageMetadata(context.Background(), rec, msg.Metadata)
			state, ok := choreo.TraceStateFromContext(tracedCtx)
			if !ok || state.FlowKey == "" {
				return next(msg)
			}
			var whenMeta map[string]any
			switch policyName {
			case "LateFeePolicy":
				var ev struct {
					OverdueDays int64 `json:"overdue_days"`
				}
				if err := json.Unmarshal(msg.Payload, &ev); err == nil && ev.OverdueDays <= 0 {
					return next(msg)
				}
				whenMeta = map[string]any{"when": "loan is overdue"}
			case "CopyDispositionPolicy":
				var ev struct {
					Condition string `json:"condition"`
				}
				if err := json.Unmarshal(msg.Payload, &ev); err == nil {
					if ev.Condition == "damaged" {
						whenMeta = map[string]any{"when": "return condition is damaged"}
					} else {
						whenMeta = map[string]any{"when": "return condition is intact"}
					}
				}
			}
			step := &choreo.Step{
				Kind:     choreo.KindPolicy,
				Name:     policyName,
				Outcome:  choreo.OutcomeSucceeded,
				Metadata: whenMeta,
			}
			policyCtx, _ := rec.BoundedContext(reactors.BC).RecordStepCtx(tracedCtx, step)
			copied := msg.CopyWithContext()
			copied.SetContext(policyCtx)
			return next(copied)
		}
	}
}

func recordContractTrace(rec *choreo.Recorder, topic string, meta map[string]string) {
	if rec == nil {
		return
	}
	ctx := trace.ForMessageMetadata(context.Background(), rec, meta)
	state, ok := choreo.TraceStateFromContext(ctx)
	if !ok || state.FlowKey == "" {
		return
	}
	bc := rec.BoundedContext(reactors.BC)
	var aclName, eventName, contractID, mapping string
	switch topic {
	case publicevents.TopicLoanReturned:
		aclName = loanReturnedACL
		eventName = loanReturnedEventName
		contractID = loanReturnedContract
		mapping = "domain.LoanReturned -> " + loanReturnedContract
	case publicevents.TopicLateFeeAssessed:
		aclName = lateFeeACL
		eventName = lateFeeEventName
		contractID = lateFeeContract
		mapping = "domain.LateFeeAssessed -> " + lateFeeContract
	default:
		return
	}
	aclCtx, _ := bc.RecordStepCtx(ctx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         aclName,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Contract:     contractID,
		Mapping:      mapping,
		Outcome:      choreo.OutcomeSucceeded,
	})
	_, _ = bc.RecordStepCtx(aclCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         eventName + " v1",
		BoundaryRole: choreo.BoundaryIntegrationEvent,
		Contract:     contractID,
		Mapping:      "Published integration contract",
		Outcome:      choreo.OutcomeSucceeded,
	})
}
