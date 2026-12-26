package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OutboxForwarder relays committed reception.outbox_messages rows to NATS JetStream.
type OutboxForwarder struct {
	pool          *pgxpool.Pool
	publisher     message.Publisher
	consumerGroup string
	logger        *slog.Logger
	pollInterval  time.Duration
}

// NewOutboxForwarder constructs an OutboxForwarder for reception.
func NewOutboxForwarder(pool *pgxpool.Pool, publisher message.Publisher, logger *slog.Logger) *OutboxForwarder {
	return &OutboxForwarder{
		pool:          pool,
		publisher:     publisher,
		consumerGroup: "reception.outbox_forwarder",
		logger:        logger,
		pollInterval:  100 * time.Millisecond,
	}
}

// Run polls and forwards pending outbox messages until ctx is cancelled.
func (f *OutboxForwarder) Run(ctx context.Context) error {
	if _, err := f.pool.Exec(ctx, `
		INSERT INTO reception.outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id)
		VALUES ($1, 0, '0')
		ON CONFLICT (consumer_group) DO NOTHING
	`, f.consumerGroup); err != nil {
		return fmt.Errorf("init reception outbox offset: %w", err)
	}

	ticker := time.NewTicker(f.pollInterval)
	defer ticker.Stop()

	for {
		if err := f.flushOnce(ctx); err != nil && ctx.Err() == nil {
			f.logger.Error("reception outbox forward failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (f *OutboxForwarder) flushOnce(ctx context.Context) error {
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		lastOffset int64
		lastTxID   string
	)
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(offset_acked, 0), last_processed_transaction_id::text
		FROM reception.outbox_offsets
		WHERE consumer_group = $1
		FOR UPDATE
	`, f.consumerGroup).Scan(&lastOffset, &lastTxID); err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `
		SELECT "offset", "uuid", "payload", "metadata"::text, "transaction_id"::text
		FROM reception.outbox_messages
		WHERE (
			(transaction_id = $1::xid8 AND "offset" > $2)
			OR transaction_id > $1::xid8
		)
		AND transaction_id < pg_snapshot_xmin(pg_current_snapshot())
		ORDER BY transaction_id ASC, "offset" ASC
		LIMIT 50
	`, lastTxID, lastOffset)
	if err != nil {
		return err
	}
	type item struct {
		offset  int64
		uuid    string
		payload []byte
		metaRaw string
		txID    string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.offset, &it.uuid, &it.payload, &it.metaRaw, &it.txID); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(items) == 0 {
		return tx.Commit(ctx)
	}

	for _, it := range items {
		meta := make(message.Metadata)
		if err := json.Unmarshal([]byte(it.metaRaw), &meta); err != nil {
			return fmt.Errorf("reception outbox unmarshal metadata %s: %w", it.uuid, err)
		}
		topic := meta["target_topic"]
		if topic == "" {
			return fmt.Errorf("reception outbox message %s missing target_topic", it.uuid)
		}
		msg := message.NewMessage(it.uuid, it.payload)
		msg.Metadata = meta
		if err := f.publisher.Publish(topic, msg); err != nil {
			return fmt.Errorf("reception outbox publish %s to %s: %w", it.uuid, topic, err)
		}
		lastOffset = it.offset
		lastTxID = it.txID
	}

	if _, err := tx.Exec(ctx, `
		UPDATE reception.outbox_offsets
		SET offset_acked = $2, last_processed_transaction_id = $3::xid8
		WHERE consumer_group = $1
	`, f.consumerGroup, lastOffset, lastTxID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var _ = pgx.Tx(nil)
