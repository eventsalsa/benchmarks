package subscribers

import (
	"context"
	"errors"
	"testing"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/messaging"
)

func TestReturnDispositionRestoresObservability(t *testing.T) {
	bus, err := command.NewBus()
	if err != nil {
		t.Fatalf("command.NewBus: %v", err)
	}
	var observed cqrs.Observability
	var restocked domain.RestockCopy
	command.MustRegister(bus, command.Func[domain.RestockCopy](func(ctx context.Context, cmd domain.RestockCopy) error {
		observed, _ = cqrs.ObservabilityFromContext(ctx)
		restocked = cmd
		return nil
	}))
	sub := NewReturnDisposition(bus)

	msg := message.NewMessage("msg-1", []byte(
		`{"copy_id":"copy-1","loan_id":"loan-1","returned_by":"patron-1","condition":"good","returned_at":"2026-01-10T10:00:00Z"}`,
	))
	msg.Metadata.Set(messaging.MetadataEventID, "event-123")
	msg.Metadata.Set(messaging.MetadataTraceID, "trace-456")
	msg.SetContext(context.Background())
	if err := sub.Handle(msg); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if observed.CommandID != "" || observed.CausationID != "event-123" || observed.TraceID != "trace-456" {
		t.Fatalf("unexpected observability: %+v", observed)
	}
	if restocked.CopyID != "copy-1" || restocked.LoanID != "loan-1" {
		t.Fatalf("unexpected dispatched command: %+v", restocked)
	}
}

func TestReturnDispositionRejectsInvalidContractAsPermanent(t *testing.T) {
	bus, err := command.NewBus()
	if err != nil {
		t.Fatalf("command.NewBus: %v", err)
	}
	sub := NewReturnDisposition(bus)
	cases := map[string]string{
		"invalid timestamp": `{"copy_id":"copy-1","loan_id":"loan-1","returned_by":"patron-1","condition":"good","returned_at":"not-a-time"}`,
		"invalid condition": `{"copy_id":"copy-1","loan_id":"loan-1","returned_by":"patron-1","condition":"broken","returned_at":"2026-01-10T10:00:00Z"}`,
		"invalid json":      `{not-json`,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			msg := message.NewMessage("msg-"+name, []byte(payload))
			err := sub.Handle(msg)
			if !errors.Is(err, messaging.ErrPermanent) {
				t.Fatalf("expected ErrPermanent, got %v", err)
			}
		})
	}
}
