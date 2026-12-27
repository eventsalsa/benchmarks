//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/choreo"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgerpersist "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgercmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/schemaiso"
)

func TestChoreoTransferScenarios(t *testing.T) {
	env := sharedEnv
	base := context.Background()

	// 1. transfer-invalid-request-rejected
	t.Run("transfer-invalid-request-rejected", func(t *testing.T) {
		ctx := withActor(choreo.WithFlowKey(base, "transfer-invalid-request-rejected"), "TreasuryOperator")
		err := env.transfersCmdBus.Dispatch(ctx, &transferscmdsv1.InitiateTransfer{
			TransferId:               uuid.New().String(),
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "12345678",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              0, // invalid
			Currency:                 "USD",
			IdempotencyKey:           "idem-invalid-" + uuid.New().String(),
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		})
		if err == nil {
			t.Fatal("expected rejection for invalid transfer")
		}
	})

	// 2. transfer-duplicate-callback-noop
	t.Run("transfer-duplicate-callback-noop", func(t *testing.T) {
		srcID, dstID := uuid.New().String(), uuid.New().String()
		for _, id := range []string{srcID, dstID} {
			if err := env.fixtureLedgerCmdBus.Dispatch(base, &ledgercmdsv1.OpenAccount{
				AccountId:   id,
				Code:        "CB-" + id[:8],
				Name:        "CB Account",
				AccountType: ledgercmdsv1.AccountType_ACCOUNT_TYPE_ASSET,
				Currency:    "USD",
				OpenedBy:    "fixture",
				OpenedAt:    timestamppb.New(time.Now().UTC()),
			}); err != nil {
				t.Fatalf("open fixture account: %v", err)
			}
		}
		tid := uuid.New().String()
		beforeCalls := env.providerCalls.Load()
		ctx := withActor(choreo.WithFlowKey(base, "transfer-duplicate-callback-noop"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(ctx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          srcID,
			DestinationAccountId:     dstID,
			DestinationAccountNumber: "445566778899",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              12000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-dup-cb-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate: %v", err)
		}
		waitUntil(t, 10*time.Second, "payment submission", func() bool {
			return env.providerCalls.Load() > beforeCalls
		})

		cb := map[string]any{
			"transfer_id":  tid,
			"outcome":      "settled",
			"amount_minor": 12000,
			"currency":     "USD",
			"provider_ref": "prov-dup-1",
			"occurred_at":  time.Now().UTC(),
		}
		cbCtx := choreo.WithFlowKey(base, "transfer-duplicate-callback-noop")
		if code := env.sendSignedWebhook(cbCtx, cb); code != http.StatusAccepted {
			t.Fatalf("first callback code=%d", code)
		}
		if code := env.sendSignedWebhook(cbCtx, cb); code != http.StatusAccepted {
			t.Fatalf("duplicate callback code=%d", code)
		}
		waitUntil(t, 10*time.Second, "dup callback transfer completed", func() bool {
			got, err := query.Execute[*transfersqueriesv1.TransferSummary](base, env.queryBus, &transfersqueriesv1.GetTransfer{TransferId: tid})
			return err == nil && got.GetStatus() == "completed"
		})
	})

	// 3. transfer-settlement-failure
	t.Run("transfer-settlement-failure", func(t *testing.T) {
		tid := uuid.New().String()
		beforeCalls := env.providerCalls.Load()
		ctx := withActor(choreo.WithFlowKey(base, "transfer-settlement-failure"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(ctx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "556677889900",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              8000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-fail-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate: %v", err)
		}
		waitUntil(t, 10*time.Second, "payment submission (failure scenario)", func() bool {
			return env.providerCalls.Load() > beforeCalls
		})
		cbCtx := choreo.WithFlowKey(base, "transfer-settlement-failure")
		code := env.sendSignedWebhook(cbCtx, map[string]any{
			"transfer_id":  tid,
			"outcome":      "failed",
			"amount_minor": 8000,
			"currency":     "USD",
			"provider_ref": "prov-fail-1",
			"reason_code":  "declined",
			"occurred_at":  time.Now().UTC(),
		})
		if code != http.StatusAccepted {
			t.Fatalf("failed callback code=%d", code)
		}
		got, err := query.Execute[*transfersqueriesv1.TransferSummary](base, env.queryBus, &transfersqueriesv1.GetTransfer{TransferId: tid})
		if err != nil || got.GetStatus() != "failed" {
			t.Fatalf("expected failed status, got=%+v err=%v", got, err)
		}
	})

	// 4. transfer-cancel-before-settlement
	t.Run("transfer-cancel-before-settlement", func(t *testing.T) {
		tid := uuid.New().String()
		beforeCalls := env.providerCalls.Load()
		ctx := withActor(choreo.WithFlowKey(base, "transfer-cancel-before-settlement"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(ctx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "667788990011",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              4500,
			Currency:                 "USD",
			IdempotencyKey:           "idem-cancel-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate: %v", err)
		}
		waitUntil(t, 10*time.Second, "payment submission (cancel scenario)", func() bool {
			return env.providerCalls.Load() > beforeCalls
		})
		if err := env.transfersCmdBus.Dispatch(ctx, &transferscmdsv1.CancelTransfer{
			TransferId:  tid,
			CancelledBy: "TreasuryOperator",
			Reason:      "operator requested",
			CancelledAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("cancel: %v", err)
		}
		cbCtx := choreo.WithFlowKey(base, "transfer-cancel-before-settlement")
		code := env.sendSignedWebhook(cbCtx, map[string]any{
			"transfer_id":  tid,
			"outcome":      "settled",
			"amount_minor": 4500,
			"currency":     "USD",
			"provider_ref": "prov-cancel-1",
			"occurred_at":  time.Now().UTC(),
		})
		if code != http.StatusConflict {
			t.Fatalf("expected 409 on settled after cancel, got %d", code)
		}
	})

	// 5. transfer-bank-details-erasure
	t.Run("transfer-bank-details-erasure", func(t *testing.T) {
		tid := uuid.New().String()
		beforeCalls := env.providerCalls.Load()
		opCtx := withActor(choreo.WithFlowKey(base, "transfer-bank-details-erasure"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(opCtx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "CANARY-ERASE-987654321",
			DestinationRoutingNumber: "CANARY-ROUTE-111222333",
			AmountMinor:              3000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-erase-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate: %v", err)
		}
		waitUntil(t, 10*time.Second, "payment submission (erasure scenario)", func() bool {
			return env.providerCalls.Load() > beforeCalls
		})

		compCtx := withActor(choreo.WithFlowKey(base, "transfer-bank-details-erasure"), "ComplianceOfficer")
		eraseCmd := &transferscmdsv1.EraseBankDetails{
			TransferId: tid,
			ErasedBy:   "ComplianceOfficer",
			ErasedAt:   timestamppb.New(time.Now().UTC()),
		}
		if err := env.transfersCmdBus.Dispatch(compCtx, eraseCmd); err != nil {
			t.Fatalf("erase: %v", err)
		}
		// Repeat erase -> noop.
		if err := env.transfersCmdBus.Dispatch(compCtx, eraseCmd); err != nil {
			t.Fatalf("repeat erase noop: %v", err)
		}
	})

	// 6. payment-provider-submission-failure
	t.Run("payment-provider-submission-failure", func(t *testing.T) {
		env.rejectProvider.Store(true)
		t.Cleanup(func() { env.rejectProvider.Store(false) })
		beforeCalls := env.providerCalls.Load()
		tid := uuid.New().String()
		ctx := withActor(choreo.WithFlowKey(base, "payment-provider-submission-failure"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(ctx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "991122334455",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              900,
			Currency:                 "USD",
			IdempotencyKey:           "idem-provfail-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate: %v", err)
		}
		waitUntil(t, 10*time.Second, "rejected provider call", func() bool {
			return env.providerCalls.Load() > beforeCalls
		})
		waitUntil(t, 10*time.Second, "consumer dlq entry for provider rejection", func() bool {
			var cnt int
			_ = env.adminPool.QueryRow(base, `SELECT COUNT(*) FROM transfers.dlq_entries WHERE subject_id = $1`, tid).Scan(&cnt)
			return cnt >= 1
		})
	})
}

func TestChoreoLedgerScenarios(t *testing.T) {
	env := sharedEnv
	base := context.Background()

	// 7. open-and-close-zero-balance-account
	t.Run("open-and-close-zero-balance-account", func(t *testing.T) {
		aid := uuid.New().String()
		ctx := withActor(choreo.WithFlowKey(base, "open-and-close-zero-balance-account"), "TreasuryOperator")
		if err := env.ledgerCmdBus.Dispatch(ctx, &ledgercmdsv1.OpenAccount{
			AccountId:   aid,
			Code:        "TEMP-" + aid[:8],
			Name:        "Temporary Account",
			AccountType: ledgercmdsv1.AccountType_ACCOUNT_TYPE_ASSET,
			Currency:    "USD",
			OpenedBy:    "TreasuryOperator",
			OpenedAt:    timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("open: %v", err)
		}
		if err := env.ledgerCmdBus.Dispatch(ctx, &ledgercmdsv1.CloseAccount{
			AccountId: aid,
			ClosedBy:  "TreasuryOperator",
			Reason:    "no longer needed",
			ClosedAt:  timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("close: %v", err)
		}
	})

	// 8. manual-balanced-journal-entry
	t.Run("manual-balanced-journal-entry", func(t *testing.T) {
		a1, a2 := uuid.New().String(), uuid.New().String()
		eid := uuid.New().String()
		ctx := withActor(choreo.WithFlowKey(base, "manual-balanced-journal-entry"), "TreasuryOperator")
		if err := env.ledgerCmdBus.Dispatch(ctx, &ledgercmdsv1.OpenAccount{
			AccountId:   a1,
			Code:        "MAN-" + a1[:8],
			Name:        "Manual A",
			AccountType: ledgercmdsv1.AccountType_ACCOUNT_TYPE_ASSET,
			Currency:    "USD",
			OpenedBy:    "TreasuryOperator",
			OpenedAt:    timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("open A: %v", err)
		}
		if err := env.fixtureLedgerCmdBus.Dispatch(base, &ledgercmdsv1.OpenAccount{
			AccountId:   a2,
			Code:        "MAN-" + a2[:8],
			Name:        "Manual B",
			AccountType: ledgercmdsv1.AccountType_ACCOUNT_TYPE_ASSET,
			Currency:    "USD",
			OpenedBy:    "fixture",
			OpenedAt:    timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("open B fixture: %v", err)
		}
		if err := env.ledgerCmdBus.Dispatch(ctx, &ledgercmdsv1.PostJournalEntry{
			EntryId:        eid,
			IdempotencyKey: "manual-" + eid,
			Currency:       "USD",
			Description:    "manual balanced entry",
			PostedBy:       "TreasuryOperator",
			PostedAt:       timestamppb.New(time.Now().UTC()),
			Lines: []*ledgercmdsv1.JournalLineInput{
				{AccountId: a1, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_DEBIT, AmountMinor: 1500, Currency: "USD"},
				{AccountId: a2, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_CREDIT, AmountMinor: 1500, Currency: "USD"},
			},
		}); err != nil {
			t.Fatalf("post: %v", err)
		}
	})

	// 9. unbalanced-journal-entry-rejected
	t.Run("unbalanced-journal-entry-rejected", func(t *testing.T) {
		ctx := withActor(choreo.WithFlowKey(base, "unbalanced-journal-entry-rejected"), "TreasuryOperator")
		err := env.ledgerCmdBus.Dispatch(ctx, &ledgercmdsv1.PostJournalEntry{
			EntryId:        uuid.New().String(),
			IdempotencyKey: "unbal-" + uuid.New().String(),
			Currency:       "USD",
			PostedBy:       "TreasuryOperator",
			PostedAt:       timestamppb.New(time.Now().UTC()),
			Lines: []*ledgercmdsv1.JournalLineInput{
				{AccountId: uuid.New().String(), Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_DEBIT, AmountMinor: 1000, Currency: "USD"},
				{AccountId: uuid.New().String(), Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_CREDIT, AmountMinor: 900, Currency: "USD"},
			},
		})
		if err == nil {
			t.Fatal("expected rejection for unbalanced entry")
		}
	})

	// 10. duplicate-journal-entry-noop
	t.Run("duplicate-journal-entry-noop", func(t *testing.T) {
		a1, a2 := uuid.New().String(), uuid.New().String()
		eid := uuid.New().String()
		for _, id := range []string{a1, a2} {
			if err := env.fixtureLedgerCmdBus.Dispatch(base, &ledgercmdsv1.OpenAccount{
				AccountId:   id,
				Code:        "DUP-" + id[:8],
				Name:        "Dup Account",
				AccountType: ledgercmdsv1.AccountType_ACCOUNT_TYPE_ASSET,
				Currency:    "USD",
				OpenedBy:    "fixture",
				OpenedAt:    timestamppb.New(time.Now().UTC()),
			}); err != nil {
				t.Fatalf("open: %v", err)
			}
		}
		ctx := withActor(choreo.WithFlowKey(base, "duplicate-journal-entry-noop"), "TreasuryOperator")
		cmd := &ledgercmdsv1.PostJournalEntry{
			EntryId:        eid,
			IdempotencyKey: "dup-" + eid,
			Currency:       "USD",
			Description:    "idempotent",
			PostedBy:       "TreasuryOperator",
			PostedAt:       timestamppb.New(time.Now().UTC()),
			Lines: []*ledgercmdsv1.JournalLineInput{
				{AccountId: a1, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_DEBIT, AmountMinor: 750, Currency: "USD"},
				{AccountId: a2, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_CREDIT, AmountMinor: 750, Currency: "USD"},
			},
		}
		if err := env.ledgerCmdBus.Dispatch(ctx, cmd); err != nil {
			t.Fatalf("first post: %v", err)
		}
		if err := env.ledgerCmdBus.Dispatch(ctx, cmd); err != nil {
			t.Fatalf("duplicate post noop: %v", err)
		}
	})
}

func TestChoreoJourneyTransferSettlement(t *testing.T) {
	env := sharedEnv
	base := context.Background()

	// Setup open accounts (untraced fixture).
	srcID, dstID := uuid.New().String(), uuid.New().String()
	for _, item := range []struct {
		id, code string
	}{{srcID, "JRN-SRC-" + srcID[:6]}, {dstID, "JRN-DST-" + dstID[:6]}} {
		if err := env.fixtureLedgerCmdBus.Dispatch(base, &ledgercmdsv1.OpenAccount{
			AccountId:   item.id,
			Code:        item.code,
			Name:        item.code,
			AccountType: ledgercmdsv1.AccountType_ACCOUNT_TYPE_ASSET,
			Currency:    "USD",
			OpenedBy:    "fixture",
			OpenedAt:    timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("open account %s: %v", item.code, err)
		}
	}

	// 11. transfer-settlement-posts-ledger-and-notifies
	tid := uuid.New().String()
	beforeCalls := env.providerCalls.Load()
	ctx := withActor(choreo.WithFlowKey(base, "transfer-settlement-posts-ledger-and-notifies"), "TreasuryOperator")
	if err := env.transfersCmdBus.Dispatch(ctx, &transferscmdsv1.InitiateTransfer{
		TransferId:               tid,
		SourceAccountId:          srcID,
		DestinationAccountId:     dstID,
		DestinationAccountNumber: "CANARY-JOURNEY-777888",
		DestinationRoutingNumber: "CANARY-ROUTE-444555",
		AmountMinor:              25000,
		Currency:                 "USD",
		IdempotencyKey:           "idem-journey-" + tid,
		InitiatedBy:              "TreasuryOperator",
		InitiatedAt:              timestamppb.New(time.Now().UTC()),
	}); err != nil {
		t.Fatalf("initiate: %v", err)
	}
	waitUntil(t, 10*time.Second, "payment submission (journey)", func() bool {
		return env.providerCalls.Load() > beforeCalls
	})

	cbCtx := choreo.WithFlowKey(base, "transfer-settlement-posts-ledger-and-notifies")
	if code := env.sendSignedWebhook(cbCtx, map[string]any{
		"transfer_id":  tid,
		"outcome":      "settled",
		"amount_minor": 25000,
		"currency":     "USD",
		"provider_ref": "prov-journey-1",
		"occurred_at":  time.Now().UTC(),
	}); code != http.StatusAccepted {
		t.Fatalf("webhook code=%d", code)
	}

	waitUntil(t, 15*time.Second, "transfer completed with journal_entry_id", func() bool {
		got, err := query.Execute[*transfersqueriesv1.TransferSummary](base, env.queryBus, &transfersqueriesv1.GetTransfer{TransferId: tid})
		return err == nil && got.GetStatus() == "completed" && got.GetJournalEntryId() != ""
	})

	// Assert balanced ledger posting and exact balances.
	srcAcct, err := query.Execute[*ledgerqueriesv1.AccountBalance](base, env.queryBus, &ledgerqueriesv1.GetAccount{AccountId: srcID})
	if err != nil || srcAcct.GetBalanceMinor() != -25000 {
		t.Fatalf("source asset balance got=%+v err=%v", srcAcct, err)
	}
	dstAcct, err := query.Execute[*ledgerqueriesv1.AccountBalance](base, env.queryBus, &ledgerqueriesv1.GetAccount{AccountId: dstID})
	if err != nil || dstAcct.GetBalanceMinor() != 25000 {
		t.Fatalf("dest asset balance got=%+v err=%v", dstAcct, err)
	}

	// Assert customer_notified.v1 published strictly with no sensitive canary bytes.
	waitUntil(t, 10*time.Second, "customer_notified.v1 published", func() bool {
		env.notifiedMu.Lock()
		defer env.notifiedMu.Unlock()
		for _, payload := range env.notifiedMsgs {
			if strings.Contains(string(payload), tid) {
				if strings.Contains(string(payload), "CANARY-JOURNEY-777888") || strings.Contains(string(payload), "CANARY-ROUTE-444555") {
					t.Fatalf("plaintext canary leaked in customer_notified.v1 payload")
				}
				return true
			}
		}
		return false
	})
}

func TestUntracedConfidentialityAndSchemaIsolation(t *testing.T) {
	env := sharedEnv
	ctx := context.Background()

	// Verify canary secrecy in DB + replay-safe redaction after erasure.
	var leakCount int
	if err := env.adminPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM transfers.events WHERE encode(payload, 'escape') LIKE '%CANARY-ERASE-987654321%'
	`).Scan(&leakCount); err != nil || leakCount != 0 {
		t.Fatalf("plaintext canary found in transfers.events: count=%d err=%v", leakCount, err)
	}
	if err := env.adminPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM transfers.transfer_summaries WHERE row_to_json(transfer_summaries)::text LIKE '%CANARY-ERASE-987654321%'
	`).Scan(&leakCount); err != nil || leakCount != 0 {
		t.Fatalf("plaintext canary found in transfer_summaries: count=%d err=%v", leakCount, err)
	}

	// Replay erased stream directly via TransferEventCodec -> must redact without error.
	var tid string
	if err := env.adminPool.QueryRow(ctx, `
		SELECT transfer_id FROM transfers.transfer_summaries WHERE bank_details_erased = TRUE LIMIT 1
	`).Scan(&tid); err != nil {
		t.Fatalf("find erased transfer: %v", err)
	}
	tRW, _ := schemaiso.NewRoleScopedPool(env.appRWPool, "transfers_rw")
	tx, err := tRW.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	events, _, err := env.tRT.Repo.LoadTx(ctx, tx, tid)
	if err != nil || len(events) == 0 {
		t.Fatalf("replay erased stream failed: len=%d err=%v", len(events), err)
	}

	// Verify cross-schema role isolation: transfers_ro MUST NOT read ledger.account_balances.
	tRO, _ := schemaiso.NewRoleScopedPool(env.appROPool, "transfers_ro")
	roTx, err := tRO.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin ro tx: %v", err)
	}
	defer func() { _ = roTx.Rollback(ctx) }()
	var dummy int
	if err := roTx.QueryRow(ctx, `SELECT COUNT(*) FROM ledger.account_balances`).Scan(&dummy); err == nil {
		t.Fatal("expected permission denied when transfers_ro reads ledger.account_balances")
	}
}

func TestLedgerSnapshotsAndEntryIdempotency(t *testing.T) {
	env := sharedEnv
	ctx := context.Background()

	// Build an untraced LedgerRuntime with snapshot every 1 to verify snapshot load/save wiring
	// for both CloseAccountHandler and PostJournalEntryHandler against real ledger.snapshots.
	lRW, _ := schemaiso.NewRoleScopedPool(env.appRWPool, "ledger_rw")
	lRO, _ := schemaiso.NewRoleScopedPool(env.appROPool, "ledger_ro")
	snapStore, err := ledgerpersist.NewSnapshotStore()
	if err != nil {
		t.Fatalf("new snapshot store: %v", err)
	}
	codec, err := ledgerpersist.NewEventCodec()
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}
	balProj := &ledgerproj.AccountBalancesProjection{}
	entryProj := &ledgerproj.LedgerEntriesProjection{}
	rt, err := ledgercqrs.NewLedgerRuntime(ledgercqrs.Dependencies{
		RWDB:                    lRW,
		RODB:                    lRO,
		EventStore:              ledgerpersist.NewEventStore(),
		SnapshotStore:           snapStore,
		Codec:                   codec,
		AccountProjections:      []cqrspostgres.Projection{balProj},
		JournalEntryProjections: []cqrspostgres.Projection{balProj, entryProj},
		AccountSnapshotEvery:    1,
		EntrySnapshotEvery:      1,
	})
	if err != nil {
		t.Fatalf("new ledger runtime: %v", err)
	}

	openH, _ := ledgercqrs.NewOpenAccountHandler(rt)
	closeH := ledgercqrs.NewCloseAccountHandler(rt)
	postH := ledgercqrs.NewPostJournalEntryHandler(rt)

	// Open + Close account -> both emit snapshot rows in ledger.snapshots.
	a1, a2, aClose := uuid.New().String(), uuid.New().String(), uuid.New().String()
	for _, id := range []string{a1, a2, aClose} {
		if err := openH.Handle(ctx, &ledgercmdsv1.OpenAccount{
			AccountId: id, Code: "SNP-" + id[:8], Name: "Snap Test",
			AccountType: ledgercmdsv1.AccountType_ACCOUNT_TYPE_ASSET, Currency: "USD",
			OpenedBy: "test", OpenedAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("open account: %v", err)
		}
	}
	if err := closeH.Handle(ctx, &ledgercmdsv1.CloseAccount{
		AccountId: aClose, ClosedBy: "test", Reason: "snap test",
		ClosedAt: timestamppb.New(time.Now().UTC()),
	}); err != nil {
		t.Fatalf("close account: %v", err)
	}
	var acctSnapVer int64
	if err := env.adminPool.QueryRow(ctx, `
		SELECT stream_version FROM ledger.snapshots WHERE stream_type = 'account' AND stream_id = $1
	`, aClose).Scan(&acctSnapVer); err != nil || acctSnapVer != 2 {
		t.Fatalf("expected account snapshot at version 2, got ver=%d err=%v", acctSnapVer, err)
	}

	// PostJournalEntry -> saves snapshot at version 1.
	entryID := uuid.New().String()
	idemKey := "idem-snap-" + entryID
	cmd := &ledgercmdsv1.PostJournalEntry{
		EntryId: entryID, IdempotencyKey: idemKey, Currency: "USD",
		Description: "snap entry", PostedBy: "test", PostedAt: timestamppb.New(time.Now().UTC()),
		Lines: []*ledgercmdsv1.JournalLineInput{
			{AccountId: a1, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_DEBIT, AmountMinor: 1000, Currency: "USD"},
			{AccountId: a2, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_CREDIT, AmountMinor: 1000, Currency: "USD"},
		},
	}
	if err := postH.Handle(ctx, cmd); err != nil {
		t.Fatalf("post entry: %v", err)
	}
	var entrySnapVer int64
	if err := env.adminPool.QueryRow(ctx, `
		SELECT stream_version FROM ledger.snapshots WHERE stream_type = 'journal_entry' AND stream_id = $1
	`, entryID).Scan(&entrySnapVer); err != nil || entrySnapVer != 1 {
		t.Fatalf("expected journal_entry snapshot at version 1, got ver=%d err=%v", entrySnapVer, err)
	}

	// Retry with DIFFERENT explicit entry_id and IDENTICAL payload -> idempotent noop returning canonical entry_id.
	retrySame := &ledgercmdsv1.PostJournalEntry{
		EntryId: uuid.New().String(), IdempotencyKey: idemKey, Currency: "USD",
		Description: "snap entry", PostedBy: "test", PostedAt: timestamppb.New(time.Now().UTC()),
		Lines: cmd.Lines,
	}
	if err := postH.Handle(ctx, retrySame); err != nil {
		t.Fatalf("expected idempotent noop on different entry_id + same idempotency_key, got %v", err)
	}
	if retrySame.GetEntryId() != entryID {
		t.Fatalf("expected canonical entry_id %s, got %s", entryID, retrySame.GetEntryId())
	}

	// Retry with same idempotency_key and DIFFERENT amount -> conflict.
	retryDiff := &ledgercmdsv1.PostJournalEntry{
		EntryId: uuid.New().String(), IdempotencyKey: idemKey, Currency: "USD",
		Description: "snap entry", PostedBy: "test", PostedAt: timestamppb.New(time.Now().UTC()),
		Lines: []*ledgercmdsv1.JournalLineInput{
			{AccountId: a1, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_DEBIT, AmountMinor: 9999, Currency: "USD"},
			{AccountId: a2, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_CREDIT, AmountMinor: 9999, Currency: "USD"},
		},
	}
	if err := postH.Handle(ctx, retryDiff); err == nil {
		t.Fatal("expected conflict on differing payload with same idempotency_key")
	}

	// Duplicate explicit transfer_id with DIFFERENT idempotency_key -> conflict (409).
	dupTID := uuid.New().String()
	tInit := &transferscmdsv1.InitiateTransfer{
		TransferId: dupTID, SourceAccountId: a1, DestinationAccountId: a2,
		DestinationAccountNumber: "12345678", DestinationRoutingNumber: "021000021",
		AmountMinor: 100, Currency: "USD", IdempotencyKey: "dup-tid-k1-" + dupTID,
		InitiatedBy: "test", InitiatedAt: timestamppb.New(time.Now().UTC()),
	}
	untracedBus := env.fixtureTransfersCmdBus
	if err := untracedBus.Dispatch(ctx, tInit); err != nil {
		t.Fatalf("first initiate: %v", err)
	}
	tInitDup := &transferscmdsv1.InitiateTransfer{
		TransferId: dupTID, SourceAccountId: a1, DestinationAccountId: a2,
		DestinationAccountNumber: "12345678", DestinationRoutingNumber: "021000021",
		AmountMinor: 100, Currency: "USD", IdempotencyKey: "dup-tid-k2-" + dupTID,
		InitiatedBy: "test", InitiatedAt: timestamppb.New(time.Now().UTC()),
	}
	err = untracedBus.Dispatch(ctx, tInitDup)
	if !errors.Is(err, transferspublic.ErrConflict) {
		t.Fatalf("expected conflict on duplicate transfer_id with different idempotency_key, got %v", err)
	}
	_ = ledgerpublic.ErrConflict
}
