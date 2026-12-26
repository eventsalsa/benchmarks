// Package subscribers implements NATS JetStream Inbound ACL consumers for consultations.
package subscribers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"google.golang.org/protobuf/proto"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	conscqrs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/cqrs"
	pubv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

const (
	// StreamReceptionIntegration is the JetStream stream carrying reception published contracts.
	StreamReceptionIntegration = "RECEPTION_INTEGRATION"
	// StreamPoison is the durable dead-letter stream for unprocessable or exhausted messages.
	StreamPoison = "EVENTSALSA_POISON"
	// SubjectPoison is the dead-letter subject on StreamPoison.
	SubjectPoison = "eventsalsa.poison"

	maxRetries = 3
)

// EnsureStreams creates the JetStream streams required for cross-BC contracts and DLQ if absent.
func EnsureStreams(js nats.JetStreamContext) error {
	if _, err := js.StreamInfo(StreamReceptionIntegration); errors.Is(err, nats.ErrStreamNotFound) {
		_, err = js.AddStream(&nats.StreamConfig{
			Name:     StreamReceptionIntegration,
			Subjects: []string{pubv1.TopicPatientCalled, pubv1.TopicPatientErased},
			Storage:  nats.FileStorage,
		})
		if err != nil {
			return fmt.Errorf("create stream %s: %w", StreamReceptionIntegration, err)
		}
	} else if err != nil {
		return fmt.Errorf("inspect stream %s: %w", StreamReceptionIntegration, err)
	}

	if _, err := js.StreamInfo(StreamPoison); errors.Is(err, nats.ErrStreamNotFound) {
		_, err = js.AddStream(&nats.StreamConfig{
			Name:     StreamPoison,
			Subjects: []string{SubjectPoison},
			Storage:  nats.FileStorage,
		})
		if err != nil {
			return fmt.Errorf("create stream %s: %w", StreamPoison, err)
		}
	} else if err != nil {
		return fmt.Errorf("inspect stream %s: %w", StreamPoison, err)
	}
	return nil
}

// InboundACL handles reception integration contracts with bounded retries and durable DLQ.
type InboundACL struct {
	js     nats.JetStreamContext
	pool   *pgxpool.Pool
	cmdBus *command.Bus
	logger *slog.Logger
	// Optional test seam hooks (nil in production).
	OnPatientCalled func(ctx context.Context, fn func(context.Context) error) error
	OnPatientErased func(ctx context.Context, fn func(context.Context) error) error
}

// NewInboundACL constructs a consultations InboundACL.
func NewInboundACL(
	js nats.JetStreamContext,
	pool *pgxpool.Pool,
	cmdBus *command.Bus,
	logger *slog.Logger,
) *InboundACL {
	if logger == nil {
		logger = slog.Default()
	}
	return &InboundACL{
		js:     js,
		pool:   pool,
		cmdBus: cmdBus,
		logger: logger,
	}
}

// HandlePatientCalled decodes reception.integration.patient_called.v1 and dispatches RecordCalledTicket.
func (a *InboundACL) HandlePatientCalled(ctx context.Context, data []byte, headers nats.Header) error {
	var msg pubv1.PatientCalled
	if err := proto.Unmarshal(data, &msg); err != nil {
		return command.Reject(fmt.Errorf("unmarshal PatientCalled: %w", err))
	}
	tid, err := uuid.Parse(msg.GetTicketId())
	if err != nil || tid == uuid.Nil() {
		return command.Reject(fmt.Errorf("invalid ticket_id"))
	}
	pid, err := uuid.Parse(msg.GetPatientId())
	if err != nil || pid == uuid.Nil() {
		return command.Reject(fmt.Errorf("invalid patient_id"))
	}
	if msg.GetQueueDate() == "" || msg.GetCalledAt() == nil || !msg.GetCalledAt().IsValid() {
		return command.Reject(fmt.Errorf("missing queue_date or called_at"))
	}

	dispatchCtx := restoreCausation(ctx, headers)
	cmd := domain.PatientCalledPolicy(domain.PatientCalledNotice{
		TicketID:  tid,
		PatientID: pid,
		QueueDate: msg.GetQueueDate(),
		CalledAt:  msg.GetCalledAt().AsTime().UTC(),
	})

	run := func(c context.Context) error {
		return a.cmdBus.Dispatch(c, cmd)
	}
	if a.OnPatientCalled != nil {
		return a.OnPatientCalled(dispatchCtx, run)
	}
	return run(dispatchCtx)
}

// HandlePatientErased decodes reception.integration.patient_erased.v1 and dispatches EraseConsultationPatientData
// for every consultation owned by patient_id.
func (a *InboundACL) HandlePatientErased(ctx context.Context, data []byte, headers nats.Header) error {
	var msg pubv1.PatientErased
	if err := proto.Unmarshal(data, &msg); err != nil {
		return command.Reject(fmt.Errorf("unmarshal PatientErased: %w", err))
	}
	pid, err := uuid.Parse(msg.GetPatientId())
	if err != nil || pid == uuid.Nil() {
		return command.Reject(fmt.Errorf("invalid patient_id"))
	}
	if msg.GetErasedAt() == nil || !msg.GetErasedAt().IsValid() {
		return command.Reject(fmt.Errorf("missing erased_at"))
	}

	dispatchCtx := restoreCausation(ctx, headers)
	notice := domain.PatientErasedNotice{
		PatientID: pid,
		ErasedAt:  msg.GetErasedAt().AsTime().UTC(),
	}

	run := func(c context.Context) error {
		cids, err := conscqrs.ListConsultationIDsByPatient(c, a.pool, pid)
		if err != nil {
			return fmt.Errorf("list consultations for patient: %w", err)
		}
		cmds := domain.PatientErasurePolicy(notice, cids)
		for _, cmd := range cmds {
			if err := a.cmdBus.Dispatch(c, cmd); err != nil {
				if command.IsRejected(err) {
					a.logger.Warn("consultation erasure rejected",
						"patient_id", pid.String(),
						"consultation_id", cmd.ConsultationID.String(),
						"reason", err.Error(),
					)
					continue
				}
				return fmt.Errorf("dispatch EraseConsultationPatientData %s: %w", cmd.ConsultationID, err)
			}
			a.logger.Info("erased consultation patient data",
				"patient_id", pid.String(),
				"consultation_id", cmd.ConsultationID.String(),
			)
		}
		return nil
	}
	if a.OnPatientErased != nil {
		return a.OnPatientErased(dispatchCtx, run)
	}
	return run(dispatchCtx)
}

// Run subscribes to both reception integration topics using durable JetStream consumers
// and blocks until ctx is canceled.
func (a *InboundACL) Run(ctx context.Context) error {
	if err := EnsureStreams(a.js); err != nil {
		return err
	}

	subCalled, err := a.js.Subscribe(pubv1.TopicPatientCalled, func(m *nats.Msg) {
		a.handleWithRetryAndDLQ(ctx, pubv1.TopicPatientCalled, m, a.HandlePatientCalled)
	}, nats.Durable("consultations-patient-called"), nats.ManualAck(), nats.AckWait(30*time.Second))
	if err != nil {
		return fmt.Errorf("subscribe %s: %w", pubv1.TopicPatientCalled, err)
	}
	defer func() { _ = subCalled.Unsubscribe() }()

	subErased, err := a.js.Subscribe(pubv1.TopicPatientErased, func(m *nats.Msg) {
		a.handleWithRetryAndDLQ(ctx, pubv1.TopicPatientErased, m, a.HandlePatientErased)
	}, nats.Durable("consultations-patient-erased"), nats.ManualAck(), nats.AckWait(30*time.Second))
	if err != nil {
		return fmt.Errorf("subscribe %s: %w", pubv1.TopicPatientErased, err)
	}
	defer func() { _ = subErased.Unsubscribe() }()

	<-ctx.Done()
	return nil
}

func (a *InboundACL) handleWithRetryAndDLQ(
	ctx context.Context,
	topic string,
	m *nats.Msg,
	fn func(context.Context, []byte, nats.Header) error,
) {
	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if ctx.Err() != nil {
			_ = m.Nak()
			return
		}
		err := fn(ctx, m.Data, m.Header)
		if err == nil {
			_ = m.Ack()
			return
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			_ = m.Nak()
			return
		}
		lastErr = err
		if command.IsRejected(err) {
			break
		}
		if attempt < maxRetries {
			backoff := time.Duration(attempt*attempt) * 100 * time.Millisecond
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				_ = m.Nak()
				return
			}
		}
	}

	// Route raw bytes to durable eventsalsa.poison DLQ stream.
	poison := nats.NewMsg(SubjectPoison)
	poison.Data = m.Data
	poison.Header.Set("eventsalsa_poison_topic", topic)
	poison.Header.Set("eventsalsa_poison_reason", lastErr.Error())
	if _, pubErr := a.js.PublishMsg(poison); pubErr != nil {
		a.logger.Error("failed to publish to poison DLQ", "topic", topic, "error", pubErr)
		_ = m.Nak()
		return
	}
	a.logger.Warn("routed message to poison DLQ", "topic", topic, "error", lastErr)
	_ = m.Ack()
}

func restoreCausation(ctx context.Context, h nats.Header) context.Context {
	if h == nil {
		return ctx
	}
	traceID := h.Get(messaging.MetaTraceID)
	causationID := h.Get(messaging.MetaEventID)
	if traceID == "" && causationID == "" {
		return ctx
	}
	return cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     traceID,
		CausationID: causationID,
	})
}
