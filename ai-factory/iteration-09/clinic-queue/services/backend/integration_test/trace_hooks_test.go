//go:build integration

package integration_test

import (
	"context"
	"strings"
	"sync"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	"clinicqueue.dev/backend/internal/bootstrap"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

var (
	traceRecorder       = choreo.NewRecorder()
	contractTraceStates sync.Map
)

func bootstrapHooks() bootstrap.Hooks {
	return newTraceHooks(traceRecorder)
}

func newTraceHooks(rec *choreo.Recorder) bootstrap.Hooks {
	return bootstrap.Hooks{
		ReceptionCommandMiddleware:    newCommandTraceMiddleware(rec, "reception"),
		ConsultationCommandMiddleware: newCommandTraceMiddleware(rec, "consultation"),
		WrapReceptionEventStore: func(inner store.EventStore) store.EventStore {
			return newConditionalEventStore(rec, "reception", inner)
		},
		WrapConsultationEventStore: func(inner store.EventStore) store.EventStore {
			return newConditionalEventStore(rec, "consultation", inner)
		},
		DecorateReceptionProjection:    newProjectionDecorator(rec, "reception"),
		DecorateConsultationProjection: newProjectionDecorator(rec, "consultation"),
		WrapReactor: func(_ string, r consumer.Reactor) consumer.Reactor {
			return trace.WrapReactor(rec, "reception", r, trace.WithReactorAsRelay())
		},
		WrapPublisher: func(p message.Publisher) message.Publisher {
			return &tracePublisher{inner: p, rec: rec}
		},
		WrapSubscriberHandler: func(topic string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
			return wrapSubscriber(rec, topic, next)
		},
	}
}

type conditionalEventStore struct {
	inner  store.EventStore
	traced store.EventStore
}

func newConditionalEventStore(rec *choreo.Recorder, bc string, inner store.EventStore) store.EventStore {
	return &conditionalEventStore{
		inner:  inner,
		traced: trace.WrapEventStore(rec, bc, inner),
	}
}

func (s *conditionalEventStore) Append(ctx context.Context, tx pgx.Tx, expectedVersion store.ExpectedVersion, events []store.Event) (store.AppendResult, error) {
	if choreo.FlowKeyFromContext(ctx) == "" {
		return s.inner.Append(ctx, tx, expectedVersion, events)
	}
	return s.traced.Append(ctx, tx, expectedVersion, events)
}

func newCommandTraceMiddleware(rec *choreo.Recorder, bc string) command.Middleware {
	traced := trace.CommandMiddleware(rec, bc,
		trace.WithActorExtractor(shared.ActorFromContext),
		trace.WithExternalExtractor(shared.ExternalFromContext),
		trace.WithRejectionClassifier(command.IsRejected),
	)
	return func(next command.UntypedFunc) command.UntypedFunc {
		wrapped := traced(next)
		return func(ctx context.Context, cmd any) error {
			if choreo.FlowKeyFromContext(ctx) == "" {
				return next(ctx, cmd)
			}
			return wrapped(ctx, cmd)
		}
	}
}

func newProjectionDecorator(rec *choreo.Recorder, bc string) func(string, cqrspostgres.Projection) cqrspostgres.Projection {
	return func(readModel string, inner cqrspostgres.Projection) cqrspostgres.Projection {
		name := strings.TrimPrefix(readModel, bc+".")
		wrapped := trace.WrapInlineProjection(rec, bc, readModel, inner,
			trace.WithProjectionName(name),
			trace.WithReadModel(readModel),
		)
		events := tracedProjectionEvents[readModel]
		return cqrspostgres.Projection(projectionFunc(func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
			if choreo.FlowKeyFromContext(ctx) == "" || !events[pe.EventType] {
				return inner.Handle(ctx, tx, pe)
			}
			return wrapped.Handle(ctx, tx, pe)
		}))
	}
}

var tracedProjectionEvents = map[string]map[string]bool{
	"reception.patient_directory": {
		"PatientRegistered": true,
		"PatientErased":     true,
	},
	"reception.queue_board": {
		"PatientCheckedIn":       true,
		"PatientCalled":          true,
		"QueueEntryCancelled":    true,
		"QueueEntryMarkedNoShow": true,
	},
	"reception.kiosk_credentials": {
		"KioskCredentialIssued":  true,
		"KioskCredentialRotated": true,
	},
	"consultation.consultation_patient_directory": {
		"ConsultationPatientRegistered": true,
		"ConsultationPatientErased":     true,
	},
	"consultation.consultation_summaries": {
		"ConsultationRecorded":      true,
		"ConsultationPatientErased": true,
	},
	"consultation.follow_up_schedule": {
		"FollowUpScheduled":         true,
		"ConsultationPatientErased": true,
	},
}

type projectionFunc func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error

func (f projectionFunc) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	return f(ctx, tx, pe)
}

type tracePublisher struct {
	inner message.Publisher
	rec   *choreo.Recorder
}

func (p *tracePublisher) Publish(topic string, messages ...*message.Message) error {
	bc := p.rec.BoundedContext("reception")
	for _, msg := range messages {
		meta, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil || meta.Type == "" {
			continue
		}
		ctx := msg.Context()
		if state, ok := choreo.TraceStateFromContext(ctx); !ok || state.CurrentStepID == "" {
			if bound, ok := p.rec.LookupTraceState(meta.EventID); ok {
				ctx = choreo.WithTraceState(ctx, bound)
			} else if bound, ok := p.rec.LookupTraceState(msg.UUID); ok {
				ctx = choreo.WithTraceState(ctx, bound)
			}
		}
		if choreo.FlowKeyFromContext(ctx) == "" {
			continue
		}
		aclName := outboundACLName(meta.Type)
		aclCtx, _ := bc.RecordStepCtx(ctx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryOutboundACL,
			Name:         aclName,
			Mapping:      aclName,
			Contract:     meta.Type,
			Outcome:      choreo.OutcomeSucceeded,
		})
		eventCtx, _ := bc.RecordStepCtx(aclCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Name:         integrationEventName(meta.Type),
			Contract:     meta.Type,
			Outcome:      choreo.OutcomeSucceeded,
		})
		if state, ok := choreo.TraceStateFromContext(eventCtx); ok {
			p.rec.BindTraceState("contract:"+meta.EventID, state)
			p.rec.BindTraceState("contract:"+msg.UUID, state)
			contractTraceStates.Store(meta.EventID, state)
			contractTraceStates.Store(msg.UUID, state)
			msg.SetContext(eventCtx)
		}
	}
	return p.inner.Publish(topic, messages...)
}

func (p *tracePublisher) Close() error {
	return p.inner.Close()
}

func integrationEventName(contractType string) string {
	switch contractType {
	case events.PatientRegisteredType:
		return "PatientRegistered v1"
	case events.PatientErasedType:
		return "PatientErased v1"
	default:
		return contractType
	}
}

func outboundACLName(contractType string) string {
	switch contractType {
	case events.PatientRegisteredType:
		return "Patient Registered Outbound ACL"
	case events.PatientErasedType:
		return "Patient Erased Outbound ACL"
	default:
		return contractType
	}
}

func wrapSubscriber(rec *choreo.Recorder, topic string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
	aclName, policyName := inboundNames(topic)
	bc := rec.BoundedContext("consultation")
	return func(msg *message.Message) error {
		meta, _ := messaging.ParseFromMap(msg.Metadata)
		ctx := msg.Context()
		if value, ok := contractTraceStates.Load(meta.EventID); ok {
			ctx = choreo.WithTraceState(ctx, value.(choreo.TraceState))
		} else if value, ok := contractTraceStates.Load(msg.UUID); ok {
			ctx = choreo.WithTraceState(ctx, value.(choreo.TraceState))
		} else {
			ctx = trace.ForMessageMetadata(ctx, rec, msg.Metadata)
		}
		if choreo.FlowKeyFromContext(ctx) == "" {
			return next(msg)
		}
		var handlerErr error
		runErr := bc.RunInStep(ctx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryInboundACL,
			Name:         aclName,
			Mapping:      aclName,
			Contract:     meta.Type,
		}, func(aclCtx context.Context) error {
			return bc.RunInStep(aclCtx, &choreo.Step{
				Kind: choreo.KindPolicy,
				Name: policyName,
			}, func(policyCtx context.Context) error {
				msg.SetContext(policyCtx)
				handlerErr = next(msg)
				return handlerErr
			})
		})
		if handlerErr != nil {
			return handlerErr
		}
		return runErr
	}
}

func inboundNames(topic string) (string, string) {
	switch topic {
	case events.PatientRegisteredTopic:
		return "Patient Registered Inbound ACL", "SyncPatientProfile"
	case events.PatientErasedTopic:
		return "Patient Erased Inbound ACL", "ErasePatientProfile"
	default:
		return topic, ""
	}
}
