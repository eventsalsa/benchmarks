//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"example.com/treasury-ledger/internal/bootstrap"
	ledgercommands "example.com/treasury-ledger/internal/component/ledger/public/commands/v1"
	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	contractsv1 "example.com/treasury-ledger/internal/component/transfers/public/events/v1"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestLedgerFailureDoesNotRollbackNotificationTrigger(t *testing.T) {
	env := startTestEnv(t, func(hooks *bootstrap.Hooks, _ *bootstrap.Config) {
		hooks.CommandMiddlewares = append(hooks.CommandMiddlewares, func(next command.UntypedFunc) command.UntypedFunc {
			return func(ctx context.Context, cmd any) error {
				if _, ok := cmd.(ledgercommands.PostSettlement); ok {
					return failure.Permanent(errors.New("simulated ledger outage"))
				}
				return next(ctx, cmd)
			}
		})
	})

	status, created, body := env.createTransfer(customerAToken, 6700)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}

	waitFor(t, 15*time.Second, "customer notification despite ledger failure", func() bool {
		return len(env.notifier.notificationsSnapshot()) == 1
	})
	waitFor(t, 15*time.Second, "ledger failure poison message", func() bool {
		var count int
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COUNT(*) FROM messaging.messages_treasury_poison_v1
		`).Scan(&count); err != nil {
			return false
		}
		return count >= 1
	})
	waitFor(t, 10*time.Second, "notification trigger acknowledged", func() bool {
		var offset int64
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COALESCE(MAX(offset_acked), 0)
			FROM messaging.offsets_transfers_notifications_settlement_requested_v1
		`).Scan(&offset); err != nil {
			return false
		}
		return offset >= 1
	})

	code, _, postingBody := env.getLedgerPosting(ledgerToken, created.TransferID)
	if code != http.StatusNotFound {
		t.Fatalf("posting after ledger failure status = %d body=%s", code, postingBody)
	}
	var ledgerEvents, ledgerPostings int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT (SELECT COUNT(*) FROM ledger.events WHERE stream_id = $1),
		       (SELECT COUNT(*) FROM ledger.ledger_postings WHERE transfer_id = $1)
	`, created.TransferID).Scan(&ledgerEvents, &ledgerPostings); err != nil {
		t.Fatalf("ledger counts: %v", err)
	}
	if ledgerEvents != 0 || ledgerPostings != 0 {
		t.Fatalf("ledger state after failure events=%d postings=%d, want 0/0", ledgerEvents, ledgerPostings)
	}
	var (
		poisonPayload  []byte
		poisonMetadata []byte
		poisonUUID     string
	)
	if err := env.pool.QueryRow(env.ctx, `
		SELECT payload, metadata, "uuid"
		FROM messaging.messages_treasury_poison_v1
		ORDER BY "offset" DESC
		LIMIT 1
	`).Scan(&poisonPayload, &poisonMetadata, &poisonUUID); err != nil {
		t.Fatalf("select ledger poison message: %v", err)
	}
	if len(poisonPayload) != 0 {
		t.Fatalf("ledger poison dead-letter payload must be empty, got %d bytes", len(poisonPayload))
	}
	if poisonUUID == "" {
		t.Fatal("ledger poison dead-letter message lost its identifier")
	}
	var ledgerPoisonMetadata map[string]string
	if err := json.Unmarshal(poisonMetadata, &ledgerPoisonMetadata); err != nil {
		t.Fatalf("decode ledger poison metadata: %v", err)
	}
	assertPoisonMetadata(t, ledgerPoisonMetadata, created.TransferID)
	metadataBytes, err := json.Marshal(ledgerPoisonMetadata)
	if err != nil {
		t.Fatalf("marshal ledger poison metadata: %v", err)
	}
	ensureNoPlaintext(t, metadataBytes, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
}

func TestLedgerDuplicateContractNoop(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 7000)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}
	waitFor(t, 15*time.Second, "initial ledger posting", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})

	contract := &contractsv1.TransferSettled{
		TransferId:      created.TransferID,
		DebitAccountId:  "customer_funds:" + customerAID,
		CreditAccountId: "settlement_clearing:USD",
		AmountMinor:     7000,
		Currency:        "USD",
		SettledAt:       timestamppb.New(occurredAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		t.Fatalf("marshal contract: %v", err)
	}
	envelope := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        transferspublic.TopicTransferSettledV1,
		BC:          "transfers",
		ContentType: messaging.ContentTypeProtobuf,
		Encryption:  messaging.EncryptionNone,
	}
	msg := message.NewMessage("duplicate-contract-message", payload)
	if err := envelope.ApplyToMap(map[string]string(msg.Metadata)); err != nil {
		t.Fatalf("apply envelope: %v", err)
	}
	publisher, err := transfermessaging.NewTopicPublisher(env.pool, "messaging", watermill.NopLogger{})
	if err != nil {
		t.Fatalf("create publisher: %v", err)
	}
	defer func() { _ = publisher.Close() }()
	if err := publisher.Publish(transferspublic.TopicTransferSettledV1, msg); err != nil {
		t.Fatalf("publish duplicate contract: %v", err)
	}
	waitFor(t, 10*time.Second, "duplicate contract consumed", func() bool {
		var offset int64
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COALESCE(MAX(offset_acked), 0) FROM messaging.offsets_transfers_integration_transfer_settled_v1
		`).Scan(&offset); err != nil {
			return false
		}
		return offset >= 2
	})
	var ledgerEvents, postings int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT (SELECT COUNT(*) FROM ledger.events WHERE stream_id = $1),
		       (SELECT COUNT(*) FROM ledger.ledger_postings WHERE transfer_id = $1)
	`, created.TransferID).Scan(&ledgerEvents, &postings); err != nil {
		t.Fatalf("ledger counts: %v", err)
	}
	if ledgerEvents != 1 || postings != 1 {
		t.Fatalf("ledger duplicate changed state: events=%d postings=%d", ledgerEvents, postings)
	}
	_, debitBalances, _ := env.getBalances(ledgerToken, "customer_funds:"+customerAID)
	if len(debitBalances) != 1 || debitBalances[0].BalanceMinor != 7000 {
		t.Fatalf("duplicate contract changed balances: %+v", debitBalances)
	}
}

func TestLedgerMalformedTransferIDRejectedPermanently(t *testing.T) {
	env := startTestEnv(t, nil)

	settledAt := time.Now().UTC().Truncate(time.Second)
	malformedTransferIDs := []string{
		"",
		"   ",
		"not-a-uuid",
		"AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA",
	}

	publisher, err := transfermessaging.NewTopicPublisher(env.pool, "messaging", watermill.NopLogger{})
	if err != nil {
		t.Fatalf("create publisher: %v", err)
	}
	defer func() { _ = publisher.Close() }()
	for i, transferID := range malformedTransferIDs {
		contract := &contractsv1.TransferSettled{
			TransferId:      transferID,
			DebitAccountId:  "customer_funds:" + customerAID,
			CreditAccountId: "settlement_clearing:USD",
			AmountMinor:     1234,
			Currency:        "USD",
			SettledAt:       timestamppb.New(settledAt),
		}
		payload, err := proto.Marshal(contract)
		if err != nil {
			t.Fatalf("marshal malformed contract %d: %v", i, err)
		}
		msg := message.NewMessage(uuid.NewString(), payload)
		envelope := messaging.Envelope{
			Kind:        messaging.KindEvent,
			Scope:       messaging.ScopeContract,
			Type:        transferspublic.TopicTransferSettledV1,
			BC:          "transfers",
			ContentType: messaging.ContentTypeProtobuf,
			TraceID:     "malformed-trace-" + strconv.Itoa(i),
			CausationID: "malformed-causation-" + strconv.Itoa(i),
			EventID:     "malformed-event-" + strconv.Itoa(i),
			Encryption:  messaging.EncryptionNone,
		}
		if err := envelope.ApplyToMap(map[string]string(msg.Metadata)); err != nil {
			t.Fatalf("apply malformed envelope %d: %v", i, err)
		}
		if err := publisher.Publish(transferspublic.TopicTransferSettledV1, msg); err != nil {
			t.Fatalf("publish malformed contract %d: %v", i, err)
		}
	}

	waitFor(t, 15*time.Second, "malformed contracts dead-lettered", func() bool {
		var poisonCount int
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COUNT(*) FROM messaging.messages_treasury_poison_v1
		`).Scan(&poisonCount); err != nil {
			return false
		}
		if poisonCount < len(malformedTransferIDs) {
			return false
		}
		var offset int64
		if err := env.pool.QueryRow(env.ctx, `
			SELECT COALESCE(MAX(offset_acked), 0)
			FROM messaging.offsets_transfers_integration_transfer_settled_v1
		`).Scan(&offset); err != nil {
			return false
		}
		return offset >= int64(len(malformedTransferIDs))
	})

	var poisonCount int
	if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM messaging.messages_treasury_poison_v1`).Scan(&poisonCount); err != nil {
		t.Fatalf("count malformed poison rows: %v", err)
	}
	if poisonCount != len(malformedTransferIDs) {
		t.Fatalf("malformed poison rows = %d, want %d", poisonCount, len(malformedTransferIDs))
	}
	rows, err := env.pool.Query(env.ctx, `
		SELECT payload, metadata::text FROM messaging.messages_treasury_poison_v1 ORDER BY "offset"
	`)
	if err != nil {
		t.Fatalf("select malformed poison rows: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var payload []byte
		var metadataText string
		if err := rows.Scan(&payload, &metadataText); err != nil {
			t.Fatalf("scan malformed poison row: %v", err)
		}
		if len(payload) != 0 {
			t.Fatalf("malformed contract poison payload must be empty, got %d bytes", len(payload))
		}
		var metadata map[string]string
		if err := json.Unmarshal([]byte(metadataText), &metadata); err != nil {
			t.Fatalf("decode malformed poison metadata: %v", err)
		}
		if metadata["handler_poisoned"] != "ledger_transfer_settled" {
			t.Fatalf("malformed poison handler = %q, want ledger_transfer_settled", metadata["handler_poisoned"])
		}
		if !strings.Contains(metadata["reason_poisoned"], "canonical UUID") {
			t.Fatalf("malformed poison reason = %q, want canonical UUID refusal", metadata["reason_poisoned"])
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate malformed poison rows: %v", err)
	}

	var ledgerEvents, postings, balances int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT (SELECT COUNT(*) FROM ledger.events),
		       (SELECT COUNT(*) FROM ledger.ledger_postings),
		       (SELECT COUNT(*) FROM ledger.account_balances)
	`).Scan(&ledgerEvents, &postings, &balances); err != nil {
		t.Fatalf("count ledger state after malformed contracts: %v", err)
	}
	if ledgerEvents != 0 || postings != 0 || balances != 0 {
		t.Fatalf("malformed contracts changed ledger state: events=%d postings=%d balances=%d", ledgerEvents, postings, balances)
	}
}
