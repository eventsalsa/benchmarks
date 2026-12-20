package cqrs

import (
	"context"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	reimbursementqueries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/public/queries"
)

type ReimbursementSummaryReader func(ctx context.Context, tx pgx.Tx, reimbursementID string) (reimbursementqueries.ReimbursementSummaryV1, error)

type GetReimbursementHandler struct {
	db   cqrspostgres.TxBeginner
	read ReimbursementSummaryReader
}

func NewGetReimbursementHandler(db cqrspostgres.TxBeginner, read ReimbursementSummaryReader) *GetReimbursementHandler {
	return &GetReimbursementHandler{db: db, read: read}
}

func (h *GetReimbursementHandler) Handle(ctx context.Context, q reimbursementqueries.GetReimbursementV1) (reimbursementqueries.ReimbursementSummaryV1, error) {
	var summary reimbursementqueries.ReimbursementSummaryV1
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		var readErr error
		summary, readErr = h.read(txCtx, tx, q.ReimbursementID)
		return readErr
	})
	if err != nil {
		return reimbursementqueries.ReimbursementSummaryV1{}, err
	}
	return summary, nil
}

var _ query.Handler[reimbursementqueries.GetReimbursementV1, reimbursementqueries.ReimbursementSummaryV1] = (*GetReimbursementHandler)(nil)
