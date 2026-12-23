//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	"example.com/treasury-ledger/internal/bootstrap"
	compliancecommands "example.com/treasury-ledger/internal/component/compliance/public/commands/v1"
	contractsv2 "example.com/treasury-ledger/internal/component/transfers/public/events/v2"
)

func TestComplianceFailureDoesNotBlockLedgerOrNotification(t *testing.T) {
	env := startTestEnv(t, func(hooks *bootstrap.Hooks, _ *bootstrap.Config) {
		hooks.CommandMiddlewares = append(hooks.CommandMiddlewares, func(next command.UntypedFunc) command.UntypedFunc {
			return func(ctx context.Context, cmd any) error {
				if _, ok := cmd.(compliancecommands.RequestComplianceReview); ok {
					return failure.Permanent(errors.New("simulated compliance outage"))
				}
				return next(ctx, cmd)
			}
		})
	})
	status, created, body := env.createTransfer(customerAToken, 2_000_000)
	if status != http.StatusCreated {
		t.Fatalf("create high-value transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled-compliance-failure", "transfer.settled", "prov-ref-cf", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}

	waitFor(t, 15*time.Second, "ledger posting despite compliance failure", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})
	waitFor(t, 15*time.Second, "notification despite compliance failure", func() bool {
		return len(env.notifier.notificationsSnapshot()) == 1
	})
	waitFor(t, 15*time.Second, "compliance poison message", func() bool {
		var count int
		if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM messaging.messages_treasury_poison_v1`).Scan(&count); err != nil {
			return false
		}
		return count >= 1
	})
	waitFor(t, 10*time.Second, "compliance v2 message acknowledged after poison", func() bool {
		return complianceV2Offset(env) >= 1
	})
	assertComplianceEventCounts(t, env, created.TransferID, 0)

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
		t.Fatalf("select compliance poison message: %v", err)
	}
	if len(poisonPayload) != 0 {
		t.Fatalf("compliance poison payload must be empty, got %d bytes", len(poisonPayload))
	}
	if poisonUUID == "" {
		t.Fatal("compliance poison message lost its identifier")
	}
	var metadata map[string]string
	if err := json.Unmarshal(poisonMetadata, &metadata); err != nil {
		t.Fatalf("decode compliance poison metadata: %v", err)
	}
	assertPoisonMetadata(t, metadata, created.TransferID)
	if metadata["handler_poisoned"] != "compliance_transfer_settled" {
		t.Fatalf("compliance poison handler = %q, want compliance_transfer_settled", metadata["handler_poisoned"])
	}
	metadataBytes, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal compliance poison metadata: %v", err)
	}
	ensureNoPlaintext(t, metadataBytes, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
}

func TestMalformedV2SettlementContractDeadLettered(t *testing.T) {
	env := startTestEnv(t, nil)
	transferID := uuid.NewString()
	publishStandaloneV2Contract(t, env, &contractsv2.TransferSettled{
		TransferId:        transferID,
		CustomerId:        "not-a-uuid",
		DebitAccount:      "customer_funds:" + customerAID,
		CreditAccount:     "settlement_clearing:USD",
		AmountMinor:       2_000_000,
		Currency:          "USD",
		ProviderReference: "prov-ref-malformed",
		ProviderEventId:   "evt-malformed",
		SettledAt:         timestamppb.New(time.Now().UTC().Truncate(time.Second)),
	})
	waitFor(t, 15*time.Second, "malformed v2 contract poisoned", func() bool {
		var count int
		if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM messaging.messages_treasury_poison_v1`).Scan(&count); err != nil {
			return false
		}
		return count >= 1
	})
	waitFor(t, 10*time.Second, "malformed v2 message acknowledged", func() bool {
		return complianceV2Offset(env) >= 1
	})
	assertComplianceEventCounts(t, env, transferID, 0)

	var payload []byte
	var metadataText string
	if err := env.pool.QueryRow(env.ctx, `
		SELECT payload, metadata::text
		FROM messaging.messages_treasury_poison_v1
		ORDER BY "offset" DESC
		LIMIT 1
	`).Scan(&payload, &metadataText); err != nil {
		t.Fatalf("select malformed v2 poison: %v", err)
	}
	if len(payload) != 0 {
		t.Fatalf("malformed v2 poison payload must be empty, got %d bytes", len(payload))
	}
	var metadata map[string]string
	if err := json.Unmarshal([]byte(metadataText), &metadata); err != nil {
		t.Fatalf("decode malformed v2 poison metadata: %v", err)
	}
	if metadata["handler_poisoned"] != "compliance_transfer_settled" {
		t.Fatalf("malformed v2 handler = %q", metadata["handler_poisoned"])
	}
	if !strings.Contains(metadata["reason_poisoned"], "customer_id") {
		t.Fatalf("malformed v2 poison reason = %q, want customer_id refusal", metadata["reason_poisoned"])
	}
}
