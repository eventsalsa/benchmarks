//go:build integration

package integration_test

import (
	"context"
	"sync"

	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"

	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

const (
	contractPatientCalledV1 = "reception.integration.patient_called.v1"
	contractPatientErasedV1 = "reception.integration.patient_erased.v1"
)

type capturedMessage struct {
	Topic    string
	UUID     string
	Payload  []byte
	Metadata message.Metadata
}

type capturePublisher struct {
	next    message.Publisher
	rec     *choreo.Recorder
	mu      sync.Mutex
	records []capturedMessage
}

func (p *capturePublisher) Publish(topic string, messages ...*message.Message) error {
	for _, msg := range messages {
		p.capture(topic, msg)
		p.recordContractTrace(topic, msg)
	}
	return p.next.Publish(topic, messages...)
}

func (p *capturePublisher) Close() error {
	return p.next.Close()
}

func (p *capturePublisher) capture(topic string, msg *message.Message) {
	metadata := make(message.Metadata, len(msg.Metadata))
	for key, value := range msg.Metadata {
		metadata[key] = value
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.records = append(p.records, capturedMessage{
		Topic:    topic,
		UUID:     msg.UUID,
		Payload:  append([]byte(nil), msg.Payload...),
		Metadata: metadata,
	})
}

func (p *capturePublisher) Messages() []capturedMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]capturedMessage, len(p.records))
	copy(out, p.records)
	return out
}

func (p *capturePublisher) recordContractTrace(topic string, msg *message.Message) {
	if p.rec == nil {
		return
	}
	info, ok := outboundContractInfo(topic)
	if !ok {
		return
	}
	eventID := msg.Metadata.Get(cqrsmessaging.MetaEventID)
	if eventID == "" {
		return
	}
	baseCtx := trace.ForMessageMetadata(context.Background(), p.rec, map[string]string(msg.Metadata))
	outCtx, _ := p.rec.BoundedContext("reception").RecordStepCtx(baseCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Name:         info.outboundACL,
		Contract:     info.contractID,
		Mapping:      "domain." + info.domainEvent + " -> " + info.contractID,
	})
	ieCtx, _ := p.rec.BoundedContext("reception").RecordStepCtx(outCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryIntegrationEvent,
		Name:         info.integrationName,
		Contract:     info.contractID,
		Mapping:      "Published integration contract",
	})
	state, _ := choreo.TraceStateFromContext(ieCtx)
	p.rec.BindTraceState(contractTraceKey(eventID), state)
}

type contractTraceInfo struct {
	contractID      string
	outboundACL     string
	integrationName string
	domainEvent     string
	inboundACL      string
	inboundPolicy   string
}

func outboundContractInfo(topic string) (contractTraceInfo, bool) {
	switch topic {
	case publicevents.TopicPatientCalledV1:
		return contractTraceInfo{
			contractID:      contractPatientCalledV1,
			outboundACL:     "PatientCalled Outbound ACL",
			integrationName: "PatientCalled v1",
			domainEvent:     "PatientCalled",
			inboundACL:      "PatientCalled Inbound ACL",
			inboundPolicy:   "PatientCalledInbound",
		}, true
	case publicevents.TopicPatientErasedV1:
		return contractTraceInfo{
			contractID:      contractPatientErasedV1,
			outboundACL:     "PatientErased Outbound ACL",
			integrationName: "PatientErased v1",
			domainEvent:     "PatientErased",
			inboundACL:      "PatientErased Inbound ACL",
			inboundPolicy:   "PatientErasedInbound",
		}, true
	default:
		return contractTraceInfo{}, false
	}
}

func contractTraceKey(eventID string) string {
	return "contract:" + eventID
}

func wrapInboundSubscriberTrace(
	rec *choreo.Recorder,
	topic string,
	next message.NoPublishHandlerFunc,
) message.NoPublishHandlerFunc {
	info, ok := outboundContractInfo(topic)
	if !ok || rec == nil {
		return next
	}
	return func(msg *message.Message) error {
		base := trace.ForMessageMetadata(msg.Context(), rec, map[string]string(msg.Metadata))
		eventID := msg.Metadata.Get(cqrsmessaging.MetaEventID)
		if saved, found := rec.LookupTraceState(contractTraceKey(eventID)); found {
			base = choreo.WithTraceState(base, saved)
		}
		return rec.BoundedContext("consultation").RunInStep(base, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryInboundACL,
			Name:         info.inboundACL,
			Contract:     info.contractID,
		}, func(aclCtx context.Context) error {
			return rec.BoundedContext("consultation").RunInStep(aclCtx, &choreo.Step{
				Kind: choreo.KindPolicy,
				Name: info.inboundPolicy,
			}, func(policyCtx context.Context) error {
				clone := msg.Copy()
				clone.SetContext(policyCtx)
				return next(clone)
			})
		})
	}
}
