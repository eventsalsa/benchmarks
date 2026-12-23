//go:build integration

package integration_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"sort"
	"testing"
	"time"

	"example.com/treasury-ledger/internal/component/transfers/infra/gateways"
)

func TestSettlementHappyPath(t *testing.T) {
	env := startTestEnv(t, nil)

	status, created, body := env.createTransfer(customerAToken, 15000)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	if created.Status != "pending" {
		t.Fatalf("created status = %q", created.Status)
	}
	if created.SourceAccountLast4 != "6789" || created.DestinationAccountLast4 != "1000" {
		t.Fatalf("unexpected masked accounts: %+v", created)
	}
	ensureNoPlaintext(t, body, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")

	waitFor(t, 10*time.Second, "payment provider submission", func() bool {
		return len(env.provider.submissionsSnapshot()) == 1
	})
	submission := env.provider.submissionsSnapshot()[0]
	if got := submission.Headers.Get("Idempotency-Key"); got != created.TransferID {
		t.Fatalf("provider idempotency key = %q, want %q", got, created.TransferID)
	}
	if got := submission.Headers.Get("Authorization"); got != "Bearer provider-api-key" {
		t.Fatalf("provider authorization = %q", got)
	}
	var providerBody gateways.PaymentProviderSubmission
	if err := json.Unmarshal(submission.Body, &providerBody); err != nil {
		t.Fatalf("decode provider body: %v", err)
	}
	if providerBody.TransferID != created.TransferID || providerBody.AmountMinor != 15000 ||
		providerBody.SourceAccountNumber != "000123456789" || providerBody.DestinationAccountNumber != "987654321000" {
		t.Fatalf("unexpected provider submission: %+v", providerBody)
	}

	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, webhookBody := env.postWebhook(created.TransferID, "evt-processing", "transfer.processing", "prov-ref-1", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("processing webhook status = %d body=%s", status, webhookBody)
	}
	waitFor(t, 10*time.Second, "processing projection", func() bool {
		code, summary, _ := env.getTransfer(customerAToken, created.TransferID)
		return code == http.StatusOK && summary.Status == "processing" && summary.ProviderReference != nil && *summary.ProviderReference == "prov-ref-1"
	})

	settledAt := occurredAt.Add(time.Minute)
	status, webhookBody = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref-1", "", settledAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, webhookBody)
	}

	waitFor(t, 15*time.Second, "settled projection", func() bool {
		code, summary, _ := env.getTransfer(customerAToken, created.TransferID)
		return code == http.StatusOK && summary.Status == "settled" && summary.SettledAt != nil
	})
	waitFor(t, 15*time.Second, "ledger posting", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})
	waitFor(t, 15*time.Second, "customer notification", func() bool {
		return len(env.notifier.notificationsSnapshot()) == 1
	})

	code, posting, postingBody := env.getLedgerPosting(ledgerToken, created.TransferID)
	if code != http.StatusOK {
		t.Fatalf("get posting status = %d body=%s", code, postingBody)
	}
	if posting.TransferID != created.TransferID || posting.AmountMinor != 15000 || posting.Currency != "USD" ||
		posting.DebitAccountID != "customer_funds:"+customerAID || posting.CreditAccountID != "settlement_clearing:USD" {
		t.Fatalf("unexpected posting: %+v", posting)
	}

	code, debitBalances, balanceBody := env.getBalances(ledgerToken, "customer_funds:"+customerAID)
	if code != http.StatusOK || len(debitBalances) != 1 {
		t.Fatalf("get debit balances status = %d len=%d body=%s", code, len(debitBalances), balanceBody)
	}
	if debitBalances[0].DebitTotalMinor != 15000 || debitBalances[0].CreditTotalMinor != 0 || debitBalances[0].BalanceMinor != 15000 {
		t.Fatalf("unexpected debit balance: %+v", debitBalances[0])
	}
	code, creditBalances, balanceBody := env.getBalances(ledgerToken, "settlement_clearing:USD")
	if code != http.StatusOK || len(creditBalances) != 1 {
		t.Fatalf("get credit balances status = %d len=%d body=%s", code, len(creditBalances), balanceBody)
	}
	if creditBalances[0].CreditTotalMinor != 15000 || creditBalances[0].DebitTotalMinor != 0 || creditBalances[0].BalanceMinor != -15000 {
		t.Fatalf("unexpected credit balance: %+v", creditBalances[0])
	}

	notification := env.notifier.notificationsSnapshot()[0]
	if got := notification.Headers.Get("Idempotency-Key"); got != created.TransferID {
		t.Fatalf("notification idempotency key = %q", got)
	}
	if got := notification.Headers.Get("Authorization"); got != "Bearer notifier-api-key" {
		t.Fatalf("notification authorization = %q", got)
	}
	var notificationPayload map[string]any
	if err := json.Unmarshal(notification.Body, &notificationPayload); err != nil {
		t.Fatalf("decode notification body: %v", err)
	}
	if notificationPayload["template"] != "transfer_settled" || notificationPayload["transfer_id"] != created.TransferID {
		t.Fatalf("unexpected notification payload: %+v", notificationPayload)
	}
	ensureNoPlaintext(t, notification.Body, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021", "account_number", "account_holder", "bank_code")

	// Duplicate terminal callback is a 200 no-op and must not emit more events or notifications.
	status, webhookBody = env.postWebhook(created.TransferID, "evt-settled-dup", "transfer.settled", "prov-ref-1", "", settledAt.Add(time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("duplicate settled webhook status = %d body=%s", status, webhookBody)
	}
	time.Sleep(200 * time.Millisecond)
	if got := len(env.notifier.notificationsSnapshot()); got != 1 {
		t.Fatalf("notifications after duplicate = %d, want 1", got)
	}

	assertProtectedAtRest(t, env, created.TransferID)
	assertOutboxFanoutAtomic(t, env, created.TransferID)
}

func assertProtectedAtRest(t *testing.T, env *testEnv, transferID string) {
	t.Helper()
	ctx := env.ctx

	rows, err := env.pool.Query(ctx, `
		SELECT event_type, payload FROM transfers.events WHERE stream_id = $1 ORDER BY stream_version
	`, transferID)
	if err != nil {
		t.Fatalf("query transfer events: %v", err)
	}
	defer rows.Close()
	eventCount := 0
	for rows.Next() {
		var eventType string
		var payload []byte
		if err := rows.Scan(&eventType, &payload); err != nil {
			t.Fatalf("scan event: %v", err)
		}
		eventCount++
		ensureNoPlaintext(t, payload, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate events: %v", err)
	}
	if eventCount != 3 {
		t.Fatalf("transfer event count = %d, want 3", eventCount)
	}

	snapshotRows, err := env.pool.Query(ctx, `
		SELECT stream_version, schema_version, payload
		FROM transfers.snapshots
		WHERE stream_id = $1
		ORDER BY stream_version
	`, transferID)
	if err != nil {
		t.Fatalf("query snapshots: %v", err)
	}
	var (
		snapshotCount   int
		snapshotVersion int64
		snapshotSchema  int
		snapshotPayload []byte
	)
	for snapshotRows.Next() {
		var version int64
		var schema int
		var payload []byte
		if err := snapshotRows.Scan(&version, &schema, &payload); err != nil {
			snapshotRows.Close()
			t.Fatalf("scan snapshot: %v", err)
		}
		snapshotCount++
		snapshotVersion = version
		snapshotSchema = schema
		snapshotPayload = payload
	}
	if err := snapshotRows.Err(); err != nil {
		snapshotRows.Close()
		t.Fatalf("iterate snapshots: %v", err)
	}
	snapshotRows.Close()
	if snapshotCount != 1 || snapshotVersion != 2 || snapshotSchema != 1 {
		t.Fatalf("transfer snapshot cadence = count %d version %d schema %d, want 1/2/1", snapshotCount, snapshotVersion, snapshotSchema)
	}
	if len(snapshotPayload) < 5 {
		t.Fatalf("snapshot payload too short for key version prefix: %d bytes", len(snapshotPayload))
	}
	if bytes.HasPrefix(snapshotPayload, []byte{0x1f, 0x8b}) {
		t.Fatalf("snapshot payload is not encrypted after compression")
	}
	var keyVersion int
	if err := env.pool.QueryRow(ctx, `
		SELECT key_version FROM transfers.encryption_keys
		WHERE scope = 'transfers.transfer' AND scope_id = $1 AND revoked_at IS NULL
	`, transferID).Scan(&keyVersion); err != nil {
		t.Fatalf("select transfer encryption key version: %v", err)
	}
	if keyVersion <= 0 {
		t.Fatalf("transfer encryption key version = %d, want positive", keyVersion)
	}
	if storedKeyVersion := binary.BigEndian.Uint32(snapshotPayload[:4]); storedKeyVersion != uint32(keyVersion) {
		t.Fatalf("snapshot stored key version = %d, want %d", storedKeyVersion, keyVersion)
	}
	ensureNoPlaintext(t, snapshotPayload, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")

	var summarySource, summaryDestination string
	if err := env.pool.QueryRow(ctx, `
		SELECT source_account_last4, destination_account_last4 FROM transfers.transfer_summaries WHERE transfer_id = $1
	`, transferID).Scan(&summarySource, &summaryDestination); err != nil {
		t.Fatalf("select summary masked values: %v", err)
	}
	if summarySource != "6789" || summaryDestination != "1000" {
		t.Fatalf("unexpected summary masked values: %s %s", summarySource, summaryDestination)
	}
}

func assertOutboxFanoutAtomic(t *testing.T, env *testEnv, transferID string) {
	t.Helper()
	ctx := env.ctx
	rows, err := env.pool.Query(ctx, `
		SELECT transaction_id::text, payload
		FROM transfers.outbox_messages
	`)
	if err != nil {
		t.Fatalf("query outbox messages: %v", err)
	}
	var transactions []string
	var destinations []string
	for rows.Next() {
		var txID string
		var envelopeBytes []byte
		if err := rows.Scan(&txID, &envelopeBytes); err != nil {
			rows.Close()
			t.Fatalf("scan outbox message: %v", err)
		}
		transactions = append(transactions, txID)
		var envelope struct {
			DestinationTopic string            `json:"destination_topic"`
			Payload          []byte            `json:"payload"`
			Metadata         map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal(envelopeBytes, &envelope); err != nil {
			rows.Close()
			t.Fatalf("decode outbox envelope: %v", err)
		}
		if envelope.DestinationTopic == "" || len(envelope.Payload) == 0 || len(envelope.Metadata) == 0 {
			rows.Close()
			t.Fatalf("incomplete outbox envelope: topic=%q payload=%d metadata=%d", envelope.DestinationTopic, len(envelope.Payload), len(envelope.Metadata))
		}
		destinations = append(destinations, envelope.DestinationTopic)
		ensureNoPlaintext(t, envelope.Payload, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
		if !bytes.Contains(envelope.Payload, []byte(transferID)) {
			rows.Close()
			t.Fatalf("outbox %s payload does not reference transfer %s", envelope.DestinationTopic, transferID)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatalf("iterate outbox: %v", err)
	}
	rows.Close()
	if len(transactions) != 3 {
		t.Fatalf("outbox message count = %d, want 3", len(transactions))
	}
	if transactions[0] != transactions[1] || transactions[1] != transactions[2] {
		t.Fatalf("fanout outbox rows were written in different transactions: %v", transactions)
	}
	sort.Strings(destinations)
	wantDestinations := []string{
		"transfers.integration.transfer_settled.v1",
		"transfers.integration.transfer_settled.v2",
		"transfers.notifications.settlement_requested.v1",
	}
	if len(destinations) != 3 || destinations[0] != wantDestinations[0] || destinations[1] != wantDestinations[1] || destinations[2] != wantDestinations[2] {
		t.Fatalf("fanout outbox destinations = %v, want %v", destinations, wantDestinations)
	}

	var (
		checkpointHandler  string
		checkpointPosition int64
		checkpointTxID     string
		checkpointXmin     string
	)
	if err := env.pool.QueryRow(ctx, `
		SELECT handler_name, last_position, last_transaction_id::text, xmin::text
		FROM transfers.consumer_settlement_checkpoints
		WHERE handler_name = 'transfers.settlement_fanout'
	`).Scan(&checkpointHandler, &checkpointPosition, &checkpointTxID, &checkpointXmin); err != nil {
		t.Fatalf("select settlement checkpoint: %v", err)
	}
	var (
		settledPosition int64
		settledTxID     string
	)
	if err := env.pool.QueryRow(ctx, `
		SELECT global_position, transaction_id::text
		FROM transfers.events
		WHERE stream_type = 'Transfer' AND stream_id = $1 AND event_type = 'TransferSettled'
	`, transferID).Scan(&settledPosition, &settledTxID); err != nil {
		t.Fatalf("select settled transfer event transaction: %v", err)
	}
	if checkpointPosition != settledPosition || checkpointTxID != settledTxID {
		t.Fatalf("settlement checkpoint position/tx = %d/%s, want %d/%s", checkpointPosition, checkpointTxID, settledPosition, settledTxID)
	}
	if checkpointXmin != transactions[0] {
		t.Fatalf("settlement checkpoint xmin = %s, outbox transaction = %s; fanout triggers and checkpoint must commit atomically", checkpointXmin, transactions[0])
	}

	var ledgerEvents, ledgerPostings int
	if err := env.pool.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM ledger.events WHERE stream_id = $1),
		       (SELECT COUNT(*) FROM ledger.ledger_postings WHERE transfer_id = $1)
	`, transferID).Scan(&ledgerEvents, &ledgerPostings); err != nil {
		t.Fatalf("ledger counts: %v", err)
	}
	if ledgerEvents != 1 || ledgerPostings != 1 {
		t.Fatalf("ledger state events=%d postings=%d, want 1/1", ledgerEvents, ledgerPostings)
	}
	var ledgerSnapshotCount int
	if err := env.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ledger.snapshots WHERE stream_id = $1
	`, transferID).Scan(&ledgerSnapshotCount); err != nil {
		t.Fatalf("count ledger snapshots: %v", err)
	}
	if ledgerSnapshotCount != 1 {
		t.Fatalf("ledger snapshot count = %d, want 1", ledgerSnapshotCount)
	}
	var ledgerSnapshotVersion int64
	var ledgerSnapshotSchema int
	var ledgerSnapshotPayload []byte
	if err := env.pool.QueryRow(ctx, `
		SELECT stream_version, schema_version, payload
		FROM ledger.snapshots
		WHERE stream_id = $1
	`, transferID).Scan(&ledgerSnapshotVersion, &ledgerSnapshotSchema, &ledgerSnapshotPayload); err != nil {
		t.Fatalf("select ledger snapshot: %v", err)
	}
	if ledgerSnapshotVersion != 1 || ledgerSnapshotSchema != 1 {
		t.Fatalf("ledger snapshot version/schema = %d/%d, want 1/1", ledgerSnapshotVersion, ledgerSnapshotSchema)
	}
	ensureNoPlaintext(t, ledgerSnapshotPayload, "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
}
