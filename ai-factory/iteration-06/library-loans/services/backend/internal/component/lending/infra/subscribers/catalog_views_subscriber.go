package subscribers

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

const aggregateVersionMetadataKey = "aggregate_version"

type CatalogViewsStore interface {
	ApplyCopyRegistered(ctx context.Context, event *publicevents.CopyRegistered, aggregateVersion int64) error
	ApplyCopyCheckedOut(ctx context.Context, event *publicevents.CopyCheckedOut, aggregateVersion int64) error
	ApplyLoanReturned(ctx context.Context, event *publicevents.LoanReturned, aggregateVersion int64) error
	ApplyReservationReady(ctx context.Context, event *publicevents.ReservationReady, aggregateVersion int64) error
	ApplyReservationCancelled(ctx context.Context, event *publicevents.ReservationCancelled, aggregateVersion int64) error
}

type CatalogViewsSubscriber struct {
	store CatalogViewsStore
}

func NewCatalogViewsSubscriber(store CatalogViewsStore) *CatalogViewsSubscriber {
	return &CatalogViewsSubscriber{store: store}
}

func (s *CatalogViewsSubscriber) HandleCopyRegistered(msg *message.Message) error {
	event := &publicevents.CopyRegistered{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return Permanent(fmt.Errorf("decode CopyRegistered: %w", err))
	}
	if event.GetCopyId() == "" {
		return Permanent(errors.New("CopyRegistered missing copy_id"))
	}
	version, err := aggregateVersionFromMessage(msg)
	if err != nil {
		return err
	}
	return s.store.ApplyCopyRegistered(msg.Context(), event, version)
}

func (s *CatalogViewsSubscriber) HandleCopyCheckedOut(msg *message.Message) error {
	event := &publicevents.CopyCheckedOut{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return Permanent(fmt.Errorf("decode CopyCheckedOut: %w", err))
	}
	if event.GetCopyId() == "" || event.GetLoanId() == "" {
		return Permanent(errors.New("CopyCheckedOut missing identifiers"))
	}
	version, err := aggregateVersionFromMessage(msg)
	if err != nil {
		return err
	}
	return s.store.ApplyCopyCheckedOut(msg.Context(), event, version)
}

func (s *CatalogViewsSubscriber) HandleLoanReturned(msg *message.Message) error {
	event := &publicevents.LoanReturned{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return Permanent(fmt.Errorf("decode LoanReturned: %w", err))
	}
	if event.GetCopyId() == "" || event.GetLoanId() == "" {
		return Permanent(errors.New("LoanReturned missing identifiers"))
	}
	version, err := aggregateVersionFromMessage(msg)
	if err != nil {
		return err
	}
	return s.store.ApplyLoanReturned(msg.Context(), event, version)
}

func (s *CatalogViewsSubscriber) HandleReservationReady(msg *message.Message) error {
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

func (s *CatalogViewsSubscriber) HandleReservationCancelled(msg *message.Message) error {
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

func aggregateVersionFromMessage(msg *message.Message) (int64, error) {
	raw := strings.TrimSpace(msg.Metadata.Get(aggregateVersionMetadataKey))
	if raw == "" {
		return 0, Permanent(errors.New("missing aggregate_version metadata"))
	}
	version, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || version < 1 {
		return 0, Permanent(fmt.Errorf("invalid aggregate_version metadata %q", raw))
	}
	return version, nil
}
