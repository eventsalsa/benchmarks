package subscribers

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	catalogevents "github.com/example/library-loans/services/backend/internal/component/catalog/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

// CatalogEventsHandler translates catalog integration events into CopyAvailability commands.
type CatalogEventsHandler struct {
	Bus *command.Bus
}

func (h CatalogEventsHandler) HandleCopyAdded(msg *message.Message) error {
	env, err := parseEnvelope(msg, catalogpub.TopicCopyAddedV1)
	if err != nil {
		return msgkit.Permanent(err)
	}
	var pb catalogevents.CopyAdded
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("lending unmarshal copy_added: %w", err))
	}
	if pb.GetCopyId() == "" {
		return msgkit.Permanent(fmt.Errorf("lending copy_added missing copy_id"))
	}
	at := time.Now().UTC()
	if pb.GetAddedAt() != nil {
		at = pb.GetAddedAt().AsTime().UTC()
	}
	srcVer, err := parseSourceVersion(msg)
	if err != nil {
		return err
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
	return h.Bus.Dispatch(ctx, domain.RegisterAvailableCopy{CopyID: pb.GetCopyId(), UpdatedAt: at, SourceVersion: srcVer})
}

func (h CatalogEventsHandler) HandleCopyRestocked(msg *message.Message) error {
	env, err := parseEnvelope(msg, catalogpub.TopicCopyRestockedV1)
	if err != nil {
		return msgkit.Permanent(err)
	}
	var pb catalogevents.CopyRestocked
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("lending unmarshal copy_restocked: %w", err))
	}
	if pb.GetCopyId() == "" {
		return msgkit.Permanent(fmt.Errorf("lending copy_restocked missing copy_id"))
	}
	at := time.Now().UTC()
	if pb.GetRestockedAt() != nil {
		at = pb.GetRestockedAt().AsTime().UTC()
	}
	srcVer, err := parseSourceVersion(msg)
	if err != nil {
		return err
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
	return h.Bus.Dispatch(ctx, domain.MarkCopyAvailable{CopyID: pb.GetCopyId(), UpdatedAt: at, SourceVersion: srcVer})
}

func (h CatalogEventsHandler) HandleCopyQuarantined(msg *message.Message) error {
	env, err := parseEnvelope(msg, catalogpub.TopicCopyQuarantinedV1)
	if err != nil {
		return msgkit.Permanent(err)
	}
	var pb catalogevents.CopyQuarantined
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("lending unmarshal copy_quarantined: %w", err))
	}
	if pb.GetCopyId() == "" {
		return msgkit.Permanent(fmt.Errorf("lending copy_quarantined missing copy_id"))
	}
	at := time.Now().UTC()
	if pb.GetQuarantinedAt() != nil {
		at = pb.GetQuarantinedAt().AsTime().UTC()
	}
	srcVer, err := parseSourceVersion(msg)
	if err != nil {
		return err
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
	return h.Bus.Dispatch(ctx, domain.MarkCopyUnavailable{CopyID: pb.GetCopyId(), Reason: "quarantined", UpdatedAt: at, SourceVersion: srcVer})
}

func (h CatalogEventsHandler) HandleCopyRetired(msg *message.Message) error {
	env, err := parseEnvelope(msg, catalogpub.TopicCopyRetiredV1)
	if err != nil {
		return msgkit.Permanent(err)
	}
	var pb catalogevents.CopyRetired
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("lending unmarshal copy_retired: %w", err))
	}
	if pb.GetCopyId() == "" {
		return msgkit.Permanent(fmt.Errorf("lending copy_retired missing copy_id"))
	}
	at := time.Now().UTC()
	if pb.GetRetiredAt() != nil {
		at = pb.GetRetiredAt().AsTime().UTC()
	}
	srcVer, err := parseSourceVersion(msg)
	if err != nil {
		return err
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
	return h.Bus.Dispatch(ctx, domain.MarkCopyUnavailable{CopyID: pb.GetCopyId(), Reason: "retired", UpdatedAt: at, SourceVersion: srcVer})
}
