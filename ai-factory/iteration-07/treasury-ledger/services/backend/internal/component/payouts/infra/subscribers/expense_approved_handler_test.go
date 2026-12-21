package subscribers

import (
	"context"
	"errors"
	"testing"

	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	eventspb "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/events"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
)

func TestExpenseApprovedHandlerDecodeFailureIsPermanent(t *testing.T) {
	bus, err := command.NewBus()
	if err != nil {
		t.Fatalf("command.NewBus: %v", err)
	}
	handler := NewExpenseApprovedHandler(bus)

	err = handler.Handle(context.Background(), message.NewMessage("bad-payload", []byte{0xff, 0xff}))
	if err == nil {
		t.Fatal("Handle expected decode error")
	}
	if !errors.Is(err, ErrPermanentMessage) {
		t.Fatalf("decode error = %v, want ErrPermanentMessage", err)
	}
}

func TestExpenseApprovedHandlerDispatchFailureIsTransient(t *testing.T) {
	bus, err := command.NewBus()
	if err != nil {
		t.Fatalf("command.NewBus: %v", err)
	}
	transientErr := errors.New("database temporarily unavailable")
	var dispatched domain.QueuePayout
	command.MustRegister(bus, command.Func[domain.QueuePayout](func(_ context.Context, cmd domain.QueuePayout) error {
		dispatched = cmd
		return transientErr
	}))
	handler := NewExpenseApprovedHandler(bus)

	payload, err := proto.Marshal(&eventspb.ExpenseApprovedV2{
		ExpenseId:   "exp-1",
		SubmitterId: "emp-1",
		ApproverId:  "mgr-1",
		AmountCents: 1000,
		Currency:    "USD",
		CostCenter:  "ENG-42",
	})
	if err != nil {
		t.Fatalf("marshal contract: %v", err)
	}

	err = handler.Handle(context.Background(), message.NewMessage("msg-1", payload))
	if err == nil {
		t.Fatal("Handle expected dispatch error")
	}
	if errors.Is(err, ErrPermanentMessage) {
		t.Fatalf("dispatch error = %v, must not match ErrPermanentMessage", err)
	}
	if !errors.Is(err, transientErr) {
		t.Fatalf("dispatch error = %v, want transient error", err)
	}
	if dispatched.PayoutID != "payout-exp-1" || dispatched.CostCenter != "ENG-42" {
		t.Fatalf("dispatched command = %+v, want payout-exp-1 with cost_center ENG-42", dispatched)
	}
}
