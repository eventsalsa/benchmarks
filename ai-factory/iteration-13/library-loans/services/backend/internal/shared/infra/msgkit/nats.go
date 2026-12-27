package msgkit

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmNats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/nats-io/nats.go"
)

// DefaultStreamSubjects lists all cross-context integration subjects owned by library-loans.
var DefaultStreamSubjects = []string{
	"patrons.integration.>",
	"catalog.integration.>",
	"lending.integration.>",
}

// ConnectNATS opens a NATS connection with sane reconnect tuning.
func ConnectNATS(url string) (*nats.Conn, error) {
	return nats.Connect(url,
		nats.MaxReconnects(-1),
		nats.ReconnectWait(500*time.Millisecond),
		nats.Timeout(5*time.Second),
	)
}

// EnsureJetStreamStream creates or updates the JetStream stream covering integration subjects.
func EnsureJetStreamStream(conn *nats.Conn, streamName string) (nats.JetStreamContext, error) {
	js, err := conn.JetStream()
	if err != nil {
		return nil, fmt.Errorf("init jetstream context: %w", err)
	}
	cfg := &nats.StreamConfig{
		Name:      streamName,
		Subjects:  DefaultStreamSubjects,
		Retention: nats.LimitsPolicy,
		Storage:   nats.FileStorage,
		MaxAge:    7 * 24 * time.Hour,
	}
	info, err := js.StreamInfo(streamName)
	if errors.Is(err, nats.ErrStreamNotFound) {
		if _, addErr := js.AddStream(cfg); addErr != nil {
			return nil, fmt.Errorf("create jetstream stream %q: %w", streamName, addErr)
		}
		return js, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect jetstream stream %q: %w", streamName, err)
	}
	// Keep existing subjects while ensuring defaults exist.
	seen := make(map[string]bool, len(info.Config.Subjects))
	merged := append([]string{}, info.Config.Subjects...)
	for _, s := range merged {
		seen[s] = true
	}
	changed := false
	for _, s := range DefaultStreamSubjects {
		if !seen[s] {
			merged = append(merged, s)
			changed = true
		}
	}
	if changed {
		updated := info.Config
		updated.Subjects = merged
		if _, updErr := js.UpdateStream(&updated); updErr != nil {
			return nil, fmt.Errorf("update jetstream stream %q: %w", streamName, updErr)
		}
	}
	return js, nil
}

// NewJetStreamPublisher builds a Watermill JetStream publisher sharing conn.
func NewJetStreamPublisher(conn *nats.Conn, logger watermill.LoggerAdapter) (*wmNats.Publisher, error) {
	return wmNats.NewPublisherWithNatsConn(conn, wmNats.PublisherPublishConfig{
		Marshaler:         &wmNats.NATSMarshaler{},
		SubjectCalculator: wmNats.DefaultSubjectCalculator,
		JetStream: wmNats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
			TrackMsgID:    true,
		},
	}, logger)
}

// NewJetStreamSubscriber builds an independent durable JetStream subscriber for consumerGroup.
func NewJetStreamSubscriber(
	conn *nats.Conn,
	consumerGroup string,
	logger watermill.LoggerAdapter,
) (*wmNats.Subscriber, error) {
	return wmNats.NewSubscriberWithNatsConn(conn, wmNats.SubscriberSubscriptionConfig{
		Unmarshaler:       &wmNats.NATSMarshaler{},
		QueueGroupPrefix:  consumerGroup,
		AckWaitTimeout:    10 * time.Second,
		CloseTimeout:      5 * time.Second,
		SubscribeTimeout:  10 * time.Second,
		SubscribersCount:  1,
		NakDelay:          wmNats.NewStaticDelay(100 * time.Millisecond),
		SubjectCalculator: wmNats.DefaultSubjectCalculator,
		JetStream: wmNats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
			DurablePrefix: consumerGroup,
			DurableCalculator: func(prefix, topic string) string {
				repl := strings.NewReplacer(".", "_", ">", "all", "*", "any")
				return prefix + "__" + repl.Replace(topic)
			},
			SubscribeOptions: []nats.SubOpt{
				nats.DeliverAll(),
				nats.ManualAck(),
				nats.AckExplicit(),
			},
		},
	}, logger)
}
