//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"
)

func TestLedgerRules5And6AccountConventions(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 5200)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}
	waitFor(t, 15*time.Second, "ledger posting for account conventions", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})
	code, posting, postingBody := env.getLedgerPosting(ledgerToken, created.TransferID)
	if code != http.StatusOK {
		t.Fatalf("get posting status = %d body=%s", code, postingBody)
	}
	// rule 5: the debit account for a settled transfer is customer_funds:<customer_id>.
	if posting.DebitAccountID != "customer_funds:"+customerAID {
		t.Fatalf("rule 5 debit account = %q, want customer_funds:%s", posting.DebitAccountID, customerAID)
	}
	// rule 6: the credit account for a settled transfer is settlement_clearing:<currency>.
	if posting.CreditAccountID != "settlement_clearing:USD" {
		t.Fatalf("rule 6 credit account = %q, want settlement_clearing:USD", posting.CreditAccountID)
	}
}

func TestLedgerRule11SnapshotAfterEveryEvent(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 5300)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}
	waitFor(t, 15*time.Second, "ledger posting for snapshot rule", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})
	// rule 11: the JournalEntry aggregate writes a snapshot after every event.
	var snapshotCount int
	var streamVersion int64
	if err := env.pool.QueryRow(env.ctx, `
		SELECT COUNT(*), COALESCE(MAX(stream_version), 0)
		FROM ledger.snapshots
		WHERE stream_type = 'JournalEntry' AND stream_id = $1
	`, created.TransferID).Scan(&snapshotCount, &streamVersion); err != nil {
		t.Fatalf("select ledger snapshot for rule 11: %v", err)
	}
	if snapshotCount != 1 || streamVersion != 1 {
		t.Fatalf("rule 11 ledger snapshot count/version = %d/%d, want 1/1", snapshotCount, streamVersion)
	}
}

func TestLedgerRules13And14QueryAuthorizationAndNotFound(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 5400)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}

	// rule 13: posting and balance queries require an authenticated ledger_reader principal.
	status, _, body = env.getLedgerPosting("", created.TransferID)
	if status != http.StatusUnauthorized {
		t.Fatalf("rule 13 unauthenticated posting query status = %d body=%s", status, body)
	}
	status, _, body = env.getLedgerPosting(customerAToken, created.TransferID)
	if status != http.StatusForbidden {
		t.Fatalf("rule 13 customer posting query status = %d body=%s", status, body)
	}
	status, _, body = env.getBalances(customerAToken, "customer_funds:"+customerAID)
	if status != http.StatusForbidden {
		t.Fatalf("rule 13 customer balance query status = %d body=%s", status, body)
	}
	status, balances, body := env.getBalances(ledgerToken, "customer_funds:"+customerAID)
	if status != http.StatusOK || len(balances) != 0 {
		t.Fatalf("rule 13 ledger_reader balance query status = %d balances=%v body=%s", status, balances, body)
	}

	// rule 14: a posting query for a transfer with no posting returns not found.
	status, _, body = env.getLedgerPosting(ledgerToken, created.TransferID)
	if status != http.StatusNotFound {
		t.Fatalf("rule 14 missing posting status = %d body=%s", status, body)
	}
}
