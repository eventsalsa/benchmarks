package bootstrap

import (
	"context"
	"encoding/json"
	"log/slog"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
)

func consumerPoisonHandler(pool *pgxpool.Pool, table string, logger *slog.Logger) consumer.PoisonHandler {
	return func(ctx context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
		reason := ""
		if cause != nil {
			reason = cause.Error()
		}
		for _, pe := range events {
			metaMap := map[string]any{
				"stream_type":    pe.StreamType,
				"stream_id":      pe.StreamID,
				"stream_version": pe.StreamVersion,
			}
			if pe.TraceID.Valid {
				metaMap["trace_id"] = pe.TraceID.String
			}
			if pe.CausationID.Valid {
				metaMap["causation_id"] = pe.CausationID.String
			}
			metaBytes, _ := json.Marshal(metaMap)
			_, err := pool.Exec(ctx, `
				INSERT INTO `+table+` (source, message_id, event_type, reason, payload, metadata)
				VALUES ($1, $2, $3, $4, $5, $6::text::jsonb)
			`, handlerName, pe.EventID.String(), pe.EventType, reason, pe.Payload, string(metaBytes))
			if err != nil {
				logger.Error("failed to persist consumer poison event", "table", table, "event_id", pe.EventID, "err", err)
				return err
			}
		}
		return nil
	}
}

type pgPoisonPublisher struct {
	pool   *pgxpool.Pool
	table  string
	logger *slog.Logger
}

func (p *pgPoisonPublisher) Publish(topic string, messages ...*message.Message) error {
	for _, msg := range messages {
		meta := msg.Metadata
		if meta == nil {
			meta = message.Metadata{}
		}
		metaBytes, err := json.Marshal(meta)
		if err != nil {
			metaBytes = []byte("{}")
		}
		reason := msg.Metadata.Get("reason")
		if reason == "" {
			reason = topic
		}
		// Pass metadata as string and cast to jsonb because pgx QueryExecModeExec encodes []byte as bytea.
		_, err = p.pool.Exec(context.Background(), `
			INSERT INTO `+p.table+` (source, message_id, event_type, reason, payload, metadata)
			VALUES ($1, $2, $3, $4, $5, $6::text::jsonb)
		`, topic, msg.UUID, msg.Metadata.Get("eventsalsa_type"), reason, msg.Payload, string(metaBytes))
		if err != nil {
			p.logger.Error("failed to persist broker poison message", "table", p.table, "msg_id", msg.UUID, "err", err)
			return err
		}
	}
	return nil
}

func (p *pgPoisonPublisher) Close() error { return nil }
