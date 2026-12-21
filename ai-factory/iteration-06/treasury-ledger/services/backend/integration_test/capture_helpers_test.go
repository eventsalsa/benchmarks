//go:build integration

package integration_test

import (
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
)

// topicCapturePublisher records published payloads for one topic while forwarding to the next publisher.
type topicCapturePublisher struct {
	topic string
	mu    sync.Mutex
	next  message.Publisher
	msgs  [][]byte
}

func newTopicCapturePublisher(topic string) *topicCapturePublisher {
	return &topicCapturePublisher{topic: topic}
}

func (p *topicCapturePublisher) wrap(next message.Publisher) message.Publisher {
	p.mu.Lock()
	p.next = next
	p.mu.Unlock()
	return p
}

func (p *topicCapturePublisher) Publish(topic string, messages ...*message.Message) error {
	if topic == p.topic {
		p.mu.Lock()
		for _, msg := range messages {
			if msg != nil {
				p.msgs = append(p.msgs, append([]byte(nil), msg.Payload...))
			}
		}
		p.mu.Unlock()
	}
	p.mu.Lock()
	next := p.next
	p.mu.Unlock()
	return next.Publish(topic, messages...)
}

func (p *topicCapturePublisher) Close() error {
	p.mu.Lock()
	next := p.next
	p.mu.Unlock()
	return next.Close()
}

func (p *topicCapturePublisher) waitForPayload(t *testing.T, timeout time.Duration) []byte {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		p.mu.Lock()
		if len(p.msgs) > 0 {
			payload := append([]byte(nil), p.msgs[0]...)
			p.mu.Unlock()
			return payload
		}
		p.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for message published on topic %s", p.topic)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
