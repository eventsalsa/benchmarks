package messaging

import (
	"context"
	"errors"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

type PoisonReplayer struct {
	store     *PoisonStore
	publisher message.Publisher
}

func NewPoisonReplayer(store *PoisonStore, publisher message.Publisher) *PoisonReplayer {
	return &PoisonReplayer{store: store, publisher: publisher}
}

func (r *PoisonReplayer) Replay(ctx context.Context, id string) (int, error) {
	if id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return 0, fmt.Errorf("invalid poison message id %q: %w", id, err)
		}
		replayed, err := r.replayOne(ctx, id, true)
		if err != nil {
			return 0, err
		}
		if replayed {
			return 1, nil
		}
		return 0, nil
	}
	ids, err := r.store.pendingIDs(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, poisonID := range ids {
		replayed, err := r.replayOne(ctx, poisonID, false)
		if err != nil {
			return count, err
		}
		if replayed {
			count++
		}
	}
	return count, nil
}

func (r *PoisonReplayer) replayOne(ctx context.Context, id string, requireReplayable bool) (bool, error) {
	replayed := false
	err := cqrspostgres.InTx(ctx, r.store.pool, func(ctx context.Context, tx pgx.Tx) error {
		row, err := scanPoisonMessage(tx.QueryRow(ctx, `
			SELECT id::text, topic, message_uuid, metadata, payload, status, replay_count, created_at, replayed_at
			FROM consultation.poison_messages
			WHERE id = $1::uuid AND status = $2
			FOR UPDATE`, id, PoisonStatusPending))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		topic := row.Metadata[middleware.PoisonedTopicKey]
		if topic != events.PatientRegisteredTopic && topic != events.PatientErasedTopic {
			if requireReplayable {
				return fmt.Errorf("poison message %s has no supported original contract topic", id)
			}
			return nil
		}
		msg := message.NewMessage(row.MessageUUID, append([]byte(nil), row.Payload...))
		for key, value := range row.Metadata {
			switch key {
			case middleware.ReasonForPoisonedKey, middleware.PoisonedTopicKey, middleware.PoisonedHandlerKey, middleware.PoisonedSubscriberKey:
				continue
			default:
				msg.Metadata.Set(key, value)
			}
		}
		if err := r.publisher.Publish(topic, msg); err != nil {
			return fmt.Errorf("replay poison message %s: %w", id, err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE consultation.poison_messages
			SET status = $2, replay_count = replay_count + 1, replayed_at = NOW()
			WHERE id = $1::uuid`, id, PoisonStatusReplayed); err != nil {
			return err
		}
		replayed = true
		return nil
	})
	return replayed, err
}
