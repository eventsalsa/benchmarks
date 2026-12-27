package subscribers

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	catalogpubv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/loans/domain"
	patronspubv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/dlqhook"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

// NewPatronRegisteredHandler syncs newly registered patrons as active.
func NewPatronRegisteredHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb patronspubv1.PatronRegistered
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal PatronRegistered: %w", err))
		}
		ts := protohelp.TimeFromProto(pb.GetRegisteredAt())
		if pb.GetPatronId() == "" || ts.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid PatronRegistered payload"))
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
		return cmdBus.Dispatch(ctx, domain.SyncPatronEligibility{PatronID: pb.GetPatronId(), Status: "active", UpdatedAt: ts})
	}
}

// NewPatronSuspendedHandler syncs suspended patrons.
func NewPatronSuspendedHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb patronspubv1.PatronSuspended
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal PatronSuspended: %w", err))
		}
		ts := protohelp.TimeFromProto(pb.GetSuspendedAt())
		if pb.GetPatronId() == "" || ts.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid PatronSuspended payload"))
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
		return cmdBus.Dispatch(ctx, domain.SyncPatronEligibility{PatronID: pb.GetPatronId(), Status: "suspended", UpdatedAt: ts})
	}
}

// NewPatronReinstatedHandler syncs reinstated patrons back to active.
func NewPatronReinstatedHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb patronspubv1.PatronReinstated
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal PatronReinstated: %w", err))
		}
		ts := protohelp.TimeFromProto(pb.GetReinstatedAt())
		if pb.GetPatronId() == "" || ts.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid PatronReinstated payload"))
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
		return cmdBus.Dispatch(ctx, domain.SyncPatronEligibility{PatronID: pb.GetPatronId(), Status: "active", UpdatedAt: ts})
	}
}

// NewPatronDataErasedHandler syncs erased patrons.
func NewPatronDataErasedHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb patronspubv1.PatronDataErased
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal PatronDataErased: %w", err))
		}
		ts := protohelp.TimeFromProto(pb.GetErasedAt())
		if pb.GetPatronId() == "" || ts.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid PatronDataErased payload"))
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
		return cmdBus.Dispatch(ctx, domain.SyncPatronEligibility{PatronID: pb.GetPatronId(), Status: "erased", UpdatedAt: ts})
	}
}

// NewCopyRegisteredHandler syncs newly registered copies as available.
func NewCopyRegisteredHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb catalogpubv1.CopyRegistered
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal CopyRegistered: %w", err))
		}
		ts := protohelp.TimeFromProto(pb.GetRegisteredAt())
		if pb.GetCopyId() == "" || ts.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid CopyRegistered payload"))
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
		return cmdBus.Dispatch(ctx, domain.SyncCopyAvailability{CopyID: pb.GetCopyId(), Status: "available", UpdatedAt: ts})
	}
}

// NewCopyAvailabilityChangedHandler syncs copy availability changes from catalog.
func NewCopyAvailabilityChangedHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb catalogpubv1.CopyAvailabilityChanged
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal CopyAvailabilityChanged: %w", err))
		}
		ts := protohelp.TimeFromProto(pb.GetOccurredAt())
		if pb.GetCopyId() == "" || pb.GetStatus() == "" || ts.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid CopyAvailabilityChanged payload"))
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
		return cmdBus.Dispatch(ctx, domain.SyncCopyAvailability{CopyID: pb.GetCopyId(), Status: pb.GetStatus(), UpdatedAt: ts})
	}
}
