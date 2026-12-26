package messaging

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmNats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/nats-io/nats.go"

	ledgereventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v1"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

const (
	// StreamName is the JetStream stream retaining treasury integration and poison subjects.
	StreamName = "TREASURY_EVENTS"

	// TopicPoison is the durable dead-letter subject for unrecoverable broker messages.
	TopicPoison = "treasury.poison.v1"
)

// EnsureJetStream connects to NATS and provisions the TREASURY_EVENTS stream idempotently.
func EnsureJetStream(natsURL string) (*nats.Conn, nats.JetStreamContext, error) {
	nc, err := nats.Connect(natsURL, nats.Timeout(5*time.Second))
	if err != nil {
		return nil, nil, fmt.Errorf("connect nats: %w", err)
	}
	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, nil, fmt.Errorf("jetstream context: %w", err)
	}
	subjects := []string{
		transferseventsv1.TopicTransferSettled,
		ledgereventsv1.TopicNotificationRequested,
		TopicPoison,
	}
	if _, err := js.StreamInfo(StreamName); err != nil {
		if _, addErr := js.AddStream(&nats.StreamConfig{
			Name:      StreamName,
			Subjects:  subjects,
			Retention: nats.LimitsPolicy,
			Storage:   nats.FileStorage,
		}); addErr != nil {
			nc.Close()
			return nil, nil, fmt.Errorf("add jetstream stream %s: %w", StreamName, addErr)
		}
	}
	return nc, js, nil
}

// NewJetStreamPublisher creates a Watermill NATS JetStream publisher.
func NewJetStreamPublisher(natsURL string, logger watermill.LoggerAdapter) (*wmNats.Publisher, error) {
	pub, err := wmNats.NewPublisher(wmNats.PublisherConfig{
		URL:         natsURL,
		Marshaler:   &wmNats.NATSMarshaler{},
		NatsOptions: []nats.Option{nats.Timeout(5 * time.Second)},
		JetStream: wmNats.JetStreamConfig{
			AutoProvision: false,
			TrackMsgID:    true,
		},
	}, logger)
	if err != nil {
		return nil, fmt.Errorf("create nats publisher: %w", err)
	}
	return pub, nil
}
