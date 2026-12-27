//go:build integration

package integration_test

import (
	"context"
	"encoding/hex"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	ledgerdomain "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgercommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	transferseventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transferspubliceventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/config"
	"github.com/example/treasury-ledger/services/backend/internal/shared/schemaiso"
)

func TestChoreoScenarios(t *testing.T) {
	// Untraced setup env seeds shared accounts and shuts down before traced env starts,
	// so only one daemon owns the consumer lease at a time.
	var srcAcc, dstAcc, nonzeroAcc string
	t.Run("seed", func(t *testing.T) {
		discardRec, err := choreo.NewRecorder()
		if err != nil {
			t.Fatalf("new discard recorder: %v", err)
		}
		seedEnv := newTestEnv(t, discardRec, "seed_"+uuid.NewString()[:8])
		baseCtx := seedEnv.operatorCtx(context.Background())
		srcAcc = seedEnv.openAccount(t, baseCtx, "Treasury Source", "CANARYACCTSRC987654321", "CANARYROUTSRC021000", "treasury", "USD")
		dstAcc = seedEnv.openAccount(t, baseCtx, "Treasury Dest", "CANARYACCTDST123456789", "CANARYROUTDST021001", "clearing", "USD")
		nonzeroAcc = seedEnv.openAccount(t, baseCtx, "NonZero Seed", "7777888899990002", "021000098", "clearing", "USD")
		seedTxID := postRealJournalEntryUntraced(t, srcAcc, nonzeroAcc, 500, "USD")
		seedEnv.waitUntil(t, "seed ledger checkpoints advanced", 10*time.Second, func() bool {
			var n int
			err := testAdminPool.QueryRow(context.Background(), `
				SELECT COUNT(*) FROM ledger.consumer_checkpoints
				WHERE handler_name IN ('CustomerNotificationPolicy', 'JournalEntryPostedRelay')
				  AND last_position >= (SELECT global_position FROM ledger.events WHERE stream_id = $1 AND event_type = 'JournalEntryPosted')
			`, seedTxID).Scan(&n)
			return err == nil && n == 2
		})
	})

	rec, err := choreo.NewRecorder()
	if err != nil {
		t.Fatalf("new choreo recorder: %v", err)
	}
	te := newTestEnv(t, rec, "traced_"+uuid.NewString()[:8])
	baseCtx := te.operatorCtx(context.Background())

	createTransfer := func(ctx context.Context, transferID, idemKey, acctNum, routNum string, amount int64) error {
		return te.cmdBus.Dispatch(ctx, &transferscommandsv1.CreateTransfer{
			TransferId:               transferID,
			SourceAccountId:          srcAcc,
			DestinationAccountId:     dstAcc,
			BeneficiaryName:          "Acme Corp",
			BeneficiaryAccountNumber: acctNum,
			BeneficiaryRoutingNumber: routNum,
			AmountMinor:              amount,
			Currency:                 "USD",
			IdempotencyKey:           idemKey,
			CreatedBy:                "op-integration",
			CreatedAt:                timestamppb.New(time.Now().UTC()),
		})
	}

	// 1. happy-transfer-settlement
	t.Run("happy-transfer-settlement", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "happy-transfer-settlement")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-happy-"+txID, "CANARYBENEFACCT11223344", "CANARYBENEFROUT55667788", 10000); err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		summary := te.waitTransferStatus(t, txID, "submitted")
		if summary.GetBeneficiaryAccountLast4() != "3344" || summary.GetBeneficiaryRoutingLast4() != "7788" {
			t.Fatalf("expected masked last4, got acct=%q rout=%q", summary.GetBeneficiaryAccountLast4(), summary.GetBeneficiaryRoutingLast4())
		}

		status := te.callSignedWebhook(t, ctx, map[string]any{
			"transfer_id":  txID,
			"status":       "settled",
			"amount_minor": 10000,
			"currency":     "USD",
			"provider_ref": summary.GetProviderRef(),
			"occurred_at":  time.Now().UTC().Format(time.RFC3339Nano),
		})
		if status != http.StatusAccepted {
			t.Fatalf("webhook status = %d, want 202", status)
		}
		te.waitTransferStatus(t, txID, "settled")
		entries := te.waitLedgerPosted(t, txID)
		if len(entries.GetEntries()) != 2 {
			t.Fatalf("got %d entries, want 2", len(entries.GetEntries()))
		}
		te.waitUntil(t, "notification delivered", 10*time.Second, func() bool {
			return te.countNotifications(txID) == 1
		})
	})

	// 2. duplicate-settlement-callback-noop
	t.Run("duplicate-settlement-callback-noop", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "duplicate-settlement-callback-noop")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-dup-"+txID, "9999000011112222", "021000021", 5000); err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		summary := te.waitTransferStatus(t, txID, "submitted")
		payload := map[string]any{
			"transfer_id":  txID,
			"status":       "settled",
			"amount_minor": 5000,
			"currency":     "USD",
			"provider_ref": summary.GetProviderRef(),
			"occurred_at":  time.Now().UTC().Format(time.RFC3339Nano),
		}
		if st := te.callSignedWebhook(t, ctx, payload); st != http.StatusAccepted {
			t.Fatalf("first webhook status = %d", st)
		}
		te.waitLedgerPosted(t, txID)

		if st := te.callSignedWebhook(t, ctx, payload); st != http.StatusAccepted {
			t.Fatalf("second webhook status = %d", st)
		}
		entries, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](context.Background(), te.queryBus, &ledgerqueriesv1.ListLedgerEntries{TransferId: txID})
		if err != nil {
			t.Fatalf("list entries: %v", err)
		}
		if len(entries.GetEntries()) != 2 {
			t.Fatalf("duplicate callback produced %d entries, want 2", len(entries.GetEntries()))
		}
	})

	// 3. invalid-transfer-rejected
	t.Run("invalid-transfer-rejected", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "invalid-transfer-rejected")
		err := createTransfer(ctx, uuid.NewString(), "idem-invalid", "123456", "021000", 0)
		assertNoErrorOrReject(t, err, transferspublic.ErrInvalidTransferRequest)
	})

	// 5. provider-failure-records-failed
	t.Run("provider-failure-records-failed", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "provider-failure-records-failed")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-fail-"+txID, "5555666677778888", "021000021", 3000); err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		te.waitTransferStatus(t, txID, "submitted")
		st := te.callSignedWebhook(t, ctx, map[string]any{
			"transfer_id": txID,
			"status":      "failed",
			"reason":      "bank_rejected",
			"occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
		})
		if st != http.StatusAccepted {
			t.Fatalf("fail webhook status = %d", st)
		}
		te.waitTransferStatus(t, txID, "failed")
		entries, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](context.Background(), te.queryBus, &ledgerqueriesv1.ListLedgerEntries{TransferId: txID})
		if err != nil {
			t.Fatalf("list entries: %v", err)
		}
		if len(entries.GetEntries()) != 0 {
			t.Fatalf("failed transfer unexpectedly posted %d ledger entries", len(entries.GetEntries()))
		}
		if te.countNotifications(txID) != 0 {
			t.Fatalf("failed transfer unexpectedly sent notification")
		}
	})

	// 6. open-account-and-freeze
	t.Run("open-account-and-freeze", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "open-account-and-freeze")
		accID := te.openAccount(t, ctx, "Freeze Me", "7777888899990001", "021000099", "asset", "USD")
		if err := te.cmdBus.Dispatch(ctx, &ledgercommandsv1.FreezeAccount{
			AccountId: accID,
			Reason:    "compliance_review",
			FrozenAt:  timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("freeze account: %v", err)
		}
		s, err := query.Execute[*ledgerqueriesv1.AccountSummary](context.Background(), te.queryBus, &ledgerqueriesv1.GetAccount{AccountId: accID})
		if err != nil {
			t.Fatalf("get account: %v", err)
		}
		if s.GetStatus() != "frozen" {
			t.Fatalf("status = %s, want frozen", s.GetStatus())
		}
	})

	// 7. close-account-nonzero-balance-rejected
	t.Run("close-account-nonzero-balance-rejected", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "close-account-nonzero-balance-rejected")
		_ = te.openAccount(t, ctx, "NonZero Account", "7777888899990009", "021000098", "clearing", "USD")

		err := te.cmdBus.Dispatch(ctx, &ledgercommandsv1.CloseAccount{
			AccountId: nonzeroAcc,
			ClosedAt:  timestamppb.New(time.Now().UTC()),
		})
		assertNoErrorOrReject(t, err, ledgerpublic.ErrAccountNonZeroBalance)
	})

	// 8. close-zero-balance-account
	t.Run("close-zero-balance-account", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "close-zero-balance-account")
		accID := te.openAccount(t, ctx, "Zero Account", "7777888899990003", "021000097", "asset", "USD")
		if err := te.cmdBus.Dispatch(ctx, &ledgercommandsv1.CloseAccount{
			AccountId: accID,
			ClosedAt:  timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("close zero-balance account: %v", err)
		}
		s, err := query.Execute[*ledgerqueriesv1.AccountSummary](context.Background(), te.queryBus, &ledgerqueriesv1.GetAccount{AccountId: accID})
		if err != nil {
			t.Fatalf("get closed account: %v", err)
		}
		if s.GetStatus() != "closed" {
			t.Fatalf("status = %s, want closed", s.GetStatus())
		}
	})

	// 9. end-to-end-settlement-posts-ledger-and-notifies
	t.Run("end-to-end-settlement-posts-ledger-and-notifies", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "end-to-end-settlement-posts-ledger-and-notifies")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-e2e-"+txID, "4444333322221111", "021000021", 8800); err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		summary := te.waitTransferStatus(t, txID, "submitted")
		if st := te.callSignedWebhook(t, ctx, map[string]any{
			"transfer_id":  txID,
			"status":       "settled",
			"amount_minor": 8800,
			"currency":     "USD",
			"provider_ref": summary.GetProviderRef(),
			"occurred_at":  time.Now().UTC().Format(time.RFC3339Nano),
		}); st != http.StatusAccepted {
			t.Fatalf("webhook status = %d", st)
		}
		te.waitLedgerPosted(t, txID)
		te.waitUntil(t, "notification delivered", 10*time.Second, func() bool {
			return te.countNotifications(txID) == 1
		})
	})

	// 9. notification-failure-preserves-ledger-entry
	t.Run("notification-failure-preserves-ledger-entry", func(t *testing.T) {
		te.failNotifier.Store(true)
		defer te.failNotifier.Store(false)

		ctx := choreo.WithFlowKey(baseCtx, "notification-failure-preserves-ledger-entry")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-nf-"+txID, "6666555544443333", "021000021", 1200); err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		summary := te.waitTransferStatus(t, txID, "submitted")
		if st := te.callSignedWebhook(t, ctx, map[string]any{
			"transfer_id":  txID,
			"status":       "settled",
			"amount_minor": 1200,
			"currency":     "USD",
			"provider_ref": summary.GetProviderRef(),
			"occurred_at":  time.Now().UTC().Format(time.RFC3339Nano),
		}); st != http.StatusAccepted {
			t.Fatalf("webhook status = %d", st)
		}
		te.waitLedgerPosted(t, txID)
		te.waitUntil(t, "notification failure lands in ledger.dlq_entries", 15*time.Second, func() bool {
			var n int
			err := testAdminPool.QueryRow(context.Background(), `SELECT COUNT(*) FROM ledger.dlq_entries WHERE queue = 'CustomerNotificationPolicy'`).Scan(&n)
			return err == nil && n > 0
		})
	})

	// 4. cancel-pending-transfer (runs last so providerHoldCh never blocks later scenarios)
	t.Run("cancel-pending-transfer", func(t *testing.T) {
		txID := uuid.NewString()
		hold := make(chan struct{})
		te.mu.Lock()
		te.providerHoldCh[txID] = hold
		te.mu.Unlock()

		ctx := choreo.WithFlowKey(baseCtx, "cancel-pending-transfer")
		if err := createTransfer(ctx, txID, "idem-cancel-"+txID, "1111222233334444", "021000021", 2500); err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		if err := te.cmdBus.Dispatch(ctx, &transferscommandsv1.CancelTransfer{
			TransferId:  txID,
			Reason:      "operator_cancel",
			CancelledAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("cancel transfer: %v", err)
		}
		s := te.waitTransferStatus(t, txID, "cancelled")
		if s.GetCancelReason() != "operator_cancel" {
			t.Fatalf("cancel reason = %q", s.GetCancelReason())
		}
		// Release the provider hold so ProviderDispatchPolicy runs its real HTTP call
		// and hits SubmitTransfer -> rejected ("transfer not pending").
		te.mu.Lock()
		ch := te.providerHoldCh[txID]
		delete(te.providerHoldCh, txID)
		te.mu.Unlock()
		if ch != nil {
			close(ch)
		}
		te.waitUntil(t, "ProviderDispatchPolicy finished after cancel", 10*time.Second, func() bool {
			te.mu.Lock()
			called := false
			for _, p := range te.providerCalls {
				if p["transfer_id"] == txID {
					called = true
					break
				}
			}
			te.mu.Unlock()
			if !called {
				return false
			}
			// Wait for consumer checkpoint to advance past this event.
			var count int
			err := testAdminPool.QueryRow(context.Background(), `SELECT COUNT(*) FROM transfers.consumer_checkpoints WHERE handler_name = 'ProviderDispatchPolicy' AND last_position >= (SELECT global_position FROM transfers.events WHERE stream_id = $1 AND event_type = 'TransferCreated')`, txID).Scan(&count)
			return err == nil && count > 0
		})
	})

	approverBaseCtx := te.approverCtx(context.Background())

	// 11. high-value-transfer-approved-and-settled
	t.Run("high-value-transfer-approved-and-settled", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "high-value-transfer-approved-and-settled")
		aCtx := choreo.WithFlowKey(approverBaseCtx, "high-value-transfer-approved-and-settled")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-hv-app-"+txID, "HVAPPACCT11223344", "HVAPPROUT55667788", 1_500_000); err != nil {
			t.Fatalf("create high-value transfer: %v", err)
		}
		s := te.waitTransferStatus(t, txID, "pending_approval")
		if !s.GetRequiresApproval() {
			t.Fatal("expected requires_approval = true")
		}
		// Approve by distinct approver -> dispatches SubmitTransfer via ProviderDispatchPolicy
		reason := "approved by treasury lead"
		if err := te.cmdBus.Dispatch(aCtx, &transferscommandsv1.ApproveTransfer{
			TransferId: txID,
			ApprovedBy: "approver-integration",
			Reason:     &reason,
			ApprovedAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("approve transfer: %v", err)
		}
		sub := te.waitTransferStatus(t, txID, "submitted")
		if st := te.callSignedWebhook(t, ctx, map[string]any{
			"transfer_id":  txID,
			"status":       "settled",
			"amount_minor": 1_500_000,
			"currency":     "USD",
			"provider_ref": sub.GetProviderRef(),
			"occurred_at":  time.Now().UTC().Format(time.RFC3339Nano),
		}); st != http.StatusAccepted {
			t.Fatalf("webhook status = %d", st)
		}
		te.waitTransferStatus(t, txID, "settled")
		te.waitLedgerPosted(t, txID)
	})

	// 12. high-value-transfer-rejected
	t.Run("high-value-transfer-rejected", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "high-value-transfer-rejected")
		aCtx := choreo.WithFlowKey(approverBaseCtx, "high-value-transfer-rejected")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-hv-rej-"+txID, "HVREJACCT11223344", "HVREJROUT55667788", 2_000_000); err != nil {
			t.Fatalf("create high-value transfer: %v", err)
		}
		te.waitTransferStatus(t, txID, "pending_approval")
		reason := "suspicious beneficiary"
		if err := te.cmdBus.Dispatch(aCtx, &transferscommandsv1.RejectTransfer{
			TransferId: txID,
			RejectedBy: "approver-integration",
			Reason:     &reason,
			RejectedAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("reject transfer: %v", err)
		}
		te.waitTransferStatus(t, txID, "rejected")
		// Wait briefly for consumer checkpoint past TransferCreated & verify ZERO provider dispatch.
		te.waitUntil(t, "ProviderDispatchPolicy skipped high-value rejected transfer", 10*time.Second, func() bool {
			var n int
			err := testAdminPool.QueryRow(context.Background(), `SELECT COUNT(*) FROM transfers.consumer_checkpoints WHERE handler_name = 'ProviderDispatchPolicy' AND last_position >= (SELECT global_position FROM transfers.events WHERE stream_id = $1 AND event_type = 'TransferCreated')`, txID).Scan(&n)
			return err == nil && n > 0
		})
		te.mu.Lock()
		for _, p := range te.providerCalls {
			if p["transfer_id"] == txID {
				te.mu.Unlock()
				t.Fatalf("rejected transfer %s MUST NOT dispatch to PaymentProviderGateway", txID)
			}
		}
		te.mu.Unlock()
	})

	// 13. high-value-self-approval-rejected
	t.Run("high-value-self-approval-rejected", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "high-value-self-approval-rejected")
		aCtx := choreo.WithFlowKey(approverBaseCtx, "high-value-self-approval-rejected")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-hv-self-"+txID, "HVSELFACCT11223344", "HVSELFROUT55667788", 1_200_000); err != nil {
			t.Fatalf("create high-value transfer: %v", err)
		}
		te.waitTransferStatus(t, txID, "pending_approval")
		err := te.cmdBus.Dispatch(aCtx, &transferscommandsv1.ApproveTransfer{
			TransferId: txID,
			ApprovedBy: "op-integration", // same as CreatedBy!
			ApprovedAt: timestamppb.New(time.Now().UTC()),
		})
		assertNoErrorOrReject(t, err, transferspublic.ErrSelfApprovalForbidden)
	})

	// 14. settled-transfer-reversal-and-idempotency
	t.Run("settled-transfer-reversal-and-idempotency", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "settled-transfer-reversal-and-idempotency")
		aCtx := choreo.WithFlowKey(approverBaseCtx, "settled-transfer-reversal-and-idempotency")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-rev-"+txID, "REVACCT11223344", "REVROUT55667788", 7500); err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		sub := te.waitTransferStatus(t, txID, "submitted")
		if st := te.callSignedWebhook(t, ctx, map[string]any{
			"transfer_id":  txID,
			"status":       "settled",
			"amount_minor": 7500,
			"currency":     "USD",
			"provider_ref": sub.GetProviderRef(),
			"occurred_at":  time.Now().UTC().Format(time.RFC3339Nano),
		}); st != http.StatusAccepted {
			t.Fatalf("webhook status = %d", st)
		}
		te.waitLedgerPosted(t, txID)

		revCmd := &transferscommandsv1.ReverseTransfer{
			TransferId: txID,
			ReversedBy: "approver-integration",
			Reason:     "duplicate settlement instruction",
			ReversedAt: timestamppb.New(time.Now().UTC()),
		}
		if err := te.cmdBus.Dispatch(aCtx, revCmd); err != nil {
			t.Fatalf("reverse transfer: %v", err)
		}
		te.waitTransferStatus(t, txID, "reversed")
		te.waitUntil(t, "reversal ledger entries posted (total 4)", 10*time.Second, func() bool {
			r, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](context.Background(), te.queryBus, &ledgerqueriesv1.ListLedgerEntries{TransferId: txID})
			return err == nil && len(r.GetEntries()) == 4
		})

		// Second identical ReverseTransfer must be strictly idempotent noop (still 4 ledger entries).
		if err := te.cmdBus.Dispatch(aCtx, revCmd); err != nil {
			t.Fatalf("duplicate reverse transfer: %v", err)
		}
		r, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](context.Background(), te.queryBus, &ledgerqueriesv1.ListLedgerEntries{TransferId: txID})
		if err != nil || len(r.GetEntries()) != 4 {
			t.Fatalf("expected 4 ledger entries after duplicate reverse, got %d (err=%v)", len(r.GetEntries()), err)
		}
	})

	// 15. reverse-non-settled-transfer-rejected
	t.Run("reverse-non-settled-transfer-rejected", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "reverse-non-settled-transfer-rejected")
		aCtx := choreo.WithFlowKey(approverBaseCtx, "reverse-non-settled-transfer-rejected")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-rev-bad-"+txID, "REVBADACCT1122", "REVBADROUT5566", 4500); err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		te.waitTransferStatus(t, txID, "submitted")
		err := te.cmdBus.Dispatch(aCtx, &transferscommandsv1.ReverseTransfer{
			TransferId: txID,
			ReversedBy: "approver-integration",
			Reason:     "cannot reverse submitted",
			ReversedAt: timestamppb.New(time.Now().UTC()),
		})
		assertNoErrorOrReject(t, err, transferspublic.ErrTransferNotReversible)
	})

	// 16. end-to-end-high-value-approval-settlement-and-reversal
	t.Run("end-to-end-high-value-approval-settlement-and-reversal", func(t *testing.T) {
		ctx := choreo.WithFlowKey(baseCtx, "end-to-end-high-value-approval-settlement-and-reversal")
		aCtx := choreo.WithFlowKey(approverBaseCtx, "end-to-end-high-value-approval-settlement-and-reversal")
		txID := uuid.NewString()
		if err := createTransfer(ctx, txID, "idem-e2e-hv-"+txID, "E2EHVREACT112233", "E2EHVREROUT4455", 1_750_000); err != nil {
			t.Fatalf("create high-value transfer: %v", err)
		}
		te.waitTransferStatus(t, txID, "pending_approval")
		if err := te.cmdBus.Dispatch(aCtx, &transferscommandsv1.ApproveTransfer{
			TransferId: txID,
			ApprovedBy: "approver-integration",
			ApprovedAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("approve transfer: %v", err)
		}
		sub := te.waitTransferStatus(t, txID, "submitted")
		if st := te.callSignedWebhook(t, ctx, map[string]any{
			"transfer_id":  txID,
			"status":       "settled",
			"amount_minor": 1_750_000,
			"currency":     "USD",
			"provider_ref": sub.GetProviderRef(),
			"occurred_at":  time.Now().UTC().Format(time.RFC3339Nano),
		}); st != http.StatusAccepted {
			t.Fatalf("webhook status = %d", st)
		}
		te.waitLedgerPosted(t, txID)
		if err := te.cmdBus.Dispatch(aCtx, &transferscommandsv1.ReverseTransfer{
			TransferId: txID,
			ReversedBy: "approver-integration",
			Reason:     "e2e reversal check",
			ReversedAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("reverse transfer: %v", err)
		}
		te.waitUntil(t, "e2e reversal ledger entries posted", 10*time.Second, func() bool {
			r, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](context.Background(), te.queryBus, &ledgerqueriesv1.ListLedgerEntries{TransferId: txID})
			return err == nil && len(r.GetEntries()) == 4
		})
		te.waitUntil(t, "settlement + reversal notifications delivered", 10*time.Second, func() bool {
			return te.countNotifications(txID) == 2
		})
	})

	if outPath := os.Getenv("CHOREO_TRACE_OUT"); outPath != "" {
		if err := rec.WriteSnapshotOrRaw(outPath); err != nil {
			t.Fatalf("write CHOREO_TRACE_OUT (%s): %v", outPath, err)
		}
	}
}

func TestInvariantsAndSecurity(t *testing.T) {
	discardRec, err := choreo.NewRecorder()
	if err != nil {
		t.Fatalf("new discard recorder: %v", err)
	}
	te := newTestEnv(t, discardRec, "sec_"+uuid.NewString()[:8])
	baseCtx := te.operatorCtx(context.Background())

	srcAcc := te.openAccount(t, baseCtx, "Sec Source", "SECSRC987654321", "SECROUT021000", "treasury", "USD")
	dstAcc := te.openAccount(t, baseCtx, "Sec Dest", "SECDST123456789", "SECROUT021001", "clearing", "USD")
	closableAcc := te.openAccount(t, baseCtx, "Closable", "SECCLOSE112233", "SECROUT021002", "asset", "USD")

	t.Run("close_zero_balance_account_succeeds", func(t *testing.T) {
		if err := te.cmdBus.Dispatch(baseCtx, &ledgercommandsv1.CloseAccount{
			AccountId: closableAcc,
			ClosedAt:  timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("close zero-balance account: %v", err)
		}
		s, err := query.Execute[*ledgerqueriesv1.AccountSummary](context.Background(), te.queryBus, &ledgerqueriesv1.GetAccount{AccountId: closableAcc})
		if err != nil {
			t.Fatalf("get closed account: %v", err)
		}
		if s.GetStatus() != "closed" {
			t.Fatalf("status = %s, want closed", s.GetStatus())
		}
	})

	t.Run("duplicate_idempotency_and_blind_index", func(t *testing.T) {
		txID1 := uuid.NewString()
		if err := te.cmdBus.Dispatch(baseCtx, &transferscommandsv1.CreateTransfer{
			TransferId:               txID1,
			SourceAccountId:          srcAcc,
			DestinationAccountId:     dstAcc,
			BeneficiaryName:          "Dup Corp",
			BeneficiaryAccountNumber: "1231231234",
			BeneficiaryRoutingNumber: "021000021",
			AmountMinor:              100,
			Currency:                 "USD",
			IdempotencyKey:           "unique-idem-probe-" + txID1,
			CreatedBy:                "op-sec",
			CreatedAt:                timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("first create: %v", err)
		}
		err := te.cmdBus.Dispatch(baseCtx, &transferscommandsv1.CreateTransfer{
			TransferId:               uuid.NewString(),
			SourceAccountId:          srcAcc,
			DestinationAccountId:     dstAcc,
			BeneficiaryName:          "Dup Corp",
			BeneficiaryAccountNumber: "1231231234",
			BeneficiaryRoutingNumber: "021000021",
			AmountMinor:              100,
			Currency:                 "USD",
			IdempotencyKey:           "unique-idem-probe-" + txID1,
			CreatedBy:                "op-sec",
			CreatedAt:                timestamppb.New(time.Now().UTC()),
		})
		assertNoErrorOrReject(t, err, transferspublic.ErrDuplicateIdempotencyKey)

		_ = te.openAccount(t, baseCtx, "Dup A", "BIDXPROBE12345", "021000055", "treasury", "USD")
		dupErr := te.cmdBus.Dispatch(baseCtx, &ledgercommandsv1.OpenAccount{
			AccountId:     uuid.NewString(),
			OwnerName:     "Dup B",
			AccountNumber: "BIDXPROBE12345",
			RoutingNumber: "021000055",
			AccountType:   "treasury",
			Currency:      "USD",
		})
		assertNoErrorOrReject(t, dupErr, ledgerpublic.ErrDuplicateAccount)
	})

	t.Run("schema_isolation_enforced", func(t *testing.T) {
		ctx := context.Background()
		if _, err := te.rwPool.Exec(ctx, `SELECT 1 FROM transfers.events LIMIT 1`); err == nil {
			t.Fatal("app_rw should NOT access transfers.events without SET LOCAL ROLE")
		}
		if _, err := te.transfersPool.Exec(ctx, `SELECT 1 FROM ledger.events LIMIT 1`); err == nil {
			t.Fatal("transfers_worker should NOT access ledger.events")
		}
		if _, err := te.ledgerPool.Exec(ctx, `SELECT 1 FROM transfers.events LIMIT 1`); err == nil {
			t.Fatal("ledger_worker should NOT access transfers.events")
		}
	})

	t.Run("plaintext_canary_secrecy_db_and_nats", func(t *testing.T) {
		canaries := []string{
			"CANARYACCTSRC987654321",
			"CANARYROUTSRC021000",
			"CANARYACCTDST123456789",
			"CANARYROUTDST021001",
			"CANARYBENEFACCT11223344",
			"CANARYBENEFROUT55667788",
			"SECSRC987654321",
			"SECDST123456789",
		}
		for _, c := range canaries {
			assertCanaryAbsentInDB(t, c)
		}
		msgs := captureJetStreamMessages(t, transferspubliceventsv1.TopicTransferSettled)
		for _, m := range msgs {
			for _, c := range canaries {
				if containsBytes(m.Data, c) {
					t.Fatalf("PLAINTEXT CANARY %q LEAKED on NATS subject %s", c, m.Subject)
				}
			}
		}
	})

	t.Run("malformed_nats_message_lands_in_dlq", func(t *testing.T) {
		poisonID := uuid.NewString()
		poisonMsg := message.NewMessage(poisonID, []byte("not-a-valid-protobuf-or-envelope"))
		if err := te.natsPub.Publish(transferspubliceventsv1.TopicTransferSettled, poisonMsg); err != nil {
			t.Fatalf("publish poison msg: %v", err)
		}
		te.waitUntil(t, "malformed message persisted in ledger.dlq_entries", 10*time.Second, func() bool {
			var n int
			err := testAdminPool.QueryRow(context.Background(), `SELECT COUNT(*) FROM ledger.dlq_entries WHERE queue = 'SettlementLedgerPolicy' AND original_id = $1`, poisonID).Scan(&n)
			return err == nil && n == 1
		})

		// Raw non-JSON bytes published directly to NATS must NOT be silently dropped.
		nc, err := nats.Connect(testNATSURL, nats.Timeout(5*time.Second))
		if err != nil {
			t.Fatalf("connect raw nats: %v", err)
		}
		defer nc.Close()
		rawCorrupt := []byte("{{not-json-at-all")
		if err := nc.Publish(transferspubliceventsv1.TopicTransferSettled, rawCorrupt); err != nil {
			t.Fatalf("publish raw corrupt bytes: %v", err)
		}
		if err := nc.Flush(); err != nil {
			t.Fatalf("flush raw nats: %v", err)
		}
		te.waitUntil(t, "raw non-JSON bytes persisted verbatim in ledger.dlq_entries", 10*time.Second, func() bool {
			var n int
			err := testAdminPool.QueryRow(context.Background(), `SELECT COUNT(*) FROM ledger.dlq_entries WHERE queue = 'SettlementLedgerPolicy' AND encode(payload, 'escape') = $1`, string(rawCorrupt)).Scan(&n)
			return err == nil && n >= 1
		})
	})

	t.Run("idempotency_keys_use_blind_index_only", func(t *testing.T) {
		var cols int
		if err := testAdminPool.QueryRow(context.Background(), `
			SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = 'transfers' AND table_name = 'idempotency_keys' AND column_name = 'idempotency_key_bidx'
		`).Scan(&cols); err != nil || cols != 1 {
			t.Fatalf("expected idempotency_key_bidx column (count=%d, err=%v)", cols, err)
		}
		var plainCols int
		if err := testAdminPool.QueryRow(context.Background(), `
			SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = 'transfers' AND table_name = 'idempotency_keys' AND column_name = 'idempotency_key'
		`).Scan(&plainCols); err != nil || plainCols != 0 {
			t.Fatalf("plaintext idempotency_key column should not exist (count=%d, err=%v)", plainCols, err)
		}
	})

	t.Run("snapshots_persisted_and_reloaded_encrypted", func(t *testing.T) {
		ctx := context.Background()
		kekBytes, _ := hex.DecodeString(testKEKHex)
		bidxBytes, _ := hex.DecodeString(testBidxHex)
		env, err := bootstrap.NewEnvelope(config.KEKConfig{ActiveKeyID: "kek-1", Keys: map[string][]byte{"kek-1": kekBytes}})
		if err != nil {
			t.Fatalf("new envelope: %v", err)
		}
		hasher, err := bootstrap.NewBlindIndexHasher(bidxBytes)
		if err != nil {
			t.Fatalf("new hasher: %v", err)
		}
		ledgerRW, _ := schemaiso.NewRoleScopedPool(te.rwPool, "ledger_rw")
		ledgerRO, _ := schemaiso.NewRoleScopedPool(te.roPool, "ledger_ro")
		lw, err := bootstrap.BuildLedgerWiring(ledgerRW, ledgerRO, env, hasher, nil, nil, nil, nil, nil, 1, 1)
		if err != nil {
			t.Fatalf("build ledger wiring with snapshotEvery=1: %v", err)
		}
		bus, err := bootstrap.NewCommandBus(bootstrap.CommandBusParams{})
		if err != nil {
			t.Fatalf("new cmd bus: %v", err)
		}
		if err := lw.CommandHandler.RegisterAll(bus); err != nil {
			t.Fatalf("register ledger handlers: %v", err)
		}

		// Account snapshot saved atomically on CloseAccount with canary encrypted.
		accA := uuid.NewString()
		accB := uuid.NewString()
		canaryAcct := "SNAPCANARY9988776655"
		if err := bus.Dispatch(ctx, &ledgercommandsv1.OpenAccount{
			AccountId: accA, OwnerName: "Snap A", AccountNumber: canaryAcct, RoutingNumber: "021000077", AccountType: "asset", Currency: "USD",
		}); err != nil {
			t.Fatalf("open accA: %v", err)
		}
		if err := bus.Dispatch(ctx, &ledgercommandsv1.OpenAccount{
			AccountId: accB, OwnerName: "Snap B", AccountNumber: "SNAPACCTB11223344", RoutingNumber: "021000077", AccountType: "clearing", Currency: "USD",
		}); err != nil {
			t.Fatalf("open accB: %v", err)
		}
		if err := bus.Dispatch(ctx, &ledgercommandsv1.CloseAccount{
			AccountId: accA, ClosedAt: timestamppb.New(time.Now().UTC()),
		}); err != nil {
			t.Fatalf("close accA: %v", err)
		}

		// JournalEntry snapshot saved atomically on PostJournalEntry.
		jeID := uuid.NewString()
		accC := uuid.NewString()
		if err := bus.Dispatch(ctx, &ledgercommandsv1.OpenAccount{
			AccountId: accC, OwnerName: "Snap C", AccountNumber: "SNAPACCTC11223344", RoutingNumber: "021000077", AccountType: "treasury", Currency: "USD",
		}); err != nil {
			t.Fatalf("open accC: %v", err)
		}
		if err := bus.Dispatch(ctx, ledgerdomain.PlanPostJournalEntry(ledgerdomain.SettledTransferNotice{
			TransferID: jeID, SourceAccountID: accC, DestinationAccountID: accB, AmountMinor: 777, Currency: "USD", ProviderRef: "snap-ref", SettledAt: time.Now().UTC(),
		}, ledgerdomain.AccountRef{}, ledgerdomain.AccountRef{}, time.Now().UTC())); err != nil {
			t.Fatalf("post journal entry: %v", err)
		}

		// Verify BOTH Account and JournalEntry snapshots exist in ledger.snapshots.
		var accSnaps, jeSnaps int
		if err := testAdminPool.QueryRow(ctx, `SELECT COUNT(*) FROM ledger.snapshots WHERE stream_type = 'Account' AND stream_id = $1`, accA).Scan(&accSnaps); err != nil || accSnaps != 1 {
			t.Fatalf("expected 1 Account snapshot for %s (got %d, err=%v)", accA, accSnaps, err)
		}
		if err := testAdminPool.QueryRow(ctx, `SELECT COUNT(*) FROM ledger.snapshots WHERE stream_type = 'JournalEntry' AND stream_id = $1`, jeID).Scan(&jeSnaps); err != nil || jeSnaps != 1 {
			t.Fatalf("expected 1 JournalEntry snapshot for %s (got %d, err=%v)", jeID, jeSnaps, err)
		}
		assertCanaryAbsentInDB(t, canaryAcct)

		// Reloading JournalEntry via duplicate PostJournalEntry returns idempotent noop from snapshot.
		if err := bus.Dispatch(ctx, ledgerdomain.PlanPostJournalEntry(ledgerdomain.SettledTransferNotice{
			TransferID: jeID, SourceAccountID: accC, DestinationAccountID: accB, AmountMinor: 777, Currency: "USD", ProviderRef: "snap-ref", SettledAt: time.Now().UTC(),
		}, ledgerdomain.AccountRef{}, ledgerdomain.AccountRef{}, time.Now().UTC())); err != nil {
			t.Fatalf("duplicate post journal entry from snapshot: %v", err)
		}
	})

	t.Run("backward_compat_r1_v1_encrypted_upcast_and_ledger_entry_type", func(t *testing.T) {
		ctx := context.Background()
		txID := uuid.NewString()
		acctPlain := "R1V1CANARYACCT99887766"
		routPlain := "R1V1CANARYROUT11223344"
		ref := "R1-REF"
		v1Ev := transferseventsv1.TransferCreated{
			TransferID:               txID,
			SourceAccountID:          srcAcc,
			DestinationAccountID:     dstAcc,
			BeneficiaryName:          "Legacy Corp",
			BeneficiaryAccountNumber: acctPlain,
			BeneficiaryRoutingNumber: routPlain,
			AmountMinor:              4200,
			Currency:                 "USD",
			Reference:                &ref,
			IdempotencyKey:           "r1-v1-compat-" + txID,
			CreatedBy:                "r1-operator",
			CreatedAt:                time.Now().UTC().Truncate(time.Microsecond),
		}
		transfersRW, _ := schemaiso.NewRoleScopedPool(te.rwPool, "transfers_rw")
		var persisted store.PersistedEvent
		if err := cqrspostgres.InTx(ctx, transfersRW, func(txCtx context.Context, tx pgx.Tx) error {
			encoded, err := te.transfersWiring.EventCodec.Encode(txCtx, tx, "Transfer", txID, []any{v1Ev})
			if err != nil {
				return err
			}
			if encoded[0].EventVersion != 1 {
				t.Fatalf("expected v1 encoded event, got v%d", encoded[0].EventVersion)
			}
			if _, appErr := te.transfersWiring.RawStore.Append(txCtx, tx, store.NoStream(), encoded); appErr != nil {
				return appErr
			}
			stream, err := te.transfersWiring.RawStore.ReadStream(txCtx, tx, "Transfer", txID, nil, nil)
			if err != nil {
				return err
			}
			persisted = stream.Events[0]
			decoded, err := te.transfersWiring.EventCodec.Decode(txCtx, tx, stream.Events)
			if err != nil {
				return err
			}
			v2Ev, ok := decoded[0].(transferseventsv2.TransferCreated)
			if !ok {
				t.Fatalf("expected upcast v2.TransferCreated, got %T", decoded[0])
			}
			if v2Ev.RequiresApproval {
				t.Fatal("expected upcast v1 -> v2 RequiresApproval == false")
			}
			if v2Ev.BeneficiaryAccountNumber != acctPlain || v2Ev.BeneficiaryRoutingNumber != routPlain {
				t.Fatalf("decrypted fields corrupted across upcast: acct=%q rout=%q", v2Ev.BeneficiaryAccountNumber, v2Ev.BeneficiaryRoutingNumber)
			}
			return nil
		}); err != nil {
			t.Fatalf("r1 v1 encrypted upcast test failed: %v", err)
		}
		if persisted.EventVersion != 1 {
			t.Fatalf("stored version = %d, want 1", persisted.EventVersion)
		}
		// Plaintext canaries MUST remain absent in DB even for v1 encrypted row.
		assertCanaryAbsentInDB(t, acctPlain)
		assertCanaryAbsentInDB(t, routPlain)

		// Verify ledger_entries defaults to entry_type='settlement' and filters work.
		jeTxID := postRealJournalEntryUntraced(t, srcAcc, dstAcc, 333, "USD")
		res, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](ctx, te.queryBus, &ledgerqueriesv1.ListLedgerEntries{
			TransferId: jeTxID,
			Currency:   "USD",
			EntryType:  "settlement",
		})
		if err != nil || len(res.GetEntries()) != 2 {
			t.Fatalf("expected 2 settlement entries for %s, got %d (err=%v)", jeTxID, len(res.GetEntries()), err)
		}
		if _, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](ctx, te.queryBus, &ledgerqueriesv1.ListLedgerEntries{
			From: "2027-01-01T00:00:00Z",
			To:   "2026-01-01T00:00:00Z",
		}); err == nil {
			t.Fatal("expected error when from > to")
		}
	})

	t.Run("raw_non_json_on_transfer_reversed_lands_in_dlq", func(t *testing.T) {
		nc, err := nats.Connect(testNATSURL, nats.Timeout(5*time.Second))
		if err != nil {
			t.Fatalf("connect raw nats: %v", err)
		}
		defer nc.Close()
		rawCorrupt := []byte("{{corrupt-reversal-bytes")
		if err := nc.Publish(transferspubliceventsv1.TopicTransferReversed, rawCorrupt); err != nil {
			t.Fatalf("publish raw corrupt bytes: %v", err)
		}
		if err := nc.Flush(); err != nil {
			t.Fatalf("flush raw nats: %v", err)
		}
		te.waitUntil(t, "raw non-JSON reversal bytes persisted in ledger.dlq_entries", 10*time.Second, func() bool {
			var n int
			err := testAdminPool.QueryRow(context.Background(), `SELECT COUNT(*) FROM ledger.dlq_entries WHERE queue = 'ReversalLedgerPolicy' AND encode(payload, 'escape') = $1`, string(rawCorrupt)).Scan(&n)
			return err == nil && n >= 1
		})
	})

	_ = transfersqueriesv1.GetTransfer{}
}

func postRealJournalEntryUntraced(t *testing.T, debitAccountID, creditAccountID string, amountMinor int64, currency string) string {
	t.Helper()
	ctx := context.Background()
	rwPool, err := bootstrap.OpenPool(ctx, "postgres://app_rw:rw_pw@"+testPGDSNBase, 2)
	if err != nil {
		t.Fatalf("open untraced rw pool: %v", err)
	}
	defer rwPool.Close()

	ledgerRW, _ := schemaiso.NewRoleScopedPool(rwPool, "ledger_rw")
	kekBytes, _ := hex.DecodeString(testKEKHex)
	bidxBytes, _ := hex.DecodeString(testBidxHex)
	env, err := bootstrap.NewEnvelope(config.KEKConfig{ActiveKeyID: "kek-1", Keys: map[string][]byte{"kek-1": kekBytes}})
	if err != nil {
		t.Fatalf("new envelope: %v", err)
	}
	hasher, err := bootstrap.NewBlindIndexHasher(bidxBytes)
	if err != nil {
		t.Fatalf("new hasher: %v", err)
	}
	lw, err := bootstrap.BuildLedgerWiring(ledgerRW, nil, env, hasher, nil, nil, nil, nil, nil, 20, 10)
	if err != nil {
		t.Fatalf("build untraced ledger wiring: %v", err)
	}
	bus, err := bootstrap.NewCommandBus(bootstrap.CommandBusParams{})
	if err != nil {
		t.Fatalf("new cmd bus: %v", err)
	}
	if err := lw.CommandHandler.RegisterAll(bus); err != nil {
		t.Fatalf("register untraced ledger handlers: %v", err)
	}
	if err := command.Register(bus, command.Func[*transferscommandsv1.CreateTransfer](func(context.Context, *transferscommandsv1.CreateTransfer) error { return nil })); err != nil {
		t.Fatalf("noop register: %v", err)
	}
	txID := uuid.NewString()
	cmd := ledgerdomain.PlanPostJournalEntry(ledgerdomain.SettledTransferNotice{
		TransferID:           txID,
		SourceAccountID:      debitAccountID,
		DestinationAccountID: creditAccountID,
		AmountMinor:          amountMinor,
		Currency:             currency,
		ProviderRef:          "untraced-seed-ref",
		SettledAt:            time.Now().UTC(),
	}, ledgerdomain.AccountRef{}, ledgerdomain.AccountRef{}, time.Now().UTC())
	if err := bus.Dispatch(ctx, cmd); err != nil {
		t.Fatalf("post real journal entry for nonzero account test: %v", err)
	}
	return txID
}
