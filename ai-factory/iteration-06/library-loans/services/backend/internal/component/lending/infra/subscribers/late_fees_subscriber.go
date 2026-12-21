package subscribers

import (
	"context"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

type LateFeesStore interface {
	ApplyLateFeeAssessed(ctx context.Context, event *publicevents.LateFeeAssessed) error
}

type LateFeesSubscriber struct {
	store LateFeesStore
}

func NewLateFeesSubscriber(store LateFeesStore) *LateFeesSubscriber {
	return &LateFeesSubscriber{store: store}
}

func (s *LateFeesSubscriber) HandleLateFeeAssessed(msg *message.Message) error {
	event := &publicevents.LateFeeAssessed{}
	if err := proto.Unmarshal(msg.Payload, event); err != nil {
		return Permanent(fmt.Errorf("decode LateFeeAssessed: %w", err))
	}
	if event.GetCopyId() == "" || event.GetLoanId() == "" {
		return Permanent(errors.New("LateFeeAssessed missing identifiers"))
	}
	return s.store.ApplyLateFeeAssessed(msg.Context(), event)
}
