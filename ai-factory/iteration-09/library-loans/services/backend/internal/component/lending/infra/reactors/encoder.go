package reactors

import (
	"encoding/json"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	domaineventv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	publicevents "example.com/library-lending/backend/internal/component/lending/public/events"
	contractsv1 "example.com/library-lending/backend/internal/component/lending/public/events/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// EncodedMessage is a serialized outbox message before canonical metadata is attached.
type EncodedMessage struct {
	Topic       string
	Type        string
	Scope       messaging.Scope
	ContentType messaging.ContentType
	Payload     []byte
}

// Encoder translates settled domain events into internal event messages and published contracts.
type Encoder struct{}

func NewEncoder() *Encoder {
	return &Encoder{}
}

// Encode returns the outbox messages for a domain event. Events without policy or contract
// consumers return no messages.
func (e *Encoder) Encode(event domaineventv1.Event) ([]EncodedMessage, error) {
	switch ev := event.(type) {
	case domaineventv1.LoanCheckedOut:
		payload, err := json.Marshal(ev)
		if err != nil {
			return nil, fmt.Errorf("marshal LoanCheckedOut: %w", err)
		}
		return []EncodedMessage{{
			Topic:       InternalTopicLoanCheckedOut,
			Type:        domaineventv1.Name(ev),
			Scope:       messaging.ScopeInternal,
			ContentType: messaging.ContentTypeJSON,
			Payload:     payload,
		}}, nil
	case domaineventv1.LoanReturned:
		internalPayload, err := json.Marshal(ev)
		if err != nil {
			return nil, fmt.Errorf("marshal LoanReturned: %w", err)
		}
		contractPayload, err := proto.Marshal(&contractsv1.LoanReturned{
			LoanId:       ev.LoanID,
			CopyId:       ev.CopyID,
			PatronId:     ev.PatronID,
			DueAt:        protoTime(ev.DueAt),
			ReturnedAt:   protoTime(ev.ReturnedAt),
			Condition:    ev.Condition,
			OverdueDays:  ev.OverdueDays,
			LateFeeCents: ev.LateFeeCents,
		})
		if err != nil {
			return nil, fmt.Errorf("marshal LoanReturned contract: %w", err)
		}
		return []EncodedMessage{
			{
				Topic:       InternalTopicLoanReturned,
				Type:        domaineventv1.Name(ev),
				Scope:       messaging.ScopeInternal,
				ContentType: messaging.ContentTypeJSON,
				Payload:     internalPayload,
			},
			{
				Topic:       publicevents.TopicLoanReturned,
				Type:        publicevents.TopicLoanReturned,
				Scope:       messaging.ScopeContract,
				ContentType: messaging.ContentTypeProtobuf,
				Payload:     contractPayload,
			},
		}, nil
	case domaineventv1.LateFeeAssessed:
		internalPayload, err := json.Marshal(ev)
		if err != nil {
			return nil, fmt.Errorf("marshal LateFeeAssessed: %w", err)
		}
		contractPayload, err := proto.Marshal(&contractsv1.LateFeeAssessed{
			LoanId:      ev.LoanID,
			PatronId:    ev.PatronID,
			AmountCents: ev.AmountCents,
			OverdueDays: ev.OverdueDays,
			AssessedAt:  protoTime(ev.AssessedAt),
		})
		if err != nil {
			return nil, fmt.Errorf("marshal LateFeeAssessed contract: %w", err)
		}
		return []EncodedMessage{
			{
				Topic:       InternalTopicLateFee,
				Type:        domaineventv1.Name(ev),
				Scope:       messaging.ScopeInternal,
				ContentType: messaging.ContentTypeJSON,
				Payload:     internalPayload,
			},
			{
				Topic:       publicevents.TopicLateFeeAssessed,
				Type:        publicevents.TopicLateFeeAssessed,
				Scope:       messaging.ScopeContract,
				ContentType: messaging.ContentTypeProtobuf,
				Payload:     contractPayload,
			},
		}, nil
	default:
		return nil, nil
	}
}

func protoTime(t time.Time) *timestamppb.Timestamp {
	return timestamppb.New(t.UTC())
}
