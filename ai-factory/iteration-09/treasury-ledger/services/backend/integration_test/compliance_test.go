//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	contractsv2 "example.com/treasury-ledger/internal/component/transfers/public/events/v2"
)

func TestHighValueSettlementComplianceReviewLifecycle(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 1_000_000)
	if status != http.StatusCreated {
		t.Fatalf("create high-value transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled-compliance", "transfer.settled", "prov-ref-compliance", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}

	waitFor(t, 15*time.Second, "ledger posting for high-value settlement", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})
	waitFor(t, 15*time.Second, "customer notification for high-value settlement", func() bool {
		return len(env.notifier.notificationsSnapshot()) == 1
	})
	waitFor(t, 15*time.Second, "pending compliance review", func() bool {
		code, _, _ := env.getComplianceReview(complianceReaderToken, created.TransferID)
		return code == http.StatusOK
	})

	code, review, reviewBody := env.getComplianceReview(complianceReaderToken, created.TransferID)
	if code != http.StatusOK {
		t.Fatalf("get compliance review status = %d body=%s", code, reviewBody)
	}
	if review.TransferID != created.TransferID || review.CustomerID != customerAID ||
		review.AmountMinor != 1_000_000 || review.Currency != "USD" || review.ThresholdMinor != 1_000_000 ||
		review.Status != "pending" {
		t.Fatalf("unexpected pending compliance review: %+v", review)
	}
	if review.Reason != nil || review.ReviewerID != nil || review.DecidedAt != nil {
		t.Fatalf("pending review has decision fields: %+v", review)
	}
	if !review.SettledAt.Equal(occurredAt) {
		t.Fatalf("review settled_at = %s, want %s", review.SettledAt, occurredAt)
	}
	ensureNoPlaintext(t, reviewBody, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")

	assertV2OutboxContract(t, env, created.TransferID, customerAID, 1_000_000, "prov-ref-compliance", "evt-settled-compliance")

	code, approved, decisionBody := env.recordComplianceDecision(complianceReviewerToken, created.TransferID, "approved", "source of funds verified")
	if code != http.StatusOK {
		t.Fatalf("approve review status = %d body=%s", code, decisionBody)
	}
	if approved.Status != "approved" || approved.Reason == nil || *approved.Reason != "source of funds verified" ||
		approved.ReviewerID == nil || *approved.ReviewerID != complianceReviewerID || approved.DecidedAt == nil {
		t.Fatalf("unexpected approved review: %+v", approved)
	}
	ensureNoPlaintext(t, decisionBody, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")

	code, reviewerRead, reviewerBody := env.getComplianceReview(complianceReviewerToken, created.TransferID)
	if code != http.StatusOK || reviewerRead.Status != "approved" {
		t.Fatalf("reviewer get status = %d review=%+v body=%s", code, reviewerRead, reviewerBody)
	}

	code, duplicate, duplicateBody := env.recordComplianceDecision(complianceReviewerToken, created.TransferID, "approved", "source of funds verified")
	if code != http.StatusOK || duplicate.Status != "approved" {
		t.Fatalf("duplicate decision status = %d review=%+v body=%s", code, duplicate, duplicateBody)
	}
	assertComplianceEventCounts(t, env, created.TransferID, 2)
	assertComplianceSnapshotCount(t, env, created.TransferID, 1)

	code, _, conflictBody := env.recordComplianceDecision(complianceReviewerToken, created.TransferID, "rejected", "sanctions match")
	if code != http.StatusConflict {
		t.Fatalf("conflicting decision status = %d body=%s", code, conflictBody)
	}
	if decoded := decodeError(conflictBody); decoded.Error.Code != "compliance_review_conflict" {
		t.Fatalf("conflicting decision error = %+v body=%s", decoded, conflictBody)
	}
	assertComplianceEventCounts(t, env, created.TransferID, 2)

	// Ledger posting and notification remain committed and unchanged by compliance decisions.
	code, posting, postingBody := env.getLedgerPosting(ledgerToken, created.TransferID)
	if code != http.StatusOK || posting.AmountMinor != 1_000_000 {
		t.Fatalf("posting after compliance status = %d posting=%+v body=%s", code, posting, postingBody)
	}
	if got := len(env.notifier.notificationsSnapshot()); got != 1 {
		t.Fatalf("notifications after compliance = %d, want 1", got)
	}
}

func TestLowValueAndUnconfiguredCurrencySkipComplianceReview(t *testing.T) {
	env := startTestEnv(t, nil)
	status, lowValue, body := env.createTransfer(customerAToken, 999_999)
	if status != http.StatusCreated {
		t.Fatalf("create low-value transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(lowValue.TransferID, "evt-settled-low", "transfer.settled", "prov-ref-low", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("low-value settled webhook status = %d body=%s", status, body)
	}
	waitFor(t, 15*time.Second, "low-value ledger posting", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, lowValue.TransferID)
		return code == http.StatusOK
	})
	waitFor(t, 15*time.Second, "low-value notification", func() bool {
		return len(env.notifier.notificationsSnapshot()) == 1
	})
	waitFor(t, 15*time.Second, "low-value v2 contract consumed", func() bool {
		return complianceV2Offset(env) >= 1
	})
	code, _, reviewBody := env.getComplianceReview(complianceReaderToken, lowValue.TransferID)
	if code != http.StatusNotFound {
		t.Fatalf("low-value compliance review status = %d body=%s", code, reviewBody)
	}
	assertComplianceEventCounts(t, env, lowValue.TransferID, 0)

	// A configured-currency check is required: currencies without a threshold never open a review.
	gbpTransferID := uuid.NewString()
	publishStandaloneV2Contract(t, env, &contractsv2.TransferSettled{
		TransferId:        gbpTransferID,
		CustomerId:        customerAID,
		DebitAccount:      "customer_funds:" + customerAID,
		CreditAccount:     "settlement_clearing:GBP",
		AmountMinor:       2_000_000,
		Currency:          "GBP",
		ProviderReference: "prov-ref-gbp",
		ProviderEventId:   "evt-settled-gbp",
		SettledAt:         timestamppb.New(occurredAt),
	})
	waitFor(t, 15*time.Second, "unconfigured-currency v2 contract consumed", func() bool {
		return complianceV2Offset(env) >= 2
	})
	code, _, reviewBody = env.getComplianceReview(complianceReaderToken, gbpTransferID)
	if code != http.StatusNotFound {
		t.Fatalf("unconfigured-currency compliance review status = %d body=%s", code, reviewBody)
	}
	var reviewCount int
	if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM compliance.compliance_reviews`).Scan(&reviewCount); err != nil {
		t.Fatalf("count compliance reviews: %v", err)
	}
	if reviewCount != 0 {
		t.Fatalf("compliance review count = %d, want 0", reviewCount)
	}
}

func TestComplianceEndpointAuthorizationAndValidation(t *testing.T) {
	env := startTestEnv(t, nil)
	missingTransferID := "33333333-3333-4333-8333-333333333333"
	code, _, missingBody := env.getComplianceReview(complianceReaderToken, missingTransferID)
	if code != http.StatusNotFound {
		t.Fatalf("missing compliance review status = %d body=%s", code, missingBody)
	}

	status, created, body := env.createTransfer(customerAToken, 1_500_000)
	if status != http.StatusCreated {
		t.Fatalf("create high-value transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled-auth", "transfer.settled", "prov-ref-auth", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}
	waitFor(t, 15*time.Second, "pending review for auth test", func() bool {
		code, _, _ := env.getComplianceReview(complianceReaderToken, created.TransferID)
		return code == http.StatusOK
	})

	code, _, body = env.getComplianceReview("", created.TransferID)
	if code != http.StatusUnauthorized {
		t.Fatalf("comp read without token status = %d body=%s", code, body)
	}
	for _, token := range []string{customerAToken, ledgerToken} {
		code, _, body = env.getComplianceReview(token, created.TransferID)
		if code != http.StatusForbidden {
			t.Fatalf("comp read with role token %q status = %d body=%s", token, code, body)
		}
	}
	for _, token := range []string{complianceReaderToken, complianceReviewerToken} {
		code, _, body = env.getComplianceReview(token, created.TransferID)
		if code != http.StatusOK {
			t.Fatalf("comp read with compliance token status = %d body=%s", code, body)
		}
	}

	code, _, body = env.recordComplianceDecision("", created.TransferID, "approved", "verified")
	if code != http.StatusUnauthorized {
		t.Fatalf("decision without token status = %d body=%s", code, body)
	}
	for _, token := range []string{customerAToken, ledgerToken, complianceReaderToken} {
		code, _, body = env.recordComplianceDecision(token, created.TransferID, "approved", "verified")
		if code != http.StatusForbidden {
			t.Fatalf("decision with role token %q status = %d body=%s", token, code, body)
		}
	}

	code, _, body = env.recordComplianceDecision(complianceReviewerToken, created.TransferID, "approved", "   ")
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("decision with whitespace reason status = %d body=%s", code, body)
	}
	code, _, body = env.recordComplianceDecision(complianceReviewerToken, created.TransferID, "escalated", "needs review")
	if code != http.StatusBadRequest {
		t.Fatalf("decision with unsupported outcome status = %d body=%s", code, body)
	}
	code, _, body = env.recordComplianceDecision(complianceReviewerToken, missingTransferID, "approved", "verified")
	if code != http.StatusNotFound {
		t.Fatalf("decision on missing review status = %d body=%s", code, body)
	}

	code, rejected, body := env.recordComplianceDecision(complianceReviewerToken, created.TransferID, "rejected", "sanctions match")
	if code != http.StatusOK || rejected.Status != "rejected" {
		t.Fatalf("reject review status = %d review=%+v body=%s", code, rejected, body)
	}
	if rejected.ReviewerID == nil || *rejected.ReviewerID != complianceReviewerID {
		t.Fatalf("decision reviewer_id = %+v, want %q", rejected.ReviewerID, complianceReviewerID)
	}
	if rejected.Reason == nil || *rejected.Reason != "sanctions match" {
		t.Fatalf("decision reason = %+v", rejected.Reason)
	}
}

func assertV2OutboxContract(t *testing.T, env *testEnv, transferID, customerID string, amount int64, providerReference, providerEventID string) {
	t.Helper()
	rows, err := env.pool.Query(env.ctx, `SELECT payload FROM transfers.outbox_messages`)
	if err != nil {
		t.Fatalf("query outbox messages: %v", err)
	}
	defer rows.Close()
	var found bool
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatalf("scan outbox message: %v", err)
		}
		var envelope struct {
			DestinationTopic string `json:"destination_topic"`
			Payload          []byte `json:"payload"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("decode outbox envelope: %v", err)
		}
		if envelope.DestinationTopic != transferspublic.TopicTransferSettledV2 {
			continue
		}
		found = true
		var contract contractsv2.TransferSettled
		if err := proto.Unmarshal(envelope.Payload, &contract); err != nil {
			t.Fatalf("decode v2 settlement contract: %v", err)
		}
		if contract.GetTransferId() != transferID || contract.GetCustomerId() != customerID ||
			contract.GetDebitAccount() != "customer_funds:"+customerID ||
			contract.GetCreditAccount() != "settlement_clearing:USD" ||
			contract.GetAmountMinor() != amount || contract.GetCurrency() != "USD" ||
			contract.GetProviderReference() != providerReference || contract.GetProviderEventId() != providerEventID ||
			contract.GetSettledAt() == nil || !contract.GetSettledAt().IsValid() {
			t.Fatalf("unexpected v2 settlement contract: %+v", &contract)
		}
		ensureNoPlaintext(t, envelope.Payload, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate outbox: %v", err)
	}
	if !found {
		t.Fatalf("v2 settlement outbox message not found")
	}
}

func assertComplianceEventCounts(t *testing.T, env *testEnv, transferID string, want int) {
	t.Helper()
	var events, projections int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT (SELECT COUNT(*) FROM compliance.events WHERE stream_id = $1),
		       (SELECT COUNT(*) FROM compliance.compliance_reviews WHERE transfer_id = $1)
	`, transferID).Scan(&events, &projections); err != nil {
		t.Fatalf("count compliance state: %v", err)
	}
	if events != want {
		t.Fatalf("compliance event count = %d, want %d", events, want)
	}
	wantProjection := 0
	if want > 0 {
		wantProjection = 1
	}
	if projections != wantProjection {
		t.Fatalf("compliance projection count = %d, want %d", projections, wantProjection)
	}
}

func assertComplianceSnapshotCount(t *testing.T, env *testEnv, transferID string, want int) {
	t.Helper()
	var count int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT COUNT(*) FROM compliance.snapshots WHERE stream_id = $1
	`, transferID).Scan(&count); err != nil {
		t.Fatalf("count compliance snapshots: %v", err)
	}
	if count != want {
		t.Fatalf("compliance snapshot count = %d, want %d", count, want)
	}
}

func complianceV2Offset(env *testEnv) int64 {
	var offset int64
	if err := env.pool.QueryRow(env.ctx, `
		SELECT COALESCE(MAX(offset_acked), 0)
		FROM messaging.offsets_transfers_integration_transfer_settled_v2
	`).Scan(&offset); err != nil {
		return 0
	}
	return offset
}

func publishStandaloneV2Contract(t *testing.T, env *testEnv, contract *contractsv2.TransferSettled) {
	t.Helper()
	payload, err := proto.Marshal(contract)
	if err != nil {
		t.Fatalf("marshal standalone v2 contract: %v", err)
	}
	msg := message.NewMessage(uuid.NewString(), payload)
	envelope := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        transferspublic.TopicTransferSettledV2,
		BC:          "transfers",
		ContentType: messaging.ContentTypeProtobuf,
		Encryption:  messaging.EncryptionNone,
	}
	if err := envelope.ApplyToMap(map[string]string(msg.Metadata)); err != nil {
		t.Fatalf("apply standalone v2 envelope: %v", err)
	}
	publisher, err := transfermessaging.NewTopicPublisher(env.pool, "messaging", watermill.NopLogger{})
	if err != nil {
		t.Fatalf("create standalone v2 publisher: %v", err)
	}
	defer func() { _ = publisher.Close() }()
	if err := publisher.Publish(transferspublic.TopicTransferSettledV2, msg); err != nil {
		t.Fatalf("publish standalone v2 contract: %v", err)
	}
}
