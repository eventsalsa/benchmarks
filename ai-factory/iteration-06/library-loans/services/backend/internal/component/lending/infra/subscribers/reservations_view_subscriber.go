package subscribers

import (
	"context"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

type ReservationsViewStore interface {
	ApplyCopyReserved(ctx context.Context, event *publicevents.CopyReserved, aggregateVersion int64) error
	ApplyReservationReady(ctx context.Context, event *publicevents.ReservationReady, aggregateVersion int64) error
	ApplyReservationCancelled(ctx context.Context, event *publicevents.ReservationCancelled, aggregateVersion int64) error
}

type ReservationsViewSubscriber struct {
	store ReservationsViewStore
}

func NewReservationsViewSubscriber(store ReservationsViewStore) *ReservationsViewSubscriber {
	return &ReservationsViewSubscriber{store: store}
}

func (s *ReservationsViewSubscriber) HandleCopyReserved(msg *message.Message) error {
	event := &publicevents.CopyReserved{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return Permanent(fmt.Errorf("decode CopyReserved: %w", err))
	}
	if event.GetCopyId() == "" || event.GetReservationId() == "" {
		return Permanent(errors.New("CopyReserved missing identifiers"))
	}
	version, err := aggregateVersionFromMessage(msg)
	if err != nil {
		return err
	}
	return s.store.ApplyCopyReserved(msg.Context(), event, version)
}

func (s *ReservationsViewSubscriber) HandleReservationReady(msg *message.Message) error {
	event := &publicevents.ReservationReady{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return Permanent(fmt.Errorf("decode ReservationReady: %w", err))
	}
	if event.GetCopyId() == "" || event.GetReservationId() == "" {
		return Permanent(errors.New("ReservationReady missing identifiers"))
	}
	version, err := aggregateVersionFromMessage(msg)
	if err != nil {
		return err
	}
	return s.store.ApplyReservationReady(msg.Context(), event, version)
}

func (s *ReservationsViewSubscriber) HandleReservationCancelled(msg *message.Message) error {
	event := &publicevents.ReservationCancelled{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return Permanent(fmt.Errorf("decode ReservationCancelled: %w", err))
	}
	if event.GetCopyId() == "" || event.GetReservationId() == "" {
		return Permanent(errors.New("ReservationCancelled missing identifiers"))
	}
	version, err := aggregateVersionFromMessage(msg)
	if err != nil {
		return err
	}
	return s.store.ApplyReservationCancelled(msg.Context(), event, version)
}
