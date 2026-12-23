//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"eventsalsa.dev/store"
	"uuid"

	eventsv1 "example.com/treasury-ledger/internal/component/ledger/domain/events/v1"
	ledgerpersistence "example.com/treasury-ledger/internal/component/ledger/infra/persistence"
	ledgerprojections "example.com/treasury-ledger/internal/component/ledger/infra/projections"
)

func TestLedgerInlineProjectionsReplayIdempotent(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 9100)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}
	waitFor(t, 15*time.Second, "ledger posting", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})

	_, debitBefore, debitBody := env.getBalances(ledgerToken, "customer_funds:"+customerAID)
	if len(debitBefore) != 1 || debitBefore[0].DebitTotalMinor != 9100 || debitBefore[0].CreditTotalMinor != 0 || debitBefore[0].BalanceMinor != 9100 {
		t.Fatalf("debit balance before replay = %+v body=%s", debitBefore, debitBody)
	}
	_, creditBefore, creditBody := env.getBalances(ledgerToken, "settlement_clearing:USD")
	if len(creditBefore) != 1 || creditBefore[0].DebitTotalMinor != 0 || creditBefore[0].CreditTotalMinor != 9100 || creditBefore[0].BalanceMinor != -9100 {
		t.Fatalf("credit balance before replay = %+v body=%s", creditBefore, creditBody)
	}

	var (
		globalPosition int64
		streamVersion  int64
		eventType      string
		eventVersion   int
		payload        []byte
		createdAt      time.Time
	)
	if err := env.pool.QueryRow(env.ctx, `
		SELECT global_position, stream_version, event_type, event_version, payload, created_at
		FROM ledger.events
		WHERE stream_type = 'JournalEntry' AND stream_id = $1
		ORDER BY stream_version
		LIMIT 1
	`, created.TransferID).Scan(&globalPosition, &streamVersion, &eventType, &eventVersion, &payload, &createdAt); err != nil {
		t.Fatalf("select persisted ledger event: %v", err)
	}
	persisted := store.PersistedEvent{
		CreatedAt:      createdAt,
		StreamType:     "JournalEntry",
		StreamID:       created.TransferID,
		StreamVersion:  streamVersion,
		GlobalPosition: globalPosition,
		EventID:        uuid.New(),
		EventType:      eventType,
		EventVersion:   eventVersion,
		Payload:        payload,
		Metadata:       []byte("{}"),
	}

	codec, err := ledgerpersistence.NewEventCodec()
	if err != nil {
		t.Fatalf("create ledger codec: %v", err)
	}
	postingsProjection := ledgerprojections.NewLedgerPostings(codec)
	balancesProjection := ledgerprojections.NewAccountBalances(codec)
	for attempt := 0; attempt < 2; attempt++ {
		tx, err := env.pool.Begin(env.ctx)
		if err != nil {
			t.Fatalf("begin replay transaction %d: %v", attempt, err)
		}
		if err := postingsProjection.Handle(env.ctx, tx, persisted); err != nil {
			_ = tx.Rollback(env.ctx)
			t.Fatalf("replay ledger postings projection %d: %v", attempt, err)
		}
		if err := balancesProjection.Handle(env.ctx, tx, persisted); err != nil {
			_ = tx.Rollback(env.ctx)
			t.Fatalf("replay account balances projection %d: %v", attempt, err)
		}
		if err := tx.Commit(env.ctx); err != nil {
			t.Fatalf("commit replay transaction %d: %v", attempt, err)
		}
	}

	var postingCount int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT COUNT(*) FROM ledger.ledger_postings WHERE transfer_id = $1
	`, created.TransferID).Scan(&postingCount); err != nil {
		t.Fatalf("count ledger postings: %v", err)
	}
	if postingCount != 1 {
		t.Fatalf("posting count after replay = %d, want 1", postingCount)
	}
	_, debitAfter, debitBody := env.getBalances(ledgerToken, "customer_funds:"+customerAID)
	if len(debitAfter) != 1 || debitAfter[0] != debitBefore[0] {
		t.Fatalf("debit balance changed after replay: before=%+v after=%+v body=%s", debitBefore, debitAfter, debitBody)
	}
	_, creditAfter, creditBody := env.getBalances(ledgerToken, "settlement_clearing:USD")
	if len(creditAfter) != 1 || creditAfter[0] != creditBefore[0] {
		t.Fatalf("credit balance changed after replay: before=%+v after=%+v body=%s", creditBefore, creditAfter, creditBody)
	}
}

func TestLedgerConcurrentSettlementPostingsPreserveBalances(t *testing.T) {
	env := startTestEnv(t, nil)
	codec, err := ledgerpersistence.NewEventCodec()
	if err != nil {
		t.Fatalf("create ledger codec: %v", err)
	}
	postingsProjection := ledgerprojections.NewLedgerPostings(codec)
	balancesProjection := ledgerprojections.NewAccountBalances(codec)

	amounts := []int64{1100, 2200}
	events := make([]store.PersistedEvent, 0, len(amounts))
	for i, amount := range amounts {
		transferID := fmt.Sprintf("transfer-parallel-%d", i)
		now := time.Now().UTC().Truncate(time.Second)
		eventType, version, payload, err := ledgerpersistence.MarshalEvent(eventsv1.SettlementPosted{
			TransferID:      transferID,
			DebitAccountID:  "customer_funds:" + customerBID,
			CreditAccountID: "settlement_clearing:USD",
			AmountMinor:     amount,
			Currency:        "USD",
			SettledAt:       now,
			PostedAt:        now,
		})
		if err != nil {
			t.Fatalf("marshal settlement event: %v", err)
		}
		events = append(events, store.PersistedEvent{
			CreatedAt:      now,
			StreamType:     ledgerpersistence.StreamTypeJournalEntry,
			StreamID:       transferID,
			StreamVersion:  1,
			GlobalPosition: int64(i + 1),
			EventID:        uuid.New(),
			EventType:      eventType,
			EventVersion:   version,
			Payload:        payload,
			Metadata:       []byte("{}"),
		})
	}

	ready := make(chan error, len(events))
	release := make(chan struct{})
	done := make(chan error, len(events))
	for _, persisted := range events {
		go func(pe store.PersistedEvent) {
			tx, err := env.pool.Begin(env.ctx)
			if err != nil {
				ready <- err
				done <- err
				return
			}
			committed := false
			defer func() {
				if !committed {
					_ = tx.Rollback(env.ctx)
				}
			}()
			if err := postingsProjection.Handle(env.ctx, tx, pe); err != nil {
				ready <- err
				done <- err
				return
			}
			ready <- nil
			<-release
			if err := balancesProjection.Handle(env.ctx, tx, pe); err != nil {
				done <- err
				return
			}
			if err := tx.Commit(env.ctx); err != nil {
				done <- err
				return
			}
			committed = true
			done <- nil
		}(persisted)
	}

	var readyErrs []error
	for range events {
		readyErrs = append(readyErrs, <-ready)
	}
	close(release)
	var doneErrs []error
	for range events {
		doneErrs = append(doneErrs, <-done)
	}
	for _, err := range append(readyErrs, doneErrs...) {
		if err != nil {
			t.Fatalf("concurrent projection failed: %v", err)
		}
	}

	var postingCount int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT COUNT(*) FROM ledger.ledger_postings WHERE debit_account_id = $1 AND currency = 'USD'
	`, "customer_funds:"+customerBID).Scan(&postingCount); err != nil {
		t.Fatalf("count concurrent ledger postings: %v", err)
	}
	if postingCount != 2 {
		t.Fatalf("concurrent posting count = %d, want 2", postingCount)
	}

	var wantTotal int64
	for _, amount := range amounts {
		wantTotal += amount
	}
	var debitTotal, creditTotal, debitBalance int64
	if err := env.pool.QueryRow(env.ctx, `
		SELECT debit_total_minor, credit_total_minor, balance_minor
		FROM ledger.account_balances
		WHERE account_id = $1 AND currency = 'USD'
	`, "customer_funds:"+customerBID).Scan(&debitTotal, &creditTotal, &debitBalance); err != nil {
		t.Fatalf("select concurrent debit balance: %v", err)
	}
	if debitTotal != wantTotal || creditTotal != 0 || debitBalance != wantTotal {
		t.Fatalf("debit balance totals = debit %d credit %d balance %d, want %d/0/%d", debitTotal, creditTotal, debitBalance, wantTotal, wantTotal)
	}
	var clearingDebit, clearingCredit, clearingBalance int64
	if err := env.pool.QueryRow(env.ctx, `
		SELECT debit_total_minor, credit_total_minor, balance_minor
		FROM ledger.account_balances
		WHERE account_id = 'settlement_clearing:USD' AND currency = 'USD'
	`).Scan(&clearingDebit, &clearingCredit, &clearingBalance); err != nil {
		t.Fatalf("select concurrent clearing balance: %v", err)
	}
	if clearingDebit != 0 || clearingCredit != wantTotal || clearingBalance != -wantTotal {
		t.Fatalf("clearing balance totals = debit %d credit %d balance %d, want 0/%d/%d", clearingDebit, clearingCredit, clearingBalance, wantTotal, -wantTotal)
	}
}
