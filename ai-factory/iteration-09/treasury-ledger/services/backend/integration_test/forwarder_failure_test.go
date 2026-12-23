//go:build integration

package integration_test

import (
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"

	"example.com/treasury-ledger/internal/bootstrap"
)

type failingTopicPublisher struct {
	inner    message.Publisher
	fail     atomic.Bool
	attempts atomic.Int32
}

func (p *failingTopicPublisher) Publish(topic string, messages ...*message.Message) error {
	p.attempts.Add(1)
	if p.fail.Load() {
		return errors.New("injected topic publish failure")
	}
	return p.inner.Publish(topic, messages...)
}

func (p *failingTopicPublisher) Close() error {
	return p.inner.Close()
}

func TestOutboxForwarderPublishFailureRetainsOutboxRow(t *testing.T) {
	var publisher *failingTopicPublisher
	env := startTestEnv(t, func(hooks *bootstrap.Hooks, _ *bootstrap.Config) {
		hooks.TopicPublisher = func(inner message.Publisher) message.Publisher {
			publisher = &failingTopicPublisher{inner: inner}
			publisher.fail.Store(true)
			return publisher
		}
	})

	status, created, body := env.createTransfer(customerAToken, 8800)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}

	waitFor(t, 15*time.Second, "outbox fanout rows committed", func() bool {
		var count int
		if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM transfers.outbox_messages`).Scan(&count); err != nil {
			return false
		}
		return count == 3
	})
	waitFor(t, 15*time.Second, "forwarder publish attempt", func() bool {
		return publisher != nil && publisher.attempts.Load() > 0
	})
	time.Sleep(300 * time.Millisecond)

	var offset int64
	if err := env.pool.QueryRow(env.ctx, `
		SELECT COALESCE(MAX(offset_acked), 0)
		FROM transfers.outbox_offsets
		WHERE consumer_group = 'transfers.outbox_forwarder'
	`).Scan(&offset); err != nil {
		t.Fatalf("select outbox offset: %v", err)
	}
	if offset != 0 {
		t.Fatalf("outbox offset advanced to %d while destination publishes failed", offset)
	}
	var outboxCount, poisonCount, postingCount int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT (SELECT COUNT(*) FROM transfers.outbox_messages),
		       (SELECT COUNT(*) FROM messaging.messages_treasury_poison_v1),
		       (SELECT COUNT(*) FROM ledger.ledger_postings WHERE transfer_id = $1)
	`, created.TransferID).Scan(&outboxCount, &poisonCount, &postingCount); err != nil {
		t.Fatalf("select failed relay state: %v", err)
	}
	if outboxCount != 3 {
		t.Fatalf("outbox rows retained after publish failure = %d, want 3", outboxCount)
	}
	if poisonCount != 0 {
		t.Fatalf("outbox forwarder wrote %d dead-letter rows; relay failures must remain in outbox", poisonCount)
	}
	if postingCount != 0 {
		t.Fatalf("ledger posted before outbox relay succeeded: %d", postingCount)
	}
	if got := len(env.notifier.notificationsSnapshot()); got != 0 {
		t.Fatalf("notifications delivered before outbox relay succeeded: %d", got)
	}

	publisher.fail.Store(false)
	waitFor(t, 15*time.Second, "ledger posting after publish recovery", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})
	waitFor(t, 15*time.Second, "notification after publish recovery", func() bool {
		return len(env.notifier.notificationsSnapshot()) == 1
	})
	waitFor(t, 10*time.Second, "outbox offset after publish recovery", func() bool {
		var acked int64
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COALESCE(MAX(offset_acked), 0)
			FROM transfers.outbox_offsets
			WHERE consumer_group = 'transfers.outbox_forwarder'
		`).Scan(&acked); err != nil {
			return false
		}
		return acked > 0
	})
	if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM messaging.messages_treasury_poison_v1`).Scan(&poisonCount); err != nil {
		t.Fatalf("count poison rows after recovery: %v", err)
	}
	if poisonCount != 0 {
		t.Fatalf("poison rows after successful relay = %d, want 0", poisonCount)
	}
}
