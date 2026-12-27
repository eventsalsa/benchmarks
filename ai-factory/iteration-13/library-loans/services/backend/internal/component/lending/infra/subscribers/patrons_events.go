// Package subscribers implements lending inbound ACL handlers for patrons and catalog contracts.
package subscribers

import (
	"fmt"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	patronsevents "github.com/example/library-loans/services/backend/internal/component/patrons/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

// PatronsEventsHandler translates patrons integration events into PatronStanding commands.
type PatronsEventsHandler struct {
	Bus *command.Bus
}

func (h PatronsEventsHandler) HandlePatronRegistered(msg *message.Message) error {
	env, err := parseEnvelope(msg, patronspub.TopicPatronRegisteredV1)
	if err != nil {
		return msgkit.Permanent(err)
	}
	var pb patronsevents.PatronRegistered
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("lending unmarshal patron_registered: %w", err))
	}
	if pb.GetPatronId() == "" {
		return msgkit.Permanent(fmt.Errorf("lending patron_registered missing patron_id"))
	}
	at := time.Now().UTC()
	if pb.GetRegisteredAt() != nil {
		at = pb.GetRegisteredAt().AsTime().UTC()
	}
	srcVer, err := parseSourceVersion(msg)
	if err != nil {
		return err
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
	return h.Bus.Dispatch(ctx, domain.RegisterPatronStanding{PatronID: pb.GetPatronId(), RegisteredAt: at, SourceVersion: srcVer})
}

func (h PatronsEventsHandler) HandlePatronSuspended(msg *message.Message) error {
	env, err := parseEnvelope(msg, patronspub.TopicPatronSuspendedV1)
	if err != nil {
		return msgkit.Permanent(err)
	}
	var pb patronsevents.PatronSuspended
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("lending unmarshal patron_suspended: %w", err))
	}
	if pb.GetPatronId() == "" {
		return msgkit.Permanent(fmt.Errorf("lending patron_suspended missing patron_id"))
	}
	at := time.Now().UTC()
	if pb.GetSuspendedAt() != nil {
		at = pb.GetSuspendedAt().AsTime().UTC()
	}
	srcVer, err := parseSourceVersion(msg)
	if err != nil {
		return err
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
	return h.Bus.Dispatch(ctx, domain.SuspendPatronStanding{PatronID: pb.GetPatronId(), SuspendedAt: at, SourceVersion: srcVer})
}

func (h PatronsEventsHandler) HandlePatronReinstated(msg *message.Message) error {
	env, err := parseEnvelope(msg, patronspub.TopicPatronReinstatedV1)
	if err != nil {
		return msgkit.Permanent(err)
	}
	var pb patronsevents.PatronReinstated
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("lending unmarshal patron_reinstated: %w", err))
	}
	if pb.GetPatronId() == "" {
		return msgkit.Permanent(fmt.Errorf("lending patron_reinstated missing patron_id"))
	}
	at := time.Now().UTC()
	if pb.GetReinstatedAt() != nil {
		at = pb.GetReinstatedAt().AsTime().UTC()
	}
	srcVer, err := parseSourceVersion(msg)
	if err != nil {
		return err
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
	return h.Bus.Dispatch(ctx, domain.ReinstatePatronStanding{PatronID: pb.GetPatronId(), ReinstatedAt: at, SourceVersion: srcVer})
}

func (h PatronsEventsHandler) HandlePatronErased(msg *message.Message) error {
	env, err := parseEnvelope(msg, patronspub.TopicPatronErasedV1)
	if err != nil {
		return msgkit.Permanent(err)
	}
	var pb patronsevents.PatronErased
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("lending unmarshal patron_erased: %w", err))
	}
	if pb.GetPatronId() == "" {
		return msgkit.Permanent(fmt.Errorf("lending patron_erased missing patron_id"))
	}
	at := time.Now().UTC()
	if pb.GetErasedAt() != nil {
		at = pb.GetErasedAt().AsTime().UTC()
	}
	srcVer, err := parseSourceVersion(msg)
	if err != nil {
		return err
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{TraceID: env.TraceID, CausationID: env.EventID})
	return h.Bus.Dispatch(ctx, domain.ClosePatronStanding{PatronID: pb.GetPatronId(), ClosedAt: at, SourceVersion: srcVer})
}

func parseSourceVersion(msg *message.Message) (int64, error) {
	raw := msg.Metadata.Get(msgkit.SourceVersionHeader)
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, msgkit.Permanent(fmt.Errorf("invalid %s header %q", msgkit.SourceVersionHeader, raw))
	}
	return v, nil
}

func parseEnvelope(msg *message.Message, expectedType string) (cqrsmsg.Envelope, error) {
	env, err := cqrsmsg.ParseFromMap(msg.Metadata)
	if err != nil {
		return cqrsmsg.Envelope{}, fmt.Errorf("invalid envelope for %s: %w", expectedType, err)
	}
	if env.Type != expectedType {
		return cqrsmsg.Envelope{}, fmt.Errorf("unexpected type %q (expected %q)", env.Type, expectedType)
	}
	return env, nil
}
