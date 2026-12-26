package cqrs

import (
	"context"
	"errors"
	"fmt"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
	qv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
)

type TransferQueryHandlers struct {
	pool       *pgxpool.Pool
	env        *envelope.Envelope
	keyStore   *encpostgres.Store
	bidxHasher *hash.HMACHasher
}

func NewTransferQueryHandlers(
	pool *pgxpool.Pool,
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
	bidxHasher *hash.HMACHasher,
) *TransferQueryHandlers {
	return &TransferQueryHandlers{
		pool:       pool,
		env:        env,
		keyStore:   keyStore,
		bidxHasher: bidxHasher,
	}
}

type qryFunc[Q any, R any] func(ctx context.Context, q Q) (R, error)

func (f qryFunc[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f(ctx, q) }

func RegisterQueryHandlers(bus *query.Bus, h *TransferQueryHandlers) error {
	if err := query.Register(bus, qryFunc[qv1.GetTransfer, qv1.TransferSummary](h.handleGetTransfer)); err != nil {
		return err
	}
	if err := query.Register(bus, qryFunc[qv1.ListTransfers, []qv1.TransferSummary](h.handleListTransfers)); err != nil {
		return err
	}
	return query.Register(bus, qryFunc[qv1.GetTransferAuditLog, []qv1.AuditLogEntry](h.handleGetTransferAuditLog))
}

func (h *TransferQueryHandlers) handleGetTransfer(ctx context.Context, q qv1.GetTransfer) (qv1.TransferSummary, error) {
	var out qv1.TransferSummary
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		var nameEnc, acctEnc, routeEnc []byte
		err := tx.QueryRow(ctx, `
			SELECT transfer_id, customer_id, source_account_id, destination_account_id,
			       amount_minor, currency, status, provider_reference, failure_reason, cancel_reason,
			       beneficiary_name_enc, beneficiary_account_number_enc, beneficiary_routing_number_enc,
			       banking_details_erased, settlement_notified,
			       initiated_at, submitted_at, settled_at, failed_at, cancelled_at, erased_at, updated_at
			FROM transfers.transfer_summaries
			WHERE transfer_id = $1
		`, strings.TrimSpace(q.TransferID)).Scan(
			&out.TransferID, &out.CustomerID, &out.SourceAccountID, &out.DestinationAccountID,
			&out.AmountMinor, &out.Currency, &out.Status, &out.ProviderReference, &out.FailureReason, &out.CancelReason,
			&nameEnc, &acctEnc, &routeEnc,
			&out.BankingDetailsErased, &out.SettlementNotified,
			&out.InitiatedAt, &out.SubmittedAt, &out.SettledAt, &out.FailedAt, &out.CancelledAt, &out.ErasedAt, &out.UpdatedAt,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrTransferNotFound
			}
			return err
		}
		if !out.BankingDetailsErased {
			if err := h.decryptSummaryFields(ctx, tx, &out, nameEnc, acctEnc, routeEnc); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (h *TransferQueryHandlers) handleListTransfers(ctx context.Context, q qv1.ListTransfers) ([]qv1.TransferSummary, error) {
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var args []any
	conds := []string{"1=1"}
	if acct := strings.TrimSpace(q.AccountNumber); acct != "" {
		canon := transferpersist.CanonicalizeAccountNumber(acct)
		args = append(args, h.bidxHasher.Hash(canon))
		conds = append(conds, fmt.Sprintf("account_number_bidx = $%d", len(args)))
	}
	if cid := strings.TrimSpace(q.CustomerID); cid != "" {
		args = append(args, cid)
		conds = append(conds, fmt.Sprintf("customer_id = $%d", len(args)))
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		args = append(args, st)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	args = append(args, limit)
	sqlQuery := fmt.Sprintf(`
		SELECT transfer_id, customer_id, source_account_id, destination_account_id,
		       amount_minor, currency, status, provider_reference, failure_reason, cancel_reason,
		       beneficiary_name_enc, beneficiary_account_number_enc, beneficiary_routing_number_enc,
		       banking_details_erased, settlement_notified,
		       initiated_at, submitted_at, settled_at, failed_at, cancelled_at, erased_at, updated_at
		FROM transfers.transfer_summaries
		WHERE %s
		ORDER BY initiated_at DESC
		LIMIT $%d
	`, strings.Join(conds, " AND "), len(args))

	var results []qv1.TransferSummary
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sqlQuery, args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		type rawRow struct {
			summary  qv1.TransferSummary
			nameEnc  []byte
			acctEnc  []byte
			routeEnc []byte
		}
		var rawRows []rawRow
		for rows.Next() {
			var r rawRow
			if err := rows.Scan(
				&r.summary.TransferID, &r.summary.CustomerID, &r.summary.SourceAccountID, &r.summary.DestinationAccountID,
				&r.summary.AmountMinor, &r.summary.Currency, &r.summary.Status, &r.summary.ProviderReference, &r.summary.FailureReason, &r.summary.CancelReason,
				&r.nameEnc, &r.acctEnc, &r.routeEnc,
				&r.summary.BankingDetailsErased, &r.summary.SettlementNotified,
				&r.summary.InitiatedAt, &r.summary.SubmittedAt, &r.summary.SettledAt, &r.summary.FailedAt, &r.summary.CancelledAt, &r.summary.ErasedAt, &r.summary.UpdatedAt,
			); err != nil {
				return err
			}
			rawRows = append(rawRows, r)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		results = make([]qv1.TransferSummary, 0, len(rawRows))
		for _, r := range rawRows {
			if !r.summary.BankingDetailsErased {
				if err := h.decryptSummaryFields(ctx, tx, &r.summary, r.nameEnc, r.acctEnc, r.routeEnc); err != nil {
					return err
				}
			}
			results = append(results, r.summary)
		}
		return nil
	})
	return results, err
}

func (h *TransferQueryHandlers) handleGetTransferAuditLog(ctx context.Context, q qv1.GetTransferAuditLog) ([]qv1.AuditLogEntry, error) {
	var out []qv1.AuditLogEntry
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, transfer_id, event_type, detail, occurred_at
			FROM transfers.transfer_audit_log
			WHERE transfer_id = $1
			ORDER BY id ASC
		`, strings.TrimSpace(q.TransferID))
		if err != nil {
			return err
		}
		defer rows.Close()
		out = make([]qv1.AuditLogEntry, 0)
		for rows.Next() {
			var e qv1.AuditLogEntry
			if err := rows.Scan(&e.ID, &e.TransferID, &e.EventType, &e.Detail, &e.OccurredAt); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}

func (h *TransferQueryHandlers) decryptSummaryFields(
	ctx context.Context,
	tx pgx.Tx,
	out *qv1.TransferSummary,
	nameEnc, acctEnc, routeEnc []byte,
) error {
	if len(nameEnc) == 0 && len(acctEnc) == 0 && len(routeEnc) == 0 {
		return nil
	}
	key, err := h.keyStore.GetActiveKey(ctx, tx, transferpersist.BankingKeyScope, out.TransferID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			destroyed, derr := h.keyStore.IsDestroyed(ctx, tx, transferpersist.BankingKeyScope, out.TransferID)
			if derr != nil {
				return derr
			}
			if destroyed {
				return nil
			}
		}
		return err
	}
	sess, err := h.env.OpenSession(ctx, key)
	if err != nil {
		return err
	}
	defer sess.Close()

	if len(nameEnc) > 0 {
		pt, err := sess.Decrypt(nameEnc, []byte("summary:"+out.TransferID+":beneficiary_name"))
		if err != nil {
			return err
		}
		out.BeneficiaryName = string(pt)
	}
	if len(acctEnc) > 0 {
		pt, err := sess.Decrypt(acctEnc, []byte("summary:"+out.TransferID+":beneficiary_account_number"))
		if err != nil {
			return err
		}
		out.BeneficiaryAccountNumber = string(pt)
	}
	if len(routeEnc) > 0 {
		pt, err := sess.Decrypt(routeEnc, []byte("summary:"+out.TransferID+":beneficiary_routing_number"))
		if err != nil {
			return err
		}
		out.BeneficiaryRoutingNumber = string(pt)
	}
	return nil
}
