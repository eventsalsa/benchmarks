package bootstrap

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	ledgereventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v1"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

var rawPoisonNamespace = uuid.MustParse("8b7d4e21-3f5c-4a62-9e1d-0c7f2a8b9d10")

// rawFallbackUnmarshaler wraps wmnats.JSONMarshaler so malformed or non-JSON
// raw broker payloads are preserved as raw bytes and handed to the outermost
// Durable DLQ middleware instead of being silently dropped by the transport.
type rawFallbackUnmarshaler struct {
	inner wmnats.JSONMarshaler
}

func (u rawFallbackUnmarshaler) Unmarshal(natsMsg *nats.Msg) (*message.Message, error) {
	msg, err := u.inner.Unmarshal(natsMsg)
	if err == nil && msg != nil {
		return msg, nil
	}
	raw := append([]byte(nil), natsMsg.Data...)
	msgID := ""
	if natsMsg.Header != nil {
		msgID = strings.TrimSpace(natsMsg.Header.Get(nats.MsgIdHdr))
	}
	if msgID == "" {
		msgID = uuid.NewSHA1(rawPoisonNamespace, raw).String()
	}
	fallback := message.NewMessage(msgID, raw)
	if err != nil {
		fallback.Metadata.Set("raw_decode_error", err.Error())
	} else {
		fallback.Metadata.Set("raw_decode_error", "empty decoded message")
	}
	return fallback, nil
}

const (
	// IntegrationStreamName is the JetStream stream storing cross-context integration contracts.
	IntegrationStreamName = "TREASURY_INTEGRATION"
)

// EnsureJetStreamStream creates or verifies the JetStream stream covering all
// cross-context integration topics.
func EnsureJetStreamStream(natsURL string) error {
	nc, err := nats.Connect(natsURL, nats.Timeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		return fmt.Errorf("jetstream context: %w", err)
	}

	subjects := []string{
		transferseventsv1.TopicTransferSettled,
		transferseventsv1.TopicTransferReversed,
		ledgereventsv1.TopicJournalEntryPosted,
		ledgereventsv1.TopicJournalEntryReversed,
	}
	info, err := js.StreamInfo(IntegrationStreamName)
	if err == nil && info != nil {
		// Upgrade existing stream additively if Release 2 subjects are absent.
		existing := make(map[string]struct{}, len(info.Config.Subjects))
		for _, s := range info.Config.Subjects {
			existing[s] = struct{}{}
		}
		updated := false
		for _, s := range subjects {
			if _, ok := existing[s]; !ok {
				info.Config.Subjects = append(info.Config.Subjects, s)
				updated = true
			}
		}
		if updated {
			if _, updErr := js.UpdateStream(&info.Config); updErr != nil {
				return fmt.Errorf("update jetstream stream %s: %w", IntegrationStreamName, updErr)
			}
		}
		return nil
	}
	_, err = js.AddStream(&nats.StreamConfig{
		Name:      IntegrationStreamName,
		Subjects:  subjects,
		Retention: nats.LimitsPolicy,
		Storage:   nats.FileStorage,
		MaxAge:    7 * 24 * time.Hour,
	})
	if err != nil {
		return fmt.Errorf("create jetstream stream %s: %w", IntegrationStreamName, err)
	}
	return nil
}

// NewNATSPublisher creates a Watermill NATS JetStream publisher with MsgId deduplication.
func NewNATSPublisher(natsURL string, logger *slog.Logger) (message.Publisher, error) {
	wmLogger := watermill.NewSlogLogger(logger)
	pub, err := wmnats.NewPublisher(wmnats.PublisherConfig{
		URL:       natsURL,
		Marshaler: &wmnats.JSONMarshaler{},
		JetStream: wmnats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
			TrackMsgID:    true,
		},
	}, wmLogger)
	if err != nil {
		return nil, fmt.Errorf("create nats publisher: %w", err)
	}
	return pub, nil
}

// NewNATSSubscriber creates a Watermill NATS JetStream subscriber with a unique
// durable subscription name derived from durablePrefix and topic.
func NewNATSSubscriber(natsURL, durablePrefix string, logger *slog.Logger) (message.Subscriber, error) {
	wmLogger := watermill.NewSlogLogger(logger)
	sub, err := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL:              natsURL,
		Unmarshaler:      rawFallbackUnmarshaler{},
		QueueGroupPrefix: durablePrefix,
		AckWaitTimeout:   30 * time.Second,
		JetStream: wmnats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
			TrackMsgID:    true,
			DurablePrefix: durablePrefix,
			DurableCalculator: func(prefix, topic string) string {
				sanitized := strings.NewReplacer(".", "_", ">", "all", "*", "any").Replace(topic)
				return prefix + "_" + sanitized
			},
			SubscribeOptions: []nats.SubOpt{
				nats.DeliverAll(),
				nats.AckExplicit(),
			},
		},
	}, wmLogger)
	if err != nil {
		return nil, fmt.Errorf("create nats subscriber (%s): %w", durablePrefix, err)
	}
	return sub, nil
}
