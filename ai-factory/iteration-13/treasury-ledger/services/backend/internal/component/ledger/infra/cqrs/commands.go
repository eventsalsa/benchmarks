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
	"eventsalsa.dev/snapshot"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgercommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
)

const pgUniqueViolation = "23505"

// CommandHandlers implements ledger write handlers over event-sourced repositories
// and snapshotted adapters/repositories.
type CommandHandlers struct {
	rwDB           cqrspostgres.TxBeginner
	accountRepo    *cqrspostgres.EventRepository[any]
	accountAdapter persistence.Adapter[domain.Account, any]
	accountSnap    *snapshot.Repository[domain.Account]
	accountPolicy  snapshot.Policy
	journalRepo    *cqrspostgres.EventRepository[any]
	journalSnap    *snapshot.Repository[domain.JournalEntry]
	journalPolicy  snapshot.Policy
}

// NewCommandHandlers constructs ledger CommandHandlers.
func NewCommandHandlers(
	rwDB cqrspostgres.TxBeginner,
	accountRepo *cqrspostgres.EventRepository[any],
	accountAdapter persistence.Adapter[domain.Account, any],
	accountSnap *snapshot.Repository[domain.Account],
	accountPolicy snapshot.Policy,
	journalRepo *cqrspostgres.EventRepository[any],
	journalSnap *snapshot.Repository[domain.JournalEntry],
	journalPolicy snapshot.Policy,
) (*CommandHandlers, error) {
	if rwDB == nil || accountRepo == nil || journalRepo == nil ||
		accountSnap == nil || accountPolicy == nil || journalSnap == nil || journalPolicy == nil {
		return nil, fmt.Errorf("ledger CommandHandlers: all dependencies must be non-nil")
	}
	return &CommandHandlers{
		rwDB:           rwDB,
		accountRepo:    accountRepo,
		accountAdapter: accountAdapter,
		accountSnap:    accountSnap,
		accountPolicy:  accountPolicy,
		journalRepo:    journalRepo,
		journalSnap:    journalSnap,
		journalPolicy:  journalPolicy,
	}, nil
}

// RegisterAll binds all ledger public and internal command handlers to bus.
func (h *CommandHandlers) RegisterAll(bus *command.Bus) error {
	if err := command.Register(bus, command.Func[*ledgercommandsv1.OpenAccount](h.OpenAccount)); err != nil {
		return err
	}
	freezeH, err := persistence.NewCommandHandler(
		h.accountAdapter,
		func(cmd *ledgercommandsv1.FreezeAccount) string { return cmd.GetAccountId() },
		func(state domain.Account, cmd *ledgercommandsv1.FreezeAccount) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidAccountRequest
			}
			frozenAt := time.Now().UTC()
			if ts := cmd.GetFrozenAt(); ts != nil && ts.IsValid() {
				frozenAt = ts.AsTime().UTC()
			}
			return domain.DecideFreezeAccount(state, domain.FreezeAccount{
				AccountID: cmd.GetAccountId(),
				Reason:    cmd.GetReason(),
				FrozenAt:  frozenAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err = command.Register(bus, freezeH); err != nil {
		return err
	}
	if err = command.Register(bus, command.Func[*ledgercommandsv1.CloseAccount](h.CloseAccount)); err != nil {
		return err
	}
	if err = command.Register(bus, command.Func[domain.PostJournalEntry](h.PostJournalEntry)); err != nil {
		return err
	}
	return command.Register(bus, command.Func[domain.PostReversalJournalEntry](h.PostReversalJournalEntry))
}

// OpenAccount opens a new ledger account and enforces blind-index uniqueness atomically.
func (h *CommandHandlers) OpenAccount(ctx context.Context, cmd *ledgercommandsv1.OpenAccount) error {
	if cmd == nil {
		return domain.ErrInvalidAccountRequest
	}
	if _, err := uuid.Parse(cmd.GetAccountId()); err != nil {
		return domain.ErrInvalidAccountRequest
	}
	openedAt := time.Now().UTC()
	if ts := cmd.GetOpenedAt(); ts != nil && ts.IsValid() {
		openedAt = ts.AsTime().UTC()
	}
	dCmd := domain.OpenAccount{
		AccountID:      cmd.GetAccountId(),
		OwnerName:      cmd.GetOwnerName(),
		AccountNumber:  cmd.GetAccountNumber(),
		RoutingNumber:  cmd.GetRoutingNumber(),
		AccountType:    cmd.GetAccountType(),
		Currency:       cmd.GetCurrency(),
		AllowOverdraft: cmd.GetAllowOverdraft(),
		OpenedAt:       openedAt,
	}

	return cqrspostgres.InTx(ctx, h.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
		state := domain.InitialAccount(dCmd.AccountID)
		events, err := domain.DecideOpenAccount(state, dCmd)
		if err != nil {
			return err
		}
		if err := h.accountRepo.AppendTx(txCtx, tx, dCmd.AccountID, 0, events); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
				return domain.ErrDuplicateAccount
			}
			return err
		}
		return nil
	})
}

// CloseAccount closes a zero-balance account using snapshot load/save inside
// the write TX. Lock order: account_summaries FIRST, then account_balances.
func (h *CommandHandlers) CloseAccount(ctx context.Context, cmd *ledgercommandsv1.CloseAccount) error {
	if cmd == nil {
		return domain.ErrInvalidAccountRequest
	}
	accountID := cmd.GetAccountId()
	if _, err := uuid.Parse(accountID); err != nil {
		return domain.ErrInvalidAccountRequest
	}
	closedAt := time.Now().UTC()
	if ts := cmd.GetClosedAt(); ts != nil && ts.IsValid() {
		closedAt = ts.AsTime().UTC()
	}
	return cqrspostgres.InTx(ctx, h.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
		// Step 1: Lock account_summaries BEFORE account_balances (canonical lock order).
		var status string
		if scanErr := tx.QueryRow(txCtx, `
			SELECT status FROM ledger.account_summaries WHERE account_id = $1 FOR UPDATE
		`, accountID).Scan(&status); scanErr != nil {
			if errors.Is(scanErr, pgx.ErrNoRows) {
				return domain.ErrAccountNotFound
			}
			return scanErr
		}
		// Step 2: Lock account_balances.
		var postedBalance int64
		if scanErr := tx.QueryRow(txCtx, `
			SELECT posted_minor FROM ledger.account_balances WHERE account_id = $1 FOR UPDATE
		`, accountID).Scan(&postedBalance); scanErr != nil {
			if errors.Is(scanErr, pgx.ErrNoRows) {
				return domain.ErrAccountNotFound
			}
			return scanErr
		}

		loaded, err := h.accountSnap.Load(txCtx, tx, accountID)
		if err != nil {
			return err
		}
		state := loaded.State
		if !state.Exists {
			return domain.ErrAccountNotFound
		}
		events, err := domain.DecideCloseAccount(state, domain.CloseAccount{
			AccountID:     accountID,
			PostedBalance: postedBalance,
			ClosedAt:      closedAt,
		})
		if err != nil || len(events) == 0 {
			return err
		}
		if err := h.accountRepo.AppendTx(txCtx, tx, accountID, loaded.StreamVersion, events); err != nil {
			return err
		}
		if h.accountPolicy(loaded.StreamVersion, loaded.SnapshotVersion, int64(len(events))) {
			nextState := state
			for _, ev := range events {
				nextState = domain.EvolveAccount(nextState, ev)
			}
			if err := h.accountSnap.Save(txCtx, tx, accountID, loaded.StreamVersion+int64(len(events)), nextState); err != nil {
				return fmt.Errorf("save account snapshot %s: %w", accountID, err)
			}
		}
		return nil
	})
}

// PostJournalEntry posts a balanced double-entry pair keyed deterministically by
// TransferID using snapshot load/save inside the write TX.
// Lock order: account_summaries (sorted ascending) FIRST, then account_balances (sorted ascending).
func (h *CommandHandlers) PostJournalEntry(ctx context.Context, cmd domain.PostJournalEntry) error {
	if cmd.TransferID == "" {
		return domain.ErrUnbalancedJournalEntry
	}
	streamID := cmd.TransferID
	cmd.JournalEntryID = streamID
	return h.postJournalStream(ctx, streamID, cmd.DebitAccountID, cmd.CreditAccountID, func(state domain.JournalEntry, debitRef, creditRef domain.AccountRef) ([]any, error) {
		cmd.DebitAccount = debitRef
		cmd.CreditAccount = creditRef
		return domain.DecidePostJournalEntry(state, cmd)
	})
}

// PostReversalJournalEntry posts a balanced reversing double-entry pair on a
// distinct deterministic stream identity derived from TransferID, preserving the
// original settlement stream untouched.
// Lock order: account_summaries (sorted ascending) FIRST, then account_balances (sorted ascending).
func (h *CommandHandlers) PostReversalJournalEntry(ctx context.Context, cmd domain.PostReversalJournalEntry) error {
	if cmd.TransferID == "" {
		return domain.ErrUnbalancedJournalEntry
	}
	streamID := domain.ReversalStreamID(cmd.TransferID)
	cmd.JournalEntryID = streamID
	return h.postJournalStream(ctx, streamID, cmd.DebitAccountID, cmd.CreditAccountID, func(state domain.JournalEntry, debitRef, creditRef domain.AccountRef) ([]any, error) {
		cmd.DebitAccount = debitRef
		cmd.CreditAccount = creditRef
		return domain.DecidePostReversalJournalEntry(state, cmd)
	})
}

func (h *CommandHandlers) postJournalStream(
	ctx context.Context,
	streamID, debitAccountID, creditAccountID string,
	decide func(state domain.JournalEntry, debitRef, creditRef domain.AccountRef) ([]any, error),
) error {
	return cqrspostgres.InTx(ctx, h.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
		loaded, err := h.journalSnap.Load(txCtx, tx, streamID)
		if err != nil {
			return err
		}
		state := loaded.State
		if state.Posted {
			return nil // fast-path idempotent no-op by deterministic stream identity
		}

		// Canonical ascending lock order across both accounts to prevent deadlocks
		// with concurrent opposite-direction postings or CloseAccount.
		firstID, secondID := orderedPair(debitAccountID, creditAccountID)
		refs := make(map[string]domain.AccountRef, 2)
		for _, id := range []string{firstID, secondID} {
			if id == "" {
				continue
			}
			if _, seen := refs[id]; seen {
				continue
			}
			ref, loadErr := loadAccountRefForShare(txCtx, tx, id)
			if loadErr != nil {
				return loadErr
			}
			refs[id] = ref
		}
		for _, id := range []string{firstID, secondID} {
			if id == "" {
				continue
			}
			if ref, ok := refs[id]; ok && ref.Exists {
				if lockErr := lockAccountBalanceForUpdate(txCtx, tx, id); lockErr != nil {
					return lockErr
				}
			}
		}

		events, err := decide(state, refs[debitAccountID], refs[creditAccountID])
		if err != nil || len(events) == 0 {
			return err
		}
		if err := h.journalRepo.AppendTx(txCtx, tx, streamID, loaded.StreamVersion, events); err != nil {
			return err
		}
		if h.journalPolicy(loaded.StreamVersion, loaded.SnapshotVersion, int64(len(events))) {
			nextState := state
			for _, ev := range events {
				nextState = domain.EvolveJournalEntry(nextState, ev)
			}
			if err := h.journalSnap.Save(txCtx, tx, streamID, loaded.StreamVersion+int64(len(events)), nextState); err != nil {
				return fmt.Errorf("save journal entry snapshot %s: %w", streamID, err)
			}
		}
		return nil
	})
}

func orderedPair(a, b string) (string, string) {
	if a <= b {
		return a, b
	}
	return b, a
}

func lockAccountBalanceForUpdate(ctx context.Context, tx pgx.Tx, accountID string) error {
	var posted int64
	err := tx.QueryRow(ctx, `
		SELECT posted_minor FROM ledger.account_balances WHERE account_id = $1 FOR UPDATE
	`, accountID).Scan(&posted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

func loadAccountRefForShare(ctx context.Context, tx pgx.Tx, accountID string) (domain.AccountRef, error) {
	if _, err := uuid.Parse(accountID); err != nil {
		return domain.AccountRef{AccountID: accountID, Exists: false}, nil
	}
	var (
		currency string
		status   string
	)
	err := tx.QueryRow(ctx, `
		SELECT currency, status
		FROM ledger.account_summaries
		WHERE account_id = $1
		FOR SHARE
	`, accountID).Scan(&currency, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AccountRef{AccountID: accountID, Exists: false}, nil
	}
	if err != nil {
		return domain.AccountRef{}, err
	}
	return domain.AccountRef{
		AccountID: accountID,
		Currency:  currency,
		Status:    domain.AccountStatus(status),
		Exists:    true,
	}, nil
}
