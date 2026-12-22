package subscribers

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"

	contractv2 "treasury-ledger/backend/internal/component/expenses/public/events/v2"
	"treasury-ledger/backend/internal/component/payouts/domain"
)

// ExpenseApprovedSubscriber consumes the approved expense contract and queues a deterministic payout.
type ExpenseApprovedSubscriber struct {
	bus    *command.Bus
	clock  func() time.Time
	policy domain.ExpenseApprovedPolicy
}

// NewExpenseApprovedSubscriber constructs the inbound ACL subscriber for approved expenses.
func NewExpenseApprovedSubscriber(bus *command.Bus) *ExpenseApprovedSubscriber {
	return &ExpenseApprovedSubscriber{
		bus:   bus,
		clock: time.Now,
	}
}

// Handle decodes the protobuf contract and dispatches QueuePayout.
func (s *ExpenseApprovedSubscriber) Handle(msg *message.Message) error {
	var contract contractv2.ExpenseApprovedV2
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("decode expense_approved.v2: %w", err))
	}

	notice := domain.ExpenseApprovedNotice{
		ExpenseID:   contract.GetExpenseId(),
		SubmitterID: contract.GetSubmitterId(),
		ApproverID:  contract.GetApproverId(),
		AmountCents: contract.GetAmountCents(),
		Currency:    contract.GetCurrency(),
		CostCenter:  contract.GetCostCenter(),
		ApprovedAt:  contract.GetApprovedAt(),
	}
	cmd := s.policy.OnExpenseApproved(notice, s.clock().UTC().Format(time.RFC3339))
	return s.bus.Dispatch(eventCausationContext(msg), cmd)
}
