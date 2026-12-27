package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

const testThreshold int64 = 1000000

func baseCreatedV2(now time.Time, amount int64, requiresApproval bool) eventsv2.TransferCreated {
	return eventsv2.TransferCreated{
		TransferID:               "tx-1",
		SourceAccountID:          "acc-src",
		DestinationAccountID:     "acc-dst",
		BeneficiaryName:          "Acme Treasury",
		BeneficiaryAccountNumber: "1234567890",
		BeneficiaryRoutingNumber: "021000021",
		AmountMinor:              amount,
		Currency:                 "USD",
		IdempotencyKey:           "idem-1",
		CreatedBy:                "op-1",
		CreatedAt:                now,
		RequiresApproval:         requiresApproval,
	}
}

func TestTransferDecider_CreateTransfer(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	ref := "INV-42"

	t.Run("within_threshold_creates_pending_v2", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given().
			When("tx-1", domain.CreateTransfer{
				TransferID:               "tx-1",
				SourceAccountID:          "acc-src",
				DestinationAccountID:     "acc-dst",
				BeneficiaryName:          "Acme Treasury",
				BeneficiaryAccountNumber: "1234567890",
				BeneficiaryRoutingNumber: "021000021",
				AmountMinor:              testThreshold, // exact threshold -> no approval required
				Currency:                 "USD",
				Reference:                &ref,
				IdempotencyKey:           "idem-1",
				CreatedBy:                "op-1",
				CreatedAt:                now,
				ApprovalThresholdMinor:   testThreshold,
			}, domain.DecideCreateTransfer).
			Then(eventsv2.TransferCreated{
				TransferID:               "tx-1",
				SourceAccountID:          "acc-src",
				DestinationAccountID:     "acc-dst",
				BeneficiaryName:          "Acme Treasury",
				BeneficiaryAccountNumber: "1234567890",
				BeneficiaryRoutingNumber: "021000021",
				AmountMinor:              testThreshold,
				Currency:                 "USD",
				Reference:                &ref,
				IdempotencyKey:           "idem-1",
				CreatedBy:                "op-1",
				CreatedAt:                now,
				RequiresApproval:         false,
			}).
			ThenState(func(s domain.Transfer) {
				if s.Status != domain.StatusPending || s.RequiresApproval {
					t.Fatalf("status=%s requiresApproval=%v, want pending/false", s.Status, s.RequiresApproval)
				}
			})
	})

	t.Run("above_threshold_creates_pending_approval_v2", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given().
			When("tx-1", domain.CreateTransfer{
				TransferID:               "tx-1",
				SourceAccountID:          "acc-src",
				DestinationAccountID:     "acc-dst",
				BeneficiaryName:          "Acme Treasury",
				BeneficiaryAccountNumber: "1234567890",
				BeneficiaryRoutingNumber: "021000021",
				AmountMinor:              testThreshold + 1,
				Currency:                 "USD",
				IdempotencyKey:           "idem-hv",
				CreatedBy:                "op-1",
				CreatedAt:                now,
				ApprovalThresholdMinor:   testThreshold,
			}, domain.DecideCreateTransfer).
			Then(eventsv2.TransferCreated{
				TransferID:               "tx-1",
				SourceAccountID:          "acc-src",
				DestinationAccountID:     "acc-dst",
				BeneficiaryName:          "Acme Treasury",
				BeneficiaryAccountNumber: "1234567890",
				BeneficiaryRoutingNumber: "021000021",
				AmountMinor:              testThreshold + 1,
				Currency:                 "USD",
				IdempotencyKey:           "idem-hv",
				CreatedBy:                "op-1",
				CreatedAt:                now,
				RequiresApproval:         true,
			}).
			ThenState(func(s domain.Transfer) {
				if s.Status != domain.StatusPendingApproval || !s.RequiresApproval {
					t.Fatalf("status=%s requiresApproval=%v, want pending_approval/true", s.Status, s.RequiresApproval)
				}
			})
	})

	t.Run("zero_threshold_requires_approval_for_positive_transfer", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given().
			When("tx-1", domain.CreateTransfer{
				TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
				BeneficiaryName: "Acme", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "222",
				AmountMinor: 1, Currency: "USD", IdempotencyKey: "k0", CreatedBy: "op", CreatedAt: now,
				ApprovalThresholdMinor: 0,
			}, domain.DecideCreateTransfer).
			ThenState(func(s domain.Transfer) {
				if s.Status != domain.StatusPendingApproval {
					t.Fatalf("status = %s, want pending_approval", s.Status)
				}
			})
	})

	t.Run("invalid_requests_rejected", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.CreateTransfer
		}{
			{
				name: "negative_threshold",
				cmd: domain.CreateTransfer{
					TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
					BeneficiaryName: "Acme", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "222",
					AmountMinor: 100, Currency: "USD", IdempotencyKey: "k1", CreatedBy: "op", CreatedAt: now,
					ApprovalThresholdMinor: -1,
				},
			},
			{
				name: "non_positive_amount",
				cmd: domain.CreateTransfer{
					TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
					BeneficiaryName: "Acme", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "222",
					AmountMinor: 0, Currency: "USD", IdempotencyKey: "k1", CreatedBy: "op", CreatedAt: now,
				},
			},
			{
				name: "same_source_and_dest",
				cmd: domain.CreateTransfer{
					TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "a",
					BeneficiaryName: "Acme", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "222",
					AmountMinor: 100, Currency: "USD", IdempotencyKey: "k1", CreatedBy: "op", CreatedAt: now,
				},
			},
			{
				name: "invalid_currency",
				cmd: domain.CreateTransfer{
					TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
					BeneficiaryName: "Acme", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "222",
					AmountMinor: 100, Currency: "usd", IdempotencyKey: "k1", CreatedBy: "op", CreatedAt: now,
				},
			},
			{
				name: "missing_beneficiary_name",
				cmd: domain.CreateTransfer{
					TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
					BeneficiaryName: "", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "222",
					AmountMinor: 100, Currency: "USD", IdempotencyKey: "k1", CreatedBy: "op", CreatedAt: now,
				},
			},
			{
				name: "missing_beneficiary_account",
				cmd: domain.CreateTransfer{
					TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
					BeneficiaryName: "Acme", BeneficiaryAccountNumber: "", BeneficiaryRoutingNumber: "222",
					AmountMinor: 100, Currency: "USD", IdempotencyKey: "k1", CreatedBy: "op", CreatedAt: now,
				},
			},
			{
				name: "missing_beneficiary_routing",
				cmd: domain.CreateTransfer{
					TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
					BeneficiaryName: "Acme", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "",
					AmountMinor: 100, Currency: "USD", IdempotencyKey: "k1", CreatedBy: "op", CreatedAt: now,
				},
			},
			{
				name: "missing_idempotency_key",
				cmd: domain.CreateTransfer{
					TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
					BeneficiaryName: "Acme", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "222",
					AmountMinor: 100, Currency: "USD", IdempotencyKey: "", CreatedBy: "op", CreatedAt: now,
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
					Given().
					When("tx-1", tc.cmd, domain.DecideCreateTransfer).
					ThenErrorIs(domain.ErrInvalidTransferRequest)
			})
		}
	})

	t.Run("existing_stream_rejected_as_duplicate_key", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(baseCreatedV2(now, 25000, false)).
			When("tx-1", domain.CreateTransfer{
				TransferID: "tx-1", SourceAccountID: "a", DestinationAccountID: "b",
				BeneficiaryName: "Acme", BeneficiaryAccountNumber: "111", BeneficiaryRoutingNumber: "222",
				AmountMinor: 100, Currency: "USD", IdempotencyKey: "idem-1", CreatedBy: "op", CreatedAt: now,
			}, domain.DecideCreateTransfer).
			ThenErrorIs(domain.ErrDuplicateIdempotencyKey)
	})
}

func TestTransferDecider_DualControlAndReversal(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	reason := "looks good"
	hvCreated := baseCreatedV2(now, 2_000_000, true)
	approved := eventsv1.TransferApproved{TransferID: "tx-1", ApprovedBy: "approver-1", Reason: &reason, ApprovedAt: now.Add(time.Second)}
	rejected := eventsv1.TransferRejected{TransferID: "tx-1", RejectedBy: "approver-1", Reason: &reason, RejectedAt: now.Add(time.Second)}
	submitted := eventsv1.TransferSubmitted{TransferID: "tx-1", ProviderRef: "prov-1", SubmittedAt: now.Add(2 * time.Second)}
	settled := eventsv1.TransferSettled{
		TransferID: "tx-1", SourceAccountID: "acc-src", DestinationAccountID: "acc-dst",
		AmountMinor: 2_000_000, Currency: "USD", ProviderRef: "prov-1", SettledAt: now.Add(3 * time.Second),
	}
	reversed := eventsv1.TransferReversed{
		TransferID: "tx-1", SourceAccountID: "acc-src", DestinationAccountID: "acc-dst",
		AmountMinor: 2_000_000, Currency: "USD", ProviderRef: "prov-1",
		ReversedBy: "approver-1", Reason: "duplicate wire", ReversedAt: now.Add(4 * time.Second),
	}

	t.Run("approve_high_value_transitions_to_pending", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated).
			When("tx-1", domain.ApproveTransfer{TransferID: "tx-1", ApprovedBy: "approver-1", Reason: &reason, ApprovedAt: approved.ApprovedAt}, domain.DecideApproveTransfer).
			Then(approved).
			ThenState(func(s domain.Transfer) {
				if s.Status != domain.StatusPending || s.ApprovedBy != "approver-1" {
					t.Fatalf("unexpected state: status=%s approvedBy=%s", s.Status, s.ApprovedBy)
				}
			})
	})

	t.Run("self_approval_and_self_rejection_forbidden", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated).
			When("tx-1", domain.ApproveTransfer{TransferID: "tx-1", ApprovedBy: "op-1", ApprovedAt: approved.ApprovedAt}, domain.DecideApproveTransfer).
			ThenErrorIs(domain.ErrSelfApprovalForbidden)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated).
			When("tx-1", domain.RejectTransfer{TransferID: "tx-1", RejectedBy: "op-1", RejectedAt: rejected.RejectedAt}, domain.DecideRejectTransfer).
			ThenErrorIs(domain.ErrSelfApprovalForbidden)
	})

	t.Run("approve_reject_outside_pending_approval_rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(baseCreatedV2(now, 25000, false)).
			When("tx-1", domain.ApproveTransfer{TransferID: "tx-1", ApprovedBy: "approver-1", ApprovedAt: approved.ApprovedAt}, domain.DecideApproveTransfer).
			ThenErrorIs(domain.ErrTransferNotPendingApproval)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, rejected).
			When("tx-1", domain.RejectTransfer{TransferID: "tx-1", RejectedBy: "approver-2", RejectedAt: rejected.RejectedAt}, domain.DecideRejectTransfer).
			ThenErrorIs(domain.ErrTransferNotPendingApproval)
	})

	t.Run("rejected_transfer_blocks_all_downstream_transitions", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated).
			When("tx-1", domain.RejectTransfer{TransferID: "tx-1", RejectedBy: "approver-1", Reason: &reason, RejectedAt: rejected.RejectedAt}, domain.DecideRejectTransfer).
			Then(rejected)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, rejected).
			When("tx-1", domain.SubmitTransfer{TransferID: "tx-1", ProviderRef: "prov-1", SubmittedAt: submitted.SubmittedAt}, domain.DecideSubmitTransfer).
			ThenErrorIs(domain.ErrTransferNotPending)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, rejected).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 2_000_000, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			ThenErrorIs(domain.ErrTransferNotSettleable)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, rejected).
			When("tx-1", domain.FailTransfer{TransferID: "tx-1", Reason: "err", FailedAt: now.Add(time.Minute)}, domain.DecideFailTransfer).
			ThenErrorIs(domain.ErrTransferAlreadyFinalized)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, rejected).
			When("tx-1", domain.CancelTransfer{TransferID: "tx-1", Reason: "cancel", CancelledAt: now.Add(time.Minute)}, domain.DecideCancelTransfer).
			ThenErrorIs(domain.ErrTransferNotCancellable)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, rejected).
			When("tx-1", domain.ReverseTransfer{TransferID: "tx-1", ReversedBy: "approver-1", Reason: "rev", ReversedAt: reversed.ReversedAt}, domain.DecideReverseTransfer).
			ThenErrorIs(domain.ErrTransferNotReversible)
	})

	t.Run("cancel_allowed_in_pending_approval", func(t *testing.T) {
		cancelled := eventsv1.TransferCancelled{TransferID: "tx-1", Reason: "user_cancel", CancelledAt: now.Add(time.Second)}
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated).
			When("tx-1", domain.CancelTransfer{TransferID: "tx-1", Reason: "user_cancel", CancelledAt: cancelled.CancelledAt}, domain.DecideCancelTransfer).
			Then(cancelled)
	})

	t.Run("settle_rejected_in_pending_approval", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 2_000_000, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			ThenErrorIs(domain.ErrTransferNotSettleable)
	})

	t.Run("reverse_settled_and_idempotent_noop_and_guards", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, approved, submitted, settled).
			When("tx-1", domain.ReverseTransfer{TransferID: "tx-1", ReversedBy: "approver-1", Reason: "duplicate wire", ReversedAt: reversed.ReversedAt}, domain.DecideReverseTransfer).
			Then(reversed)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, approved, submitted, settled, reversed).
			When("tx-1", domain.ReverseTransfer{TransferID: "tx-1", ReversedBy: "approver-2", Reason: "retry", ReversedAt: reversed.ReversedAt.Add(time.Minute)}, domain.DecideReverseTransfer).
			ThenNoEvents()

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, approved, submitted, settled).
			When("tx-1", domain.ReverseTransfer{TransferID: "tx-1", ReversedBy: "approver-1", Reason: "   ", ReversedAt: reversed.ReversedAt}, domain.DecideReverseTransfer).
			ThenErrorIs(domain.ErrInvalidReversalRequest)

		for _, tc := range []struct {
			name    string
			history []any
		}{
			{"pending_approval", []any{hvCreated}},
			{"pending", []any{baseCreatedV2(now, 25000, false)}},
			{"submitted", []any{hvCreated, approved, submitted}},
			{"failed", []any{hvCreated, approved, submitted, eventsv1.TransferFailed{TransferID: "tx-1", Reason: "f", FailedAt: now.Add(time.Minute)}}},
			{"cancelled", []any{hvCreated, eventsv1.TransferCancelled{TransferID: "tx-1", Reason: "c", CancelledAt: now.Add(time.Minute)}}},
		} {
			t.Run("reverse_"+tc.name, func(t *testing.T) {
				spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
					Given(tc.history...).
					When("tx-1", domain.ReverseTransfer{TransferID: "tx-1", ReversedBy: "approver-1", Reason: "bad state", ReversedAt: reversed.ReversedAt}, domain.DecideReverseTransfer).
					ThenErrorIs(domain.ErrTransferNotReversible)
			})
		}

		// Reversed transfer rejects settle, fail, cancel.
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, approved, submitted, settled, reversed).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 2_000_000, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			ThenErrorIs(domain.ErrTransferNotSettleable)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, approved, submitted, settled, reversed).
			When("tx-1", domain.FailTransfer{TransferID: "tx-1", Reason: "late", FailedAt: now.Add(time.Minute)}, domain.DecideFailTransfer).
			ThenErrorIs(domain.ErrTransferAlreadyFinalized)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(hvCreated, approved, submitted, settled, reversed).
			When("tx-1", domain.CancelTransfer{TransferID: "tx-1", Reason: "late", CancelledAt: now.Add(time.Minute)}, domain.DecideCancelTransfer).
			ThenErrorIs(domain.ErrTransferNotCancellable)
	})
}

func TestTransferDecider_Lifecycle(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	created := baseCreatedV2(now, 25000, false)
	submitted := eventsv1.TransferSubmitted{TransferID: "tx-1", ProviderRef: "prov-1", SubmittedAt: now.Add(time.Second)}
	settled := eventsv1.TransferSettled{
		TransferID: "tx-1", SourceAccountID: "acc-src", DestinationAccountID: "acc-dst",
		AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-1", SettledAt: now.Add(2 * time.Second),
	}
	failed := eventsv1.TransferFailed{TransferID: "tx-1", Reason: "insufficient_liquidity", FailedAt: now.Add(2 * time.Second)}
	cancelled := eventsv1.TransferCancelled{TransferID: "tx-1", Reason: "operator_cancel", CancelledAt: now.Add(time.Second)}

	t.Run("submit_pending_ok", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created).
			When("tx-1", domain.SubmitTransfer{TransferID: "tx-1", ProviderRef: "prov-1", SubmittedAt: submitted.SubmittedAt}, domain.DecideSubmitTransfer).
			Then(submitted)
	})

	t.Run("submit_non_pending_rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted).
			When("tx-1", domain.SubmitTransfer{TransferID: "tx-1", ProviderRef: "prov-2", SubmittedAt: now.Add(3 * time.Second)}, domain.DecideSubmitTransfer).
			ThenErrorIs(domain.ErrTransferNotPending)
	})

	t.Run("settle_submitted_and_duplicate_noop", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			Then(settled)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted, settled).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt.Add(time.Minute)}, domain.DecideSettleTransfer).
			ThenNoEvents()

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted, settled).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-DIFFERENT", SettledAt: settled.SettledAt.Add(time.Minute)}, domain.DecideSettleTransfer).
			ThenErrorIs(domain.ErrTransferNotSettleable)
	})

	t.Run("settle_pending_directly_ok", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			Then(settled)
	})

	t.Run("settle_rejects_failed_cancelled_and_mismatch", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, failed).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			ThenErrorIs(domain.ErrTransferNotSettleable)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, cancelled).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			ThenErrorIs(domain.ErrTransferNotSettleable)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 999, Currency: "USD", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			ThenErrorIs(domain.ErrAmountOrCurrencyMismatch)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted).
			When("tx-1", domain.SettleTransfer{TransferID: "tx-1", AmountMinor: 25000, Currency: "EUR", ProviderRef: "prov-1", SettledAt: settled.SettledAt}, domain.DecideSettleTransfer).
			ThenErrorIs(domain.ErrAmountOrCurrencyMismatch)
	})

	t.Run("fail_transfer_and_idempotency", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted).
			When("tx-1", domain.FailTransfer{TransferID: "tx-1", Reason: "insufficient_liquidity", FailedAt: failed.FailedAt}, domain.DecideFailTransfer).
			Then(failed)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted, failed).
			When("tx-1", domain.FailTransfer{TransferID: "tx-1", Reason: "insufficient_liquidity", FailedAt: failed.FailedAt.Add(time.Minute)}, domain.DecideFailTransfer).
			ThenNoEvents()

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted, settled).
			When("tx-1", domain.FailTransfer{TransferID: "tx-1", Reason: "late_error", FailedAt: failed.FailedAt}, domain.DecideFailTransfer).
			ThenErrorIs(domain.ErrTransferAlreadyFinalized)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, cancelled).
			When("tx-1", domain.FailTransfer{TransferID: "tx-1", Reason: "late_error", FailedAt: failed.FailedAt}, domain.DecideFailTransfer).
			ThenErrorIs(domain.ErrTransferAlreadyFinalized)

		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created, submitted, failed).
			When("tx-1", domain.FailTransfer{TransferID: "tx-1", Reason: "different_reason", FailedAt: failed.FailedAt}, domain.DecideFailTransfer).
			ThenErrorIs(domain.ErrTransferAlreadyFinalized)
	})

	t.Run("cancel_only_pending_or_pending_approval", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(created).
			When("tx-1", domain.CancelTransfer{TransferID: "tx-1", Reason: "operator_cancel", CancelledAt: cancelled.CancelledAt}, domain.DecideCancelTransfer).
			Then(cancelled)

		for _, tc := range []struct {
			name    string
			history []any
		}{
			{"submitted", []any{created, submitted}},
			{"settled", []any{created, submitted, settled}},
			{"failed", []any{created, submitted, failed}},
			{"cancelled", []any{created, cancelled}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
					Given(tc.history...).
					When("tx-1", domain.CancelTransfer{TransferID: "tx-1", Reason: "too_late", CancelledAt: cancelled.CancelledAt}, domain.DecideCancelTransfer).
					ThenErrorIs(domain.ErrTransferNotCancellable)
			})
		}
	})

	t.Run("policy_should_dispatch_on_create", func(t *testing.T) {
		if !domain.ShouldDispatchOnCreate(baseCreatedV2(now, 100, false)) {
			t.Fatal("expected dispatch when RequiresApproval=false")
		}
		if domain.ShouldDispatchOnCreate(baseCreatedV2(now, 2_000_000, true)) {
			t.Fatal("expected NO dispatch when RequiresApproval=true")
		}
	})
}
