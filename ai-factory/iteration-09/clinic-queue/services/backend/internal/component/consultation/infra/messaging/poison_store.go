package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	PoisonStatusPending  = "pending"
	PoisonStatusReplayed = "replayed"
)

type PoisonMessage struct {
	ID          string            `json:"id"`
	Topic       string            `json:"topic"`
	MessageUUID string            `json:"messageUuid"`
	Metadata    map[string]string `json:"metadata"`
	Payload     []byte            `json:"payload"`
	Status      string            `json:"status"`
	ReplayCount int               `json:"replayCount"`
	CreatedAt   time.Time         `json:"createdAt"`
	ReplayedAt  *time.Time        `json:"replayedAt,omitempty"`
}

type PoisonStore struct {
	pool *pgxpool.Pool
}

func NewPoisonStore(pool *pgxpool.Pool) *PoisonStore {
	return &PoisonStore{pool: pool}
}

func (s *PoisonStore) Publish(topic string, messages ...*message.Message) error {
	if topic != PoisonTopic {
		return fmt.Errorf("poison store only accepts topic %q", PoisonTopic)
	}
	if len(messages) == 0 {
		return nil
	}
	baseCtx := context.Background()
	for _, msg := range messages {
		if msg != nil && msg.Context() != nil {
			baseCtx = msg.Context()
			break
		}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(baseCtx), 5*time.Second)
	defer cancel()
	return cqrspostgres.InTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		for _, msg := range messages {
			if msg == nil {
				continue
			}
			metadata, err := json.Marshal(msg.Metadata)
			if err != nil {
				return fmt.Errorf("marshal poison metadata: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO consultation.poison_messages
					(id, topic, message_uuid, metadata, payload, status, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, NOW())`,
				uuid.NewString(), topic, msg.UUID, metadata, []byte(msg.Payload), PoisonStatusPending); err != nil {
				return fmt.Errorf("insert poison message: %w", err)
			}
		}
		return nil
	})
}

func (s *PoisonStore) List(ctx context.Context, limit int) ([]PoisonMessage, error) {
	if limit <= 0 {
		limit = 100
	}
	items := make([]PoisonMessage, 0)
	err := cqrspostgres.InReadTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, topic, message_uuid, metadata, payload, status, replay_count, created_at, replayed_at
			FROM consultation.poison_messages
			ORDER BY created_at, id
			LIMIT $1`, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item, err := scanPoisonMessage(rows)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (s *PoisonStore) pendingIDs(ctx context.Context) ([]string, error) {
	ids := make([]string, 0)
	err := cqrspostgres.InReadTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text FROM consultation.poison_messages
			WHERE status = $1
			ORDER BY created_at, id`, PoisonStatusPending)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPoisonMessage(row rowScanner) (PoisonMessage, error) {
	var (
		item       PoisonMessage
		metadata   []byte
		replayedAt pgtype.Timestamptz
	)
	if err := row.Scan(
		&item.ID, &item.Topic, &item.MessageUUID, &metadata, &item.Payload,
		&item.Status, &item.ReplayCount, &item.CreatedAt, &replayedAt,
	); err != nil {
		return PoisonMessage{}, err
	}
	if err := json.Unmarshal(metadata, &item.Metadata); err != nil {
		return PoisonMessage{}, fmt.Errorf("unmarshal poison metadata: %w", err)
	}
	if replayedAt.Valid {
		value := replayedAt.Time
		item.ReplayedAt = &value
	}
	return item, nil
}

type PoisonPublisher struct {
	store  *PoisonStore
	mirror message.Publisher
}

func NewPoisonPublisher(store *PoisonStore, mirror message.Publisher) *PoisonPublisher {
	return &PoisonPublisher{store: store, mirror: mirror}
}

func (p *PoisonPublisher) Publish(topic string, messages ...*message.Message) error {
	if err := p.store.Publish(topic, messages...); err != nil {
		return err
	}
	if p.mirror != nil {
		return p.mirror.Publish(topic, messages...)
	}
	return nil
}

func (p *PoisonPublisher) Close() error {
	return nil
}
