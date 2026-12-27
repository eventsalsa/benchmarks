package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/hash"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferspersistence "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

const pgUniqueViolation = "23505"

// CommandHandlers implements transfers write handlers over an event-sourced repository
// and snapshotted adapter.
type CommandHandlers struct {
	rwDB              cqrspostgres.TxBeginner
	repo              *cqrspostgres.EventRepository[any]
	adapter           persistence.Adapter[domain.Transfer, any]
	hasher            *hash.HMACHasher
	approvalThreshold int64
}

// NewCommandHandlers constructs transfers CommandHandlers.
func NewCommandHandlers(
	rwDB cqrspostgres.TxBeginner,
	repo *cqrspostgres.EventRepository[any],
	adapter persistence.Adapter[domain.Transfer, any],
	hasher *hash.HMACHasher,
	approvalThreshold int64,
) (*CommandHandlers, error) {
	if rwDB == nil || repo == nil || hasher == nil {
		return nil, fmt.Errorf("transfers CommandHandlers: rwDB, repo, and hasher must not be nil")
	}
	if approvalThreshold < 0 {
		return nil, fmt.Errorf("transfers CommandHandlers: approvalThreshold must be non-negative")
	}
	return &CommandHandlers{
		rwDB:              rwDB,
		repo:              repo,
		adapter:           adapter,
		hasher:            hasher,
		approvalThreshold: approvalThreshold,
	}, nil
}

// RegisterAll binds all transfers public and internal command handlers to bus.
func (h *CommandHandlers) RegisterAll(bus *command.Bus) error {
	if err := command.Register(bus, command.Func[*transferscommandsv1.CreateTransfer](h.CreateTransfer)); err != nil {
		return err
	}

	approveH, err := persistence.NewCommandHandler(
		h.adapter,
		func(cmd *transferscommandsv1.ApproveTransfer) string { return cmd.GetTransferId() },
		func(state domain.Transfer, cmd *transferscommandsv1.ApproveTransfer) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidTransferRequest
			}
			approvedAt := time.Now().UTC()
			if ts := cmd.GetApprovedAt(); ts != nil && ts.IsValid() {
				approvedAt = ts.AsTime().UTC()
			}
			var reason *string
			if cmd.Reason != nil {
				r := cmd.GetReason()
				reason = &r
			}
			return domain.DecideApproveTransfer(state, domain.ApproveTransfer{
				TransferID: cmd.GetTransferId(),
				ApprovedBy: cmd.GetApprovedBy(),
				Reason:     reason,
				ApprovedAt: approvedAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err = command.Register(bus, approveH); err != nil {
		return err
	}

	rejectH, err := persistence.NewCommandHandler(
		h.adapter,
		func(cmd *transferscommandsv1.RejectTransfer) string { return cmd.GetTransferId() },
		func(state domain.Transfer, cmd *transferscommandsv1.RejectTransfer) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidTransferRequest
			}
			rejectedAt := time.Now().UTC()
			if ts := cmd.GetRejectedAt(); ts != nil && ts.IsValid() {
				rejectedAt = ts.AsTime().UTC()
			}
			var reason *string
			if cmd.Reason != nil {
				r := cmd.GetReason()
				reason = &r
			}
			return domain.DecideRejectTransfer(state, domain.RejectTransfer{
				TransferID: cmd.GetTransferId(),
				RejectedBy: cmd.GetRejectedBy(),
				Reason:     reason,
				RejectedAt: rejectedAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err = command.Register(bus, rejectH); err != nil {
		return err
	}

	reverseH, err := persistence.NewCommandHandler(
		h.adapter,
		func(cmd *transferscommandsv1.ReverseTransfer) string { return cmd.GetTransferId() },
		func(state domain.Transfer, cmd *transferscommandsv1.ReverseTransfer) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidReversalRequest
			}
			reversedAt := time.Now().UTC()
			if ts := cmd.GetReversedAt(); ts != nil && ts.IsValid() {
				reversedAt = ts.AsTime().UTC()
			}
			return domain.DecideReverseTransfer(state, domain.ReverseTransfer{
				TransferID: cmd.GetTransferId(),
				ReversedBy: cmd.GetReversedBy(),
				Reason:     cmd.GetReason(),
				ReversedAt: reversedAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err = command.Register(bus, reverseH); err != nil {
		return err
	}

	cancelH, err := persistence.NewCommandHandler(
		h.adapter,
		func(cmd *transferscommandsv1.CancelTransfer) string { return cmd.GetTransferId() },
		func(state domain.Transfer, cmd *transferscommandsv1.CancelTransfer) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidTransferRequest
			}
			cancelledAt := time.Now().UTC()
			if ts := cmd.GetCancelledAt(); ts != nil && ts.IsValid() {
				cancelledAt = ts.AsTime().UTC()
			}
			return domain.DecideCancelTransfer(state, domain.CancelTransfer{
				TransferID:  cmd.GetTransferId(),
				Reason:      cmd.GetReason(),
				CancelledAt: cancelledAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err = command.Register(bus, cancelH); err != nil {
		return err
	}

	settleH, err := persistence.NewCommandHandler(
		h.adapter,
		func(cmd *transferscommandsv1.SettleTransfer) string { return cmd.GetTransferId() },
		func(state domain.Transfer, cmd *transferscommandsv1.SettleTransfer) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidTransferRequest
			}
			settledAt := time.Now().UTC()
			if ts := cmd.GetSettledAt(); ts != nil && ts.IsValid() {
				settledAt = ts.AsTime().UTC()
			}
			return domain.DecideSettleTransfer(state, domain.SettleTransfer{
				TransferID:  cmd.GetTransferId(),
				AmountMinor: cmd.GetAmountMinor(),
				Currency:    cmd.GetCurrency(),
				ProviderRef: cmd.GetProviderRef(),
				SettledAt:   settledAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err = command.Register(bus, settleH); err != nil {
		return err
	}

	failH, err := persistence.NewCommandHandler(
		h.adapter,
		func(cmd *transferscommandsv1.FailTransfer) string { return cmd.GetTransferId() },
		func(state domain.Transfer, cmd *transferscommandsv1.FailTransfer) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidTransferRequest
			}
			failedAt := time.Now().UTC()
			if ts := cmd.GetFailedAt(); ts != nil && ts.IsValid() {
				failedAt = ts.AsTime().UTC()
			}
			return domain.DecideFailTransfer(state, domain.FailTransfer{
				TransferID: cmd.GetTransferId(),
				Reason:     cmd.GetReason(),
				FailedAt:   failedAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err = command.Register(bus, failH); err != nil {
		return err
	}

	submitH, err := persistence.NewCommandHandler(
		h.adapter,
		func(cmd domain.SubmitTransfer) string { return cmd.TransferID },
		domain.DecideSubmitTransfer,
	)
	if err != nil {
		return err
	}
	return command.Register(bus, submitH)
}

// CreateTransfer enforces idempotency_key uniqueness inside the same write transaction
// as the event-store append and inline projection update.
func (h *CommandHandlers) CreateTransfer(ctx context.Context, cmd *transferscommandsv1.CreateTransfer) error {
	if cmd == nil {
		return domain.ErrInvalidTransferRequest
	}
	if _, err := uuid.Parse(cmd.GetTransferId()); err != nil {
		return domain.ErrInvalidTransferRequest
	}
	if _, err := uuid.Parse(cmd.GetSourceAccountId()); err != nil {
		return domain.ErrInvalidTransferRequest
	}
	if _, err := uuid.Parse(cmd.GetDestinationAccountId()); err != nil {
		return domain.ErrInvalidTransferRequest
	}
	createdAt := time.Now().UTC()
	if ts := cmd.GetCreatedAt(); ts != nil && ts.IsValid() {
		createdAt = ts.AsTime().UTC()
	}
	var ref *string
	if cmd.Reference != nil {
		r := cmd.GetReference()
		ref = &r
	}
	dCmd := domain.CreateTransfer{
		TransferID:               cmd.GetTransferId(),
		SourceAccountID:          cmd.GetSourceAccountId(),
		DestinationAccountID:     cmd.GetDestinationAccountId(),
		BeneficiaryName:          cmd.GetBeneficiaryName(),
		BeneficiaryAccountNumber: cmd.GetBeneficiaryAccountNumber(),
		BeneficiaryRoutingNumber: cmd.GetBeneficiaryRoutingNumber(),
		AmountMinor:              cmd.GetAmountMinor(),
		Currency:                 cmd.GetCurrency(),
		Reference:                ref,
		IdempotencyKey:           cmd.GetIdempotencyKey(),
		CreatedBy:                cmd.GetCreatedBy(),
		CreatedAt:                createdAt,
		ApprovalThresholdMinor:   h.approvalThreshold,
	}

	return cqrspostgres.InTx(ctx, h.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
		state := domain.InitialTransfer(dCmd.TransferID)
		events, err := domain.DecideCreateTransfer(state, dCmd)
		if err != nil {
			return err
		}
		bidx := transferspersistence.IdempotencyKeyBlindIndex(h.hasher, dCmd.IdempotencyKey)
		if _, err := tx.Exec(txCtx, `
			INSERT INTO transfers.idempotency_keys (transfer_id, idempotency_key_bidx, created_at)
			VALUES ($1, $2, $3)
		`, dCmd.TransferID, bidx, dCmd.CreatedAt); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
				return domain.ErrDuplicateIdempotencyKey
			}
			return err
		}
		return h.repo.AppendTx(txCtx, tx, dCmd.TransferID, 0, events)
	})
}
