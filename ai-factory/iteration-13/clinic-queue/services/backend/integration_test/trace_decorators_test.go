//go:build integration

package integration_test

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"go.uber.org/fx"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	condomain "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	concommands "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	concommandsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v2"
	recdomain "github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	reccommands "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	reccommandsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v2"
	receventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

const (
	metaChoreoTraceID = "x_choreo_trace_id"
	metaChoreoStepID  = "x_choreo_step_id"
	metaChoreoFlowKey = "x_choreo_flow_key"
)

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case *reccommands.RegisterPatient,
		*reccommands.ErasePatient,
		*reccommands.CheckInPatient,
		*reccommandsv2.CheckInPatient,
		*reccommandsv2.EscalateQueueEntryPriority,
		*reccommands.CallNextPatient,
		*reccommands.CancelQueueEntry,
		*reccommands.RecordNoShow,
		*reccommands.IssueKioskCredential,
		*reccommands.VerifyKioskCredential,
		*reccommands.RevokeKioskCredential,
		recdomain.CompleteQueueEntry,
		recdomain.RevokeKioskCredential:
		return "reception"
	case *concommands.StartConsultation,
		*concommands.RecordConsultationNotes,
		*concommands.CompleteConsultation,
		*concommandsv2.CompleteConsultation,
		condomain.RecordPatientProfile,
		condomain.ErasePatientData,
		condomain.OpenConsultation,
		condomain.AbortConsultation:
		return "consultations"
	default:
		return ""
	}
}

func commandName(cmd any) string {
	switch cmd.(type) {
	case *reccommands.RegisterPatient:
		return "RegisterPatient"
	case *reccommands.ErasePatient:
		return "ErasePatient"
	case *reccommands.CheckInPatient, *reccommandsv2.CheckInPatient:
		return "CheckInPatient"
	case *reccommandsv2.EscalateQueueEntryPriority:
		return "EscalateQueueEntryPriority"
	case *reccommands.CallNextPatient:
		return "CallNextPatient"
	case *reccommands.CancelQueueEntry:
		return "CancelQueueEntry"
	case *reccommands.RecordNoShow:
		return "RecordNoShow"
	case *reccommands.IssueKioskCredential:
		return "IssueKioskCredential"
	case *reccommands.VerifyKioskCredential:
		return "VerifyKioskCredential"
	case *reccommands.RevokeKioskCredential:
		return "RevokeKioskCredential"
	case recdomain.CompleteQueueEntry:
		return "CompleteQueueEntry"
	case recdomain.RevokeKioskCredential:
		return "RevokeKioskCredential"
	case *concommands.StartConsultation:
		return "StartConsultation"
	case *concommands.RecordConsultationNotes:
		return "RecordConsultationNotes"
	case *concommands.CompleteConsultation, *concommandsv2.CompleteConsultation:
		return "CompleteConsultation"
	case condomain.RecordPatientProfile:
		return "RecordPatientProfile"
	case condomain.ErasePatientData:
		return "ErasePatientData"
	case condomain.OpenConsultation:
		return "OpenConsultation"
	case condomain.AbortConsultation:
		return "AbortConsultation"
	default:
		return fmt.Sprintf("%T", cmd)
	}
}

func wrapInlineProjectionNamed(rec *choreo.Recorder, bc, readModel, name string) any {
	switch name {
	case "patient_directory":
		return func(in struct {
			fx.In
			Inner cqrspostgres.Projection `name:"reception_proj_patient_directory"`
		}) (struct {
			fx.Out
			Proj cqrspostgres.Projection `name:"reception_proj_patient_directory"`
		}, error) {
			w, err := trace.WrapInlineProjection(rec, bc, readModel, in.Inner, trace.WithProjectionName(name))
			return struct {
				fx.Out
				Proj cqrspostgres.Projection `name:"reception_proj_patient_directory"`
			}{Proj: &flowScopedProjection{raw: in.Inner, traced: w}}, err
		}
	case "queue_board":
		return func(in struct {
			fx.In
			Inner cqrspostgres.Projection `name:"reception_proj_queue_board"`
		}) (struct {
			fx.Out
			Proj cqrspostgres.Projection `name:"reception_proj_queue_board"`
		}, error) {
			w, err := trace.WrapInlineProjection(rec, bc, readModel, in.Inner, trace.WithProjectionName(name))
			return struct {
				fx.Out
				Proj cqrspostgres.Projection `name:"reception_proj_queue_board"`
			}{Proj: &flowScopedProjection{raw: in.Inner, traced: w}}, err
		}
	case "kiosk_credentials":
		return func(in struct {
			fx.In
			Inner cqrspostgres.Projection `name:"reception_proj_kiosk_credentials"`
		}) (struct {
			fx.Out
			Proj cqrspostgres.Projection `name:"reception_proj_kiosk_credentials"`
		}, error) {
			w, err := trace.WrapInlineProjection(rec, bc, readModel, in.Inner, trace.WithProjectionName(name))
			return struct {
				fx.Out
				Proj cqrspostgres.Projection `name:"reception_proj_kiosk_credentials"`
			}{Proj: &flowScopedProjection{raw: in.Inner, traced: w}}, err
		}
	case "patient_profiles":
		return func(in struct {
			fx.In
			Inner cqrspostgres.Projection `name:"consultations_proj_patient_profiles"`
		}) (struct {
			fx.Out
			Proj cqrspostgres.Projection `name:"consultations_proj_patient_profiles"`
		}, error) {
			w, err := trace.WrapInlineProjection(rec, bc, readModel, in.Inner, trace.WithProjectionName(name))
			return struct {
				fx.Out
				Proj cqrspostgres.Projection `name:"consultations_proj_patient_profiles"`
			}{Proj: &flowScopedProjection{raw: in.Inner, traced: w}}, err
		}
	default:
		return func(in struct {
			fx.In
			Inner cqrspostgres.Projection `name:"consultations_proj_consultation_summaries"`
		}) (struct {
			fx.Out
			Proj cqrspostgres.Projection `name:"consultations_proj_consultation_summaries"`
		}, error) {
			w, err := trace.WrapInlineProjection(rec, bc, readModel, in.Inner, trace.WithProjectionName(name))
			return struct {
				fx.Out
				Proj cqrspostgres.Projection `name:"consultations_proj_consultation_summaries"`
			}{Proj: &flowScopedProjection{raw: in.Inner, traced: w}}, err
		}
	}
}

type tracedPublisher struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func newTracedPublisher(rec *choreo.Recorder, inner message.Publisher) message.Publisher {
	return &tracedPublisher{rec: rec, inner: inner}
}

func (p *tracedPublisher) Publish(topic string, msgs ...*message.Message) error {
	bc, acl, ok := outboundACLForTopic(topic)
	if !ok {
		return p.inner.Publish(topic, msgs...)
	}
	for _, msg := range msgs {
		if st, has := choreo.TraceStateFromContext(msg.Context()); !has || st.FlowKey == "" {
			if err := p.inner.Publish(topic, msg); err != nil {
				return err
			}
			continue
		}
		err := trace.RunOutboundContract(msg.Context(), p.rec, bc, topic, acl, func(ieCtx context.Context) error {
			// Carry choreo TraceState in separate test-only headers so canonical production
			// eventsalsa_event_id headers and AAD remain completely unmodified.
			if st, has := choreo.TraceStateFromContext(ieCtx); has {
				msg.Metadata.Set(metaChoreoTraceID, st.TraceID)
				msg.Metadata.Set(metaChoreoStepID, st.CurrentStepID)
				if st.FlowKey != "" {
					msg.Metadata.Set(metaChoreoFlowKey, st.FlowKey)
				}
			}
			msg.SetContext(ieCtx)
			return p.inner.Publish(topic, msg)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *tracedPublisher) Close() error { return p.inner.Close() }

func outboundACLForTopic(topic string) (bc, acl string, ok bool) {
	switch topic {
	case recpublic.TopicPatientRegistered:
		return "reception", "PatientRegistered Outbound ACL", true
	case recpublic.TopicPatientErased:
		return "reception", "PatientErased Outbound ACL", true
	case recpublic.TopicQueueEntryCalled, recpublic.TopicQueueEntryCalledV2:
		return "reception", "QueueEntryCalled Outbound ACL", true
	case recpublic.TopicQueueEntryClosed:
		return "reception", "QueueEntryClosed Outbound ACL", true
	case conpublic.TopicConsultationCompleted, conpublic.TopicConsultationCompletedV2:
		return "consultations", "ConsultationCompleted Outbound ACL", true
	default:
		return "", "", false
	}
}

func wrapInboundSubscriber(
	rec *choreo.Recorder,
	bc, contract, acl, policy string,
	inner func(*message.Message) ([]*message.Message, error),
	shouldTrace ...func(msg *message.Message) bool,
) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		traceID := msg.Metadata.Get(metaChoreoTraceID)
		stepID := msg.Metadata.Get(metaChoreoStepID)
		flowKey := msg.Metadata.Get(metaChoreoFlowKey)
		if traceID == "" || stepID == "" {
			// Untraced message (e.g., malformed DLQ probe): invoke real production subscriber directly.
			_, err := inner(msg)
			return err
		}
		for _, guard := range shouldTrace {
			if guard != nil && !guard(msg) {
				// Guard false: still execute real production subscriber unconditionally without opening policy span.
				_, err := inner(msg)
				return err
			}
		}
		inboundMeta := map[string]string{
			messaging.MetaTraceID: traceID,
			messaging.MetaEventID: stepID,
		}
		baseCtx := msg.Context()
		if flowKey != "" {
			baseCtx = choreo.WithFlowKey(baseCtx, flowKey)
		}
		return trace.RunInboundContract(baseCtx, rec, bc, contract, acl, inboundMeta, func(inCtx context.Context) error {
			inSt, ok := choreo.TraceStateFromContext(inCtx)
			if !ok {
				_, err := inner(msg)
				return err
			}
			policyMeta := map[string]string{
				messaging.MetaTraceID: inSt.TraceID,
				messaging.MetaEventID: inSt.CurrentStepID,
			}
			if flowKey != "" {
				inCtx = choreo.WithFlowKey(inCtx, flowKey)
			}
			return trace.RunPolicy(inCtx, rec, bc, policy, policyMeta, func(polCtx context.Context) error {
				if flowKey != "" {
					polCtx = choreo.WithFlowKey(polCtx, flowKey)
				}
				msg.SetContext(polCtx)
				_, err := inner(msg)
				return err
			})
		})
	}
}

type flowScopedEventStore struct {
	raw    store.EventStore
	traced store.EventStore
}

func newFlowScopedEventStore(rec *choreo.Recorder, bc string, inner store.EventStore) store.EventStore {
	return &flowScopedEventStore{
		raw:    inner,
		traced: trace.WrapEventStore(rec, bc, inner),
	}
}

func queueEntryClosedPendingGuard(pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) func(msg *message.Message) bool {
	return func(msg *message.Message) bool {
		var contract receventsv1.QueueEntryClosed
		if err := proto.Unmarshal(msg.Payload, &contract); err != nil || contract.GetEntryId() == "" {
			return true
		}
		var pending bool
		if err := pool.QueryRow(msg.Context(), `
			SELECT EXISTS (
				SELECT 1 FROM consultations.consultation_summaries
				WHERE consultation_id = $1 AND status = 'pending'
			)
		`, contract.GetEntryId()).Scan(&pending); err != nil {
			return true
		}
		return pending
	}
}

func (s *flowScopedEventStore) Append(
	ctx context.Context,
	tx pgx.Tx,
	expectedVersion store.ExpectedVersion,
	events []store.Event,
) (store.AppendResult, error) {
	if st, ok := choreo.TraceStateFromContext(ctx); ok && st.FlowKey != "" {
		return s.traced.Append(ctx, tx, expectedVersion, events)
	}
	return s.raw.Append(ctx, tx, expectedVersion, events)
}

func (s *flowScopedEventStore) ReadStream(
	ctx context.Context,
	tx pgx.Tx,
	streamType, streamID string,
	fromVersion, toVersion *int64,
) (store.Stream, error) {
	return s.traced.(store.StreamReader).ReadStream(ctx, tx, streamType, streamID, fromVersion, toVersion)
}

type flowScopedProjection struct {
	raw    cqrspostgres.Projection
	traced cqrspostgres.Projection
}

func (p *flowScopedProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if st, ok := choreo.TraceStateFromContext(ctx); ok && st.FlowKey != "" {
		return p.traced.Handle(ctx, tx, pe)
	}
	return p.raw.Handle(ctx, tx, pe)
}

type flowScopedReactor struct {
	rec    *choreo.Recorder
	raw    consumer.Reactor
	traced consumer.Reactor
	guard  func(ctx context.Context, pe store.PersistedEvent) bool
}

func (r *flowScopedReactor) Name() string { return r.raw.Name() }

func (r *flowScopedReactor) React(ctx context.Context, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam
	hydrated := trace.ForEvent(ctx, r.rec, pe)
	if st, ok := choreo.TraceStateFromContext(hydrated); ok && st.FlowKey != "" {
		if r.guard == nil || r.guard(ctx, pe) {
			return r.traced.React(ctx, pe)
		}
	}
	return r.raw.React(ctx, pe)
}
