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
	"eventsalsa.dev/store"

	ledgereventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	ledgereventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v2"
	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgerpersist "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgercmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transfersdomain "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	transferseventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	transferspersist "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transfersproj "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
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
	balProj, _ := ledgerproj.NewAccountBalancesProjection()
	entryProj, _ := ledgerproj.NewLedgerEntriesProjection()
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

func TestChoreoRelease2Scenarios(t *testing.T) {
	env := sharedEnv
	base := context.Background()

	// 12. high-value-transfer-approved-and-dispatched
	t.Run("high-value-transfer-approved-and-dispatched", func(t *testing.T) {
		tid := uuid.New().String()
		beforeCalls := env.providerCalls.Load()
		opCtx := withActor(choreo.WithFlowKey(base, "high-value-transfer-approved-and-dispatched"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(opCtx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "CANARY-HV-100001",
			DestinationRoutingNumber: "CANARY-HV-RT-01",
			AmountMinor:              1_500_000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-hv-approve-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate high-value: %v", err)
		}
		got, err := query.Execute[*transfersqueriesv1.TransferSummary](base, env.queryBus, &transfersqueriesv1.GetTransfer{TransferId: tid})
		if err != nil || got.GetStatus() != transfersdomain.StatusPendingApproval || !got.GetRequiresApproval() {
			t.Fatalf("expected pending_approval with requires_approval=true, got=%+v err=%v", got, err)
		}

		// Approve by distinct TreasuryApprover -> dispatched to PaymentProvider.
		appCtx := withActor(choreo.WithFlowKey(base, "high-value-transfer-approved-and-dispatched"), "TreasuryApprover")
		if err := env.transfersCmdBus.Dispatch(appCtx, &transferscmdsv1.ApproveTransfer{
			TransferId: tid,
			ApprovedBy: "TreasuryApprover",
			Reason:     "board authorized",
			ApprovedAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("approve high-value: %v", err)
		}
		waitUntil(t, 10*time.Second, "approved high-value transfer dispatched", func() bool {
			return env.providerCalls.Load() > beforeCalls
		})
		got, err = query.Execute[*transfersqueriesv1.TransferSummary](base, env.queryBus, &transfersqueriesv1.GetTransfer{TransferId: tid})
		if err != nil || got.GetStatus() != transfersdomain.StatusPendingSettlement || got.GetApprovedBy() != "TreasuryApprover" {
			t.Fatalf("expected pending_settlement after approval, got=%+v err=%v", got, err)
		}
	})

	// 13. high-value-transfer-rejected-terminal
	t.Run("high-value-transfer-rejected-terminal", func(t *testing.T) {
		tid := uuid.New().String()
		opCtx := withActor(choreo.WithFlowKey(base, "high-value-transfer-rejected-terminal"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(opCtx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "112233445566",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              2_000_000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-hv-reject-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate high-value reject: %v", err)
		}
		appCtx := withActor(choreo.WithFlowKey(base, "high-value-transfer-rejected-terminal"), "TreasuryApprover")
		if err := env.transfersCmdBus.Dispatch(appCtx, &transferscmdsv1.RejectTransfer{
			TransferId: tid,
			RejectedBy: "TreasuryApprover",
			Reason:     "policy breach",
			RejectedAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("reject high-value: %v", err)
		}
		cbCtx := choreo.WithFlowKey(base, "high-value-transfer-rejected-terminal")
		if code := env.sendSignedWebhook(cbCtx, map[string]any{
			"transfer_id":  tid,
			"outcome":      "settled",
			"amount_minor": 2_000_000,
			"currency":     "USD",
			"provider_ref": "prov-rej-1",
			"occurred_at":  time.Now().UTC(),
		}); code != http.StatusConflict {
			t.Fatalf("expected 409 callback on rejected transfer, got %d", code)
		}
	})

	// 14. high-value-self-approval-forbidden
	t.Run("high-value-self-approval-forbidden", func(t *testing.T) {
		tid := uuid.New().String()
		opCtx := withActor(choreo.WithFlowKey(base, "high-value-self-approval-forbidden"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(opCtx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "223344556677",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              1_250_000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-hv-self-" + tid,
			InitiatedBy:              "same-actor",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate self-approval: %v", err)
		}
		appCtx := withActor(choreo.WithFlowKey(base, "high-value-self-approval-forbidden"), "TreasuryApprover")
		err := env.transfersCmdBus.Dispatch(appCtx, &transferscmdsv1.ApproveTransfer{
			TransferId: tid,
			ApprovedBy: "same-actor",
			Reason:     "self",
			ApprovedAt: timestamppb.New(time.Now().UTC()),
		})
		if !errors.Is(err, transferspublic.ErrConflict) {
			t.Fatalf("expected conflict on self-approval, got %v", err)
		}
	})

	// 15. reverse-non-settled-transfer-rejected
	t.Run("reverse-non-settled-transfer-rejected", func(t *testing.T) {
		tid := uuid.New().String()
		beforeCalls := env.providerCalls.Load()
		opCtx := withActor(choreo.WithFlowKey(base, "reverse-non-settled-transfer-rejected"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(opCtx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          uuid.New().String(),
			DestinationAccountId:     uuid.New().String(),
			DestinationAccountNumber: "334455667788",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              5000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-rev-nonsettled-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate: %v", err)
		}
		waitUntil(t, 10*time.Second, "payment submission (reverse non-settled)", func() bool {
			return env.providerCalls.Load() > beforeCalls
		})
		appCtx := withActor(choreo.WithFlowKey(base, "reverse-non-settled-transfer-rejected"), "TreasuryApprover")
		err := env.transfersCmdBus.Dispatch(appCtx, &transferscmdsv1.ReverseTransfer{
			TransferId: tid,
			ReversedBy: "TreasuryApprover",
			Reason:     "not settled yet",
			ReversedAt: timestamppb.New(time.Now().UTC()),
		})
		if !errors.Is(err, transferspublic.ErrConflict) {
			t.Fatalf("expected conflict reversing non-settled transfer, got %v", err)
		}
	})

	// 16. transfer-reversal-posts-balanced-counter-entry
	t.Run("transfer-reversal-posts-balanced-counter-entry", func(t *testing.T) {
		srcID, dstID := uuid.New().String(), uuid.New().String()
		for _, item := range []struct{ id, code string }{
			{srcID, "REV-SRC-" + srcID[:6]},
			{dstID, "REV-DST-" + dstID[:6]},
		} {
			if err := env.fixtureLedgerCmdBus.Dispatch(base, &ledgercmdsv1.OpenAccount{
				AccountId:   item.id,
				Code:        item.code,
				Name:        item.code,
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
		opCtx := withActor(choreo.WithFlowKey(base, "transfer-reversal-posts-balanced-counter-entry"), "TreasuryOperator")
		if err := env.transfersCmdBus.Dispatch(opCtx, &transferscmdsv1.InitiateTransfer{
			TransferId:               tid,
			SourceAccountId:          srcID,
			DestinationAccountId:     dstID,
			DestinationAccountNumber: "CANARY-REV-888999",
			DestinationRoutingNumber: "CANARY-REV-RT-99",
			AmountMinor:              30000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-rev-journey-" + tid,
			InitiatedBy:              "TreasuryOperator",
			InitiatedAt:              timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("initiate: %v", err)
		}
		waitUntil(t, 10*time.Second, "payment submission (reversal journey)", func() bool {
			return env.providerCalls.Load() > beforeCalls
		})

		cbCtx := choreo.WithFlowKey(base, "transfer-reversal-posts-balanced-counter-entry")
		if code := env.sendSignedWebhook(cbCtx, map[string]any{
			"transfer_id":  tid,
			"outcome":      "settled",
			"amount_minor": 30000,
			"currency":     "USD",
			"provider_ref": "prov-rev-1",
			"occurred_at":  time.Now().UTC(),
		}); code != http.StatusAccepted {
			t.Fatalf("webhook code=%d", code)
		}
		waitUntil(t, 15*time.Second, "transfer completed before reversal", func() bool {
			got, err := query.Execute[*transfersqueriesv1.TransferSummary](base, env.queryBus, &transfersqueriesv1.GetTransfer{TransferId: tid})
			return err == nil && got.GetStatus() == transfersdomain.StatusCompleted && got.GetJournalEntryId() != ""
		})

		revCtx := withActor(choreo.WithFlowKey(base, "transfer-reversal-posts-balanced-counter-entry"), "TreasuryApprover")
		revCmd := &transferscmdsv1.ReverseTransfer{
			TransferId: tid,
			ReversedBy: "TreasuryApprover",
			Reason:     "duplicate instruction",
			ReversedAt: timestamppb.New(time.Now().UTC()),
		}
		if err := env.transfersCmdBus.Dispatch(revCtx, revCmd); err != nil {
			t.Fatalf("reverse transfer: %v", err)
		}
		waitUntil(t, 15*time.Second, "transfer reversed with reversal_journal_entry_id", func() bool {
			got, err := query.Execute[*transfersqueriesv1.TransferSummary](base, env.queryBus, &transfersqueriesv1.GetTransfer{TransferId: tid})
			return err == nil && got.GetStatus() == transfersdomain.StatusReversed && got.GetReversalJournalEntryId() != ""
		})

		// Duplicate ReverseTransfer with same reason -> noop.
		if err := env.transfersCmdBus.Dispatch(revCtx, revCmd); err != nil {
			t.Fatalf("duplicate reverse noop failed: %v", err)
		}

		// Net balances restored to 0!
		srcAcct, err := query.Execute[*ledgerqueriesv1.AccountBalance](base, env.queryBus, &ledgerqueriesv1.GetAccount{AccountId: srcID})
		if err != nil || srcAcct.GetBalanceMinor() != 0 {
			t.Fatalf("expected source balance restored to 0, got=%+v err=%v", srcAcct, err)
		}
		dstAcct, err := query.Execute[*ledgerqueriesv1.AccountBalance](base, env.queryBus, &ledgerqueriesv1.GetAccount{AccountId: dstID})
		if err != nil || dstAcct.GetBalanceMinor() != 0 {
			t.Fatalf("expected dest balance restored to 0, got=%+v err=%v", dstAcct, err)
		}

		// customer_reversal_notified.v1 published without canary bytes.
		waitUntil(t, 10*time.Second, "customer_reversal_notified.v1 published", func() bool {
			env.reversalNotifiedMu.Lock()
			defer env.reversalNotifiedMu.Unlock()
			for _, payload := range env.reversalNotifiedMsgs {
				if strings.Contains(string(payload), tid) {
					if strings.Contains(string(payload), "CANARY-REV-888999") || strings.Contains(string(payload), "CANARY-REV-RT-99") {
						t.Fatalf("plaintext canary leaked in customer_reversal_notified.v1")
					}
					return true
				}
			}
			return false
		})
	})
}

func TestRelease1BackwardCompatibilityUpgrade(t *testing.T) {
	env := sharedEnv
	ctx := context.Background()

	// 1. Persist genuine Release 1 TransferInitiated v1 events (one active, one erased).
	tRW, _ := schemaiso.NewRoleScopedPool(env.appRWPool, "transfers_rw")
	tRawStore := transferspersist.NewEventStore()
	v1TID := uuid.New().String()
	v1ErasedTID := uuid.New().String()
	now := time.Now().UTC().Truncate(time.Microsecond)

	for _, item := range []struct {
		tid, acctNum, routingNum string
		erase                    bool
	}{
		{v1TID, "R1-ACCT-123456", "R1-ROUTE-987654", false},
		{v1ErasedTID, "R1-ERASED-654321", "R1-ERASED-RT-111", true},
	} {
		err := cqrspostgres.InTx(ctx, tRW, func(txCtx context.Context, tx pgx.Tx) error {
			if _, kErr := env.encBundle.KeyStore.CreateKey(txCtx, tx, transferspersist.EncryptionScopeBankDetails, item.tid); kErr != nil {
				return kErr
			}
			v1Ev := transferseventsv1.TransferInitiated{
				TransferID:               item.tid,
				SourceAccountID:          uuid.New().String(),
				DestinationAccountID:     uuid.New().String(),
				DestinationAccountNumber: item.acctNum,
				DestinationRoutingNumber: item.routingNum,
				DestinationAccountLast4:  item.acctNum[len(item.acctNum)-4:],
				AmountMinor:              7700,
				Currency:                 "USD",
				IdempotencyKey:           "r1-idem-" + item.tid,
				InitiatedBy:              "r1-operator",
				InitiatedAt:              now,
			}
			esEvents, encErr := env.transfersCodec.Encode(txCtx, tx, transferspersist.StreamTypeTransfer, item.tid, []any{v1Ev})
			if encErr != nil {
				return encErr
			}
			res, appErr := tRawStore.Append(txCtx, tx, store.NoStream(), esEvents)
			if appErr != nil {
				return appErr
			}
			// Project through Release 2 TransferSummariesProjection (DecodeRedacted + v1->v2 upcast).
			proj, _ := transfersproj.NewTransferSummariesProjection(env.transfersCodec)
			if pErr := proj.Handle(txCtx, tx, res.Events[0]); pErr != nil {
				return pErr
			}
			if item.erase {
				if dErr := env.encBundle.KeyStore.DestroyKeys(txCtx, tx, transferspersist.EncryptionScopeBankDetails, item.tid); dErr != nil {
					return dErr
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("seed Release 1 transfer v1 (%s): %v", item.tid, err)
		}
	}

	// Verify active v1 event decrypts and upcasts cleanly to v2 with RequiresApproval=false.
	err := cqrspostgres.InReadTx(ctx, tRW, func(txCtx context.Context, tx pgx.Tx) error {
		loaded, _, lErr := env.tRT.Repo.LoadTx(txCtx, tx, v1TID)
		if lErr != nil || len(loaded) != 1 {
			t.Fatalf("load active v1 transfer: len=%d err=%v", len(loaded), lErr)
		}
		v2Ev, ok := loaded[0].(transferseventsv2.TransferInitiated)
		if !ok {
			t.Fatalf("expected upcasted v2.TransferInitiated, got %T", loaded[0])
		}
		if v2Ev.RequiresApproval || v2Ev.DestinationAccountNumber != "R1-ACCT-123456" {
			t.Fatalf("unexpected upcasted active v1 transfer: %+v", v2Ev)
		}

		// Verify erased v1 event replays cleanly with redacted bank details.
		erasedLoaded, _, eErr := env.tRT.Repo.LoadTx(txCtx, tx, v1ErasedTID)
		if eErr != nil || len(erasedLoaded) != 1 {
			t.Fatalf("load erased v1 transfer: len=%d err=%v", len(erasedLoaded), eErr)
		}
		erasedV2, ok := erasedLoaded[0].(transferseventsv2.TransferInitiated)
		if !ok || erasedV2.DestinationAccountNumber != "" || erasedV2.DestinationRoutingNumber != "" || erasedV2.RequiresApproval {
			t.Fatalf("unexpected upcasted erased v1 transfer: %+v", erasedV2)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read tx failed: %v", err)
	}

	// 2. Persist genuine Release 1 JournalEntryPosted v1 events (settlement & manual).
	lRW, _ := schemaiso.NewRoleScopedPool(env.appRWPool, "ledger_rw")
	a1, a2 := uuid.New().String(), uuid.New().String()
	for _, id := range []string{a1, a2} {
		if err := env.fixtureLedgerCmdBus.Dispatch(ctx, &ledgercmdsv1.OpenAccount{
			AccountId: id, Code: "R1-" + id[:8], Name: "R1 Account",
			AccountType: ledgercmdsv1.AccountType_ACCOUNT_TYPE_ASSET, Currency: "USD",
			OpenedBy: "r1-op", OpenedAt: timestamppb.New(now),
		}); err != nil {
			t.Fatalf("open r1 account: %v", err)
		}
	}
	lRawStore := ledgerpersist.NewEventStore()
	srcTID := uuid.New().String()
	settleEID := uuid.New().String()
	manualEID := uuid.New().String()
	dec, _ := ledgerpersist.NewEventDecoder()
	for _, tc := range []struct {
		entryID  string
		srcPtr   *string
		wantType string
		postedAt time.Time
	}{
		{settleEID, &srcTID, "settlement", now.Add(-2 * time.Minute)},
		{manualEID, nil, "manual", now.Add(-1 * time.Minute)},
	} {
		err := cqrspostgres.InTx(ctx, lRW, func(txCtx context.Context, tx pgx.Tx) error {
			v1Ev := ledgereventsv1.JournalEntryPosted{
				EntryID:          tc.entryID,
				SourceTransferID: tc.srcPtr,
				IdempotencyKey:   "r1-je-" + tc.entryID,
				Currency:         "USD",
				TotalMinor:       5000,
				Description:      "r1 entry " + tc.wantType,
				PostedBy:         "r1-op",
				PostedAt:         tc.postedAt,
				Lines: []ledgereventsv1.JournalLine{
					{AccountID: a1, Direction: "debit", AmountMinor: 5000, Currency: "USD"},
					{AccountID: a2, Direction: "credit", AmountMinor: 5000, Currency: "USD"},
				},
			}
			esEvents, err := ledgerpersist.ToESEvents(ledgerpersist.StreamTypeJournalEntry, tc.entryID, []ledgereventsv1.JournalEntryPosted{v1Ev})
			if err != nil {
				return err
			}
			res, err := lRawStore.Append(txCtx, tx, store.NoStream(), esEvents)
			if err != nil {
				return err
			}
			decoded, err := dec.Decode(res.Events[0])
			if err != nil {
				return err
			}
			v2Ev, ok := decoded.(ledgereventsv2.JournalEntryPosted)
			if !ok || v2Ev.EntryType != tc.wantType || v2Ev.ReversesEntryID != nil {
				t.Fatalf("expected upcasted %s v2 entry, got %#v", tc.wantType, decoded)
			}
			balProj, _ := ledgerproj.NewAccountBalancesProjection()
			entryProj, _ := ledgerproj.NewLedgerEntriesProjection()
			if err := balProj.Handle(txCtx, tx, res.Events[0]); err != nil {
				return err
			}
			return entryProj.Handle(txCtx, tx, res.Events[0])
		})
		if err != nil {
			t.Fatalf("seed Release 1 journal entry v1 (%s): %v", tc.wantType, err)
		}

		// Load historical v1 stream through EntrySnapRepo.Load (verifies ApplyBatch uses upcasting Decoder).
		if err := cqrspostgres.InReadTx(ctx, lRW, func(txCtx context.Context, tx pgx.Tx) error {
			loaded, lErr := env.lRT.EntrySnapRepo.Load(txCtx, tx, tc.entryID)
			if lErr != nil {
				return lErr
			}
			if !loaded.State.Posted || loaded.StreamVersion != 1 || loaded.State.EntryType != tc.wantType || loaded.State.ReversesEntryID != "" || loaded.State.TotalMinor != 5000 {
				t.Fatalf("unexpected EntrySnapRepo.Load state for v1 %s: ver=%d state=%+v", tc.wantType, loaded.StreamVersion, loaded.State)
			}
			return nil
		}); err != nil {
			t.Fatalf("EntrySnapRepo.Load failed for Release 1 v1 %s entry: %v", tc.wantType, err)
		}

		// Re-dispatch PostJournalEntry with identical payload -> idempotent noop (no new event appended).
		srcStr := ""
		if tc.srcPtr != nil {
			srcStr = *tc.srcPtr
		}
		replayCmd := &ledgercmdsv1.PostJournalEntry{
			EntryId:          tc.entryID,
			SourceTransferId: srcStr,
			IdempotencyKey:   "r1-je-" + tc.entryID,
			Currency:         "USD",
			Description:      "r1 entry " + tc.wantType,
			PostedBy:         "r1-op",
			PostedAt:         timestamppb.New(tc.postedAt),
			Lines: []*ledgercmdsv1.JournalLineInput{
				{AccountId: a1, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_DEBIT, AmountMinor: 5000, Currency: "USD"},
				{AccountId: a2, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_CREDIT, AmountMinor: 5000, Currency: "USD"},
			},
		}
		if err := env.fixtureLedgerCmdBus.Dispatch(ctx, replayCmd); err != nil {
			t.Fatalf("expected identical replay noop for Release 1 v1 %s entry, got %v", tc.wantType, err)
		}
		var verAfter int64
		var dbType string
		if err := env.adminPool.QueryRow(ctx, `
			SELECT version, entry_type FROM ledger.journal_entries WHERE entry_id = $1
		`, tc.entryID).Scan(&verAfter, &dbType); err != nil || verAfter != 1 || dbType != tc.wantType {
			t.Fatalf("expected unchanged version=1 entry_type=%s after noop replay, got ver=%d type=%s err=%v", tc.wantType, verAfter, dbType, err)
		}

		// Re-dispatch PostJournalEntry with conflicting amount -> ErrConflict (ErrJournalEntryConflict).
		conflictCmd := &ledgercmdsv1.PostJournalEntry{
			EntryId:          tc.entryID,
			SourceTransferId: srcStr,
			IdempotencyKey:   "r1-je-" + tc.entryID,
			Currency:         "USD",
			Description:      "r1 entry " + tc.wantType,
			PostedBy:         "r1-op",
			PostedAt:         timestamppb.New(tc.postedAt),
			Lines: []*ledgercmdsv1.JournalLineInput{
				{AccountId: a1, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_DEBIT, AmountMinor: 9999, Currency: "USD"},
				{AccountId: a2, Direction: ledgercmdsv1.LineDirection_LINE_DIRECTION_CREDIT, AmountMinor: 9999, Currency: "USD"},
			},
		}
		if err := env.fixtureLedgerCmdBus.Dispatch(ctx, conflictCmd); !errors.Is(err, ledgerpublic.ErrConflict) {
			t.Fatalf("expected ErrConflict on conflicting replay of Release 1 v1 %s entry, got %v", tc.wantType, err)
		}
	}

	// Verify filtered ListJournalEntries returns exact Release 1 upcasted entries and rejects from > to.
	resp, err := query.Execute[*ledgerqueriesv1.ListJournalEntriesResponse](ctx, env.queryBus, &ledgerqueriesv1.ListJournalEntries{
		AccountId: a1,
		EntryType: "settlement",
		Currency:  "USD",
		From:      timestamppb.New(now.Add(-3 * time.Minute)),
		To:        timestamppb.New(now.Add(-90 * time.Second)),
		Limit:     10,
	})
	if err != nil || resp.GetTotal() != 1 || resp.GetItems()[0].GetEntryId() != settleEID || resp.GetItems()[0].GetEntryType() != "settlement" {
		t.Fatalf("unexpected filtered settlement query result: resp=%+v err=%v", resp, err)
	}
	if _, err := query.Execute[*ledgerqueriesv1.ListJournalEntriesResponse](ctx, env.queryBus, &ledgerqueriesv1.ListJournalEntries{
		From: timestamppb.New(now),
		To:   timestamppb.New(now.Add(-time.Minute)),
	}); !errors.Is(err, ledgerpublic.ErrInvalidRequest) {
		t.Fatalf("expected invalid request when from > to, got %v", err)
	}
}
