package cqrs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/pgerr"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// PostJournalEntryHandler validates account status/currency, idempotency_key equivalence,
// and snapshot load/save atomically inside one write transaction.
type PostJournalEntryHandler struct {
	rt *LedgerRuntime
}

// NewPostJournalEntryHandler constructs a PostJournalEntryHandler.
func NewPostJournalEntryHandler(rt *LedgerRuntime) *PostJournalEntryHandler {
	return &PostJournalEntryHandler{rt: rt}
}

// Handle executes *cmdsv1.PostJournalEntry inside one explicit PostgreSQL transaction.
func (h *PostJournalEntryHandler) Handle(ctx context.Context, pb *cmdsv1.PostJournalEntry) error {
	if pb == nil {
		return domain.ErrInvalidJournalEntry
	}
	postedAt, ok := timestamps.ToTime(pb.GetPostedAt())
	if !ok {
		postedAt = time.Now().UTC()
	}
	lines := make([]domain.JournalLineInput, len(pb.GetLines()))
	for i, l := range pb.GetLines() {
		dir, valid := mapProtoDirection(l.GetDirection())
		if !valid {
			return domain.ErrInvalidJournalEntry
		}
		lines[i] = domain.JournalLineInput{
			AccountID:   strings.TrimSpace(l.GetAccountId()),
			Direction:   dir,
			AmountMinor: l.GetAmountMinor(),
			Currency:    strings.TrimSpace(l.GetCurrency()),
		}
	}
	cmd := domain.PostJournalEntry{
		EntryID:          strings.TrimSpace(pb.GetEntryId()),
		SourceTransferID: strings.TrimSpace(pb.GetSourceTransferId()),
		IdempotencyKey:   strings.TrimSpace(pb.GetIdempotencyKey()),
		Currency:         strings.TrimSpace(pb.GetCurrency()),
		Description:      strings.TrimSpace(pb.GetDescription()),
		PostedBy:         strings.TrimSpace(pb.GetPostedBy()),
		PostedAt:         postedAt,
		Lines:            lines,
	}

	canonicalEntryID, err := h.post(ctx, cmd)
	if err == nil && canonicalEntryID != "" {
		pb.EntryId = canonicalEntryID
	}
	return err
}

// PostDomainJournalEntryHandler handles internal policy-only domain.PostJournalEntry commands
// (e.g., ReversalPostingPolicy setting entry_type="reversal" and reverses_entry_id).
type PostDomainJournalEntryHandler struct {
	inner *PostJournalEntryHandler
}

// NewPostDomainJournalEntryHandler constructs a PostDomainJournalEntryHandler.
func NewPostDomainJournalEntryHandler(rt *LedgerRuntime) *PostDomainJournalEntryHandler {
	return &PostDomainJournalEntryHandler{inner: NewPostJournalEntryHandler(rt)}
}

// Handle executes domain.PostJournalEntry using the exact same transactional invariants.
func (h *PostDomainJournalEntryHandler) Handle(ctx context.Context, cmd domain.PostJournalEntry) error {
	_, err := h.inner.post(ctx, cmd)
	return err
}

func (h *PostJournalEntryHandler) post(ctx context.Context, cmd domain.PostJournalEntry) (string, error) {
	var canonicalEntryID string
	err := cqrspostgres.InTx(ctx, h.rt.RWDB, func(txCtx context.Context, tx pgx.Tx) error {
		// Rule 7: if idempotency_key already exists (even under a different caller entry_id),
		// compare equivalence against the canonical entry stream.
		if cmd.IdempotencyKey != "" {
			var existingEntryID string
			qErr := tx.QueryRow(txCtx, `
				SELECT entry_id
				FROM ledger.journal_entries
				WHERE idempotency_key = $1
			`, cmd.IdempotencyKey).Scan(&existingEntryID)
			if qErr == nil && existingEntryID != cmd.EntryID {
				res, loadErr := h.rt.EntrySnapRepo.Load(txCtx, tx, existingEntryID)
				if loadErr != nil {
					return loadErr
				}
				cmpCmd := cmd
				cmpCmd.EntryID = existingEntryID
				emitted, decideErr := domain.DecidePostJournalEntry(res.State, cmpCmd)
				if decideErr != nil {
					return domain.ErrJournalEntryConflict
				}
				if len(emitted) == 0 {
					canonicalEntryID = existingEntryID
					return nil
				}
				return domain.ErrJournalEntryConflict
			}
			if qErr != nil && !errors.Is(qErr, pgx.ErrNoRows) {
				return qErr
			}
		}

		res, loadErr := h.rt.EntrySnapRepo.Load(txCtx, tx, cmd.EntryID)
		if loadErr != nil {
			return loadErr
		}
		emitted, decideErr := domain.DecidePostJournalEntry(res.State, cmd)
		if decideErr != nil || len(emitted) == 0 {
			return decideErr
		}

		// Rule 6: atomically validate existence, open status, and currency against ledger.account_balances
		// in sorted account_id order to prevent deadlocks.
		uniqueAccts := make([]string, 0, len(cmd.Lines))
		for _, l := range cmd.Lines {
			if !slices.Contains(uniqueAccts, l.AccountID) {
				uniqueAccts = append(uniqueAccts, l.AccountID)
			}
		}
		slices.Sort(uniqueAccts)

		for _, acctID := range uniqueAccts {
			var status, acctCurrency string
			qErr := tx.QueryRow(txCtx, `
				SELECT status, currency
				FROM ledger.account_balances
				WHERE account_id = $1
				FOR UPDATE
			`, acctID).Scan(&status, &acctCurrency)
			if errors.Is(qErr, pgx.ErrNoRows) {
				return domain.ErrAccountNotFoundOrClosed
			}
			if qErr != nil {
				return qErr
			}
			if status != domain.AccountStatusOpen {
				return domain.ErrAccountNotFoundOrClosed
			}
			if strings.TrimSpace(acctCurrency) != cmd.Currency {
				return domain.ErrCurrencyMismatch
			}
		}

		if appendErr := h.rt.EntryRepo.AppendTx(txCtx, tx, cmd.EntryID, res.StreamVersion, emitted); appendErr != nil {
			return appendErr
		}

		shouldSnap, snapErr := res.ShouldSnapshot(h.rt.EntrySnapPolicy, int64(len(emitted)))
		if snapErr != nil {
			return snapErr
		}
		if shouldSnap {
			updated := res.State
			for _, ev := range emitted {
				updated = domain.EvolveJournalEntry(updated, ev)
			}
			// BestEffortSnapshotSave: false — errors roll back the transaction atomically.
			return h.rt.EntrySnapRepo.Save(txCtx, tx, cmd.EntryID, res.StreamVersion+int64(len(emitted)), updated)
		}
		return nil
	})
	if pgerr.IsUniqueViolation(err) {
		return "", domain.ErrJournalEntryConflict
	}
	return canonicalEntryID, err
}

func mapProtoDirection(d cmdsv1.LineDirection) (string, bool) {
	switch d {
	case cmdsv1.LineDirection_LINE_DIRECTION_DEBIT:
		return domain.DirectionDebit, true
	case cmdsv1.LineDirection_LINE_DIRECTION_CREDIT:
		return domain.DirectionCredit, true
	default:
		return "", false
	}
}
