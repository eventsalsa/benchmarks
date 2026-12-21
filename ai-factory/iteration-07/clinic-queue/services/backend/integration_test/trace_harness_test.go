//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/bootstrap"
	consultationpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
	receptionpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

func traceOptions(rec *choreo.Recorder) []bootstrap.Option {
	return []bootstrap.Option{
		bootstrap.WithCommandMiddlewares(conditionalCommandMiddleware(rec)),
		bootstrap.WithEventStoreDecorator(func(bc string, inner store.EventStore) store.EventStore {
			reader, ok := inner.(store.StreamReader)
			if !ok {
				panic("integration_test: event store for " + bc + " does not implement store.StreamReader")
			}
			return &conditionalEventStore{
				raw:        inner,
				reader:     reader,
				traced:     trace.WrapEventStore(rec, bc, inner),
				occBarrier: occBarrier,
			}
		}),
		bootstrap.WithProjectionDecorator(func(bc string, inner cqrspostgres.Projection) cqrspostgres.Projection {
			return &conditionalProjection{
				raw:    inner,
				traced: trace.WrapInlineProjection(rec, bc, projectionName(inner), inner),
			}
		}),
		bootstrap.WithReactorDecorator(func(bc string, inner consumer.Reactor) consumer.Reactor {
			return trace.WrapReactor(rec, bc, inner, trace.WithReactorAsRelay())
		}),
		bootstrap.WithPublisherDecorator(func(inner message.Publisher) message.Publisher {
			rawBrokerPublisher = inner
			return &tracingPublisher{inner: inner, rec: rec}
		}),
		bootstrap.WithSubscriberDecorator(func(inner message.Subscriber) message.Subscriber {
			subscribeDeadLetter(inner)
			return &tracingSubscriber{inner: inner, rec: rec}
		}),
	}
}

func conditionalCommandMiddleware(rec *choreo.Recorder) command.Middleware {
	traced := trace.RoutedCommandMiddleware(
		rec,
		resolveCommandBC,
		trace.WithActorExtractor(actorFromContext),
		trace.WithRejectionClassifier(command.IsRejected),
	)
	return func(next command.UntypedFunc) command.UntypedFunc {
		tracedNext := traced(next)
		return func(ctx context.Context, cmd any) error {
			if choreo.FlowKeyFromContext(ctx) == "" {
				return next(ctx, cmd)
			}
			return tracedNext(ctx, cmd)
		}
	}
}

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case *receptionpb.RegisterPatient,
		*receptionpb.UpdatePatientContact,
		*receptionpb.ErasePatient,
		*receptionpb.CheckInPatient,
		*receptionpb.CallNextPatient,
		*receptionpb.CancelQueueEntry,
		*receptionpb.MarkNoShow:
		return "reception"
	case *consultationpb.OpenConsultation,
		*consultationpb.StartConsultation,
		*consultationpb.RecordClinicalNote,
		*consultationpb.CompleteConsultation,
		*consultationpb.RedactPatientConsultation,
		*consultationpb.ScheduleFollowUp,
		*consultationpb.CancelFollowUp:
		return "consultation"
	default:
		return ""
	}
}

func actorFromContext(ctx context.Context) string {
	principal, ok := rest.PrincipalFromContext(ctx)
	if !ok {
		return ""
	}
	switch principal.Role {
	case rest.RoleReceptionist:
		return "Receptionist"
	case rest.RolePrivacyOfficer:
		return "PrivacyOfficer"
	case rest.RoleClinician:
		return "Clinician"
	default:
		return ""
	}
}

type conditionalEventStore struct {
	raw        store.EventStore
	reader     store.StreamReader
	traced     store.EventStore
	occBarrier *appendBarrier
}

func (s *conditionalEventStore) Append(
	ctx context.Context,
	tx pgx.Tx,
	expectedVersion store.ExpectedVersion,
	events []store.Event,
) (store.AppendResult, error) {
	if s.occBarrier != nil && len(events) > 0 &&
		strings.HasPrefix(events[0].StreamID, occIDPrefix) &&
		events[0].EventType == "PatientContactUpdated" {
		if err := s.occBarrier.wait(ctx, events[0].StreamID); err != nil {
			return store.AppendResult{}, err
		}
	}
	if choreo.FlowKeyFromContext(ctx) == "" {
		return s.raw.Append(ctx, tx, expectedVersion, events)
	}
	return s.traced.Append(ctx, tx, expectedVersion, events)
}

func (s *conditionalEventStore) ReadStream(
	ctx context.Context,
	tx pgx.Tx,
	streamType string,
	streamID string,
	fromVersion, toVersion *int64,
) (store.Stream, error) {
	return s.reader.ReadStream(ctx, tx, streamType, streamID, fromVersion, toVersion)
}

type conditionalProjection struct {
	raw    cqrspostgres.Projection
	traced cqrspostgres.Projection
}

func projectionName(inner cqrspostgres.Projection) string {
	if named, ok := inner.(interface{ Name() string }); ok {
		return named.Name()
	}
	return ""
}

func (p *conditionalProjection) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	if choreo.FlowKeyFromContext(ctx) == "" {
		return p.raw.Handle(ctx, tx, event)
	}
	return p.traced.Handle(ctx, tx, event)
}

type tracingPublisher struct {
	inner message.Publisher
	rec   *choreo.Recorder
}

func (p *tracingPublisher) Publish(topic string, messages ...*message.Message) error {
	contractID, eventName, ok := contractMeta(topic)
	if !ok {
		return p.inner.Publish(topic, messages...)
	}
	wrapped := make([]*message.Message, len(messages))
	for i, msg := range messages {
		wrapped[i] = p.wrapMessage(msg, contractID, eventName)
	}
	return p.inner.Publish(topic, wrapped...)
}

func (p *tracingPublisher) Close() error { return p.inner.Close() }

func (p *tracingPublisher) wrapMessage(msg *message.Message, contractID, eventName string) *message.Message {
	state, ok := choreo.TraceStateFromContext(msg.Context())
	if !ok || state.FlowKey == "" || state.CurrentStepID == "" {
		return msg
	}
	outboundName := eventName + " Outbound ACL"
	outCtx, outID := p.rec.BoundedContext("reception").RecordStepCtx(msg.Context(), &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Name:         outboundName,
		Contract:     contractID,
		Mapping:      fmt.Sprintf("domain.%s -> %s", eventName, contractID),
		Outcome:      choreo.OutcomeSucceeded,
	})
	integrationCtx, integrationID := p.rec.BoundedContext("reception").RecordStepCtx(outCtx, &choreo.Step{
		ParentID:     outID,
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryIntegrationEvent,
		Name:         eventName + " v1",
		Contract:     contractID,
		Mapping:      "Published integration contract",
		Outcome:      choreo.OutcomeSucceeded,
	})
	integrationState, _ := choreo.TraceStateFromContext(integrationCtx)
	copied := msg.Copy()
	copied.SetContext(integrationCtx)
	copied.Metadata.Set(metaFlowKey, integrationState.FlowKey)
	copied.Metadata.Set(metaTraceID, integrationState.TraceID)
	copied.Metadata.Set(metaTraceParent, integrationID)
	return copied
}

type tracingSubscriber struct {
	inner message.Subscriber
	rec   *choreo.Recorder
}

func (s *tracingSubscriber) Subscribe(ctx context.Context, topic string) (<-chan *message.Message, error) {
	input, err := s.inner.Subscribe(ctx, topic)
	if err != nil {
		return nil, err
	}
	contractID, eventName, ok := contractMeta(topic)
	if !ok {
		return input, nil
	}
	output := make(chan *message.Message)
	go func() {
		defer close(output)
		for msg := range input {
			wrapped := s.wrapMessage(msg, contractID, eventName)
			if wrapped != msg {
				// GoChannel blocks Publish until the subscriber acks the original message;
				// the router only sees the copy, so forward its ack/nack back.
				go func(original, copy *message.Message) {
					select {
					case <-copy.Acked():
						original.Ack()
					case <-copy.Nacked():
						original.Nack()
					}
				}(msg, wrapped)
			}
			output <- wrapped
		}
	}()
	return output, nil
}

func (s *tracingSubscriber) Close() error { return s.inner.Close() }

func (s *tracingSubscriber) wrapMessage(msg *message.Message, contractID, eventName string) *message.Message {
	base := msg.Context()
	if base == nil {
		base = context.Background()
	}
	state, ok := messageTraceState(msg, base)
	if !ok || state.FlowKey == "" || state.CurrentStepID == "" {
		return msg
	}
	ctx := choreo.WithTraceState(base, state)
	inboundCtx, inboundID := s.rec.BoundedContext("consultation").RecordStepCtx(ctx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryInboundACL,
		Name:         eventName + " Inbound ACL",
		Contract:     contractID,
		Outcome:      choreo.OutcomeSucceeded,
	})
	policyCtx, _ := s.rec.BoundedContext("consultation").RecordStepCtx(inboundCtx, &choreo.Step{
		ParentID: inboundID,
		Kind:     choreo.KindPolicy,
		Name:     eventName + "Policy",
		Outcome:  choreo.OutcomeSucceeded,
	})
	copied := msg.Copy()
	copied.SetContext(policyCtx)
	return copied
}

func messageTraceState(msg *message.Message, base context.Context) (choreo.TraceState, bool) {
	if state, ok := choreo.TraceStateFromContext(base); ok && state.FlowKey != "" && state.CurrentStepID != "" {
		return state, true
	}
	flowKey := strings.TrimSpace(msg.Metadata.Get(metaFlowKey))
	parentID := strings.TrimSpace(msg.Metadata.Get(metaTraceParent))
	if flowKey == "" || parentID == "" {
		return choreo.TraceState{}, false
	}
	return choreo.TraceState{
		TraceID:       strings.TrimSpace(msg.Metadata.Get(metaTraceID)),
		CurrentStepID: parentID,
		FlowKey:       flowKey,
	}, true
}

func contractMeta(topic string) (contractID, eventName string, ok bool) {
	switch topic {
	case receptionpb.ContractPatientCalled:
		return receptionpb.ContractPatientCalled, "PatientCalled", true
	case receptionpb.ContractPatientErased:
		return receptionpb.ContractPatientErased, "PatientErased", true
	default:
		return "", "", false
	}
}
