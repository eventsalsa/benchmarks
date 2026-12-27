package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/openapi"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// PostJournalEntry dispatches *cmdsv1.PostJournalEntry onto command.Bus.
func (h *Handler) PostJournalEntry(ctx context.Context, req *openapi.PostJournalEntryRequest) (openapi.PostJournalEntryRes, error) {
	entryID := shared.DeterministicEntryIDForKey(req.IdempotencyKey)
	if req.EntryID.IsSet() {
		entryID = req.EntryID.Value.String()
	}
	srcTransferID := ""
	if req.SourceTransferID.IsSet() {
		srcTransferID = req.SourceTransferID.Value.String()
	}
	lines := make([]*cmdsv1.JournalLineInput, len(req.Lines))
	for i, l := range req.Lines {
		dir := cmdsv1.LineDirection_LINE_DIRECTION_UNSPECIFIED
		switch l.Direction {
		case openapi.LineDirectionDebit:
			dir = cmdsv1.LineDirection_LINE_DIRECTION_DEBIT
		case openapi.LineDirectionCredit:
			dir = cmdsv1.LineDirection_LINE_DIRECTION_CREDIT
		}
		lines[i] = &cmdsv1.JournalLineInput{
			AccountId:   l.AccountID.String(),
			Direction:   dir,
			AmountMinor: l.AmountMinor,
			Currency:    l.Currency,
		}
	}

	cmd := &cmdsv1.PostJournalEntry{
		EntryId:          entryID,
		SourceTransferId: srcTransferID,
		IdempotencyKey:   req.IdempotencyKey,
		Currency:         req.Currency,
		Description:      req.Description.Or(""),
		PostedBy:         actorSubject(ctx),
		PostedAt:         timestamppb.New(time.Now().UTC()),
		Lines:            lines,
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.PostJournalEntryBadRequest{Code: "invalid_request", Message: "invalid journal entry"}, nil
		case errors.Is(err, public.ErrConflict):
			return &openapi.PostJournalEntryConflict{Code: "conflict", Message: "journal entry conflict"}, nil
		default:
			h.logger.Error("postJournalEntry failed", "error", err)
			return &openapi.PostJournalEntryInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	parsedID, _ := uuid.Parse(cmd.GetEntryId())
	return &openapi.JournalEntryAcceptedResponse{EntryID: parsedID, Status: "posted"}, nil
}

// ListLedgerEntries queries *queriesv1.ListJournalEntries via query.Execute.
func (h *Handler) ListLedgerEntries(ctx context.Context, params openapi.ListLedgerEntriesParams) (openapi.ListLedgerEntriesRes, error) {
	acctID := ""
	if params.AccountID.IsSet() {
		acctID = params.AccountID.Value.String()
	}
	srcTransferID := ""
	if params.SourceTransferID.IsSet() {
		srcTransferID = params.SourceTransferID.Value.String()
	}
	entryType := ""
	if params.EntryType.IsSet() {
		entryType = string(params.EntryType.Value)
	}
	limit, ok := safeInt32(params.Limit.Or(20))
	if !ok {
		return &openapi.ListLedgerEntriesBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
	}
	offset, ok := safeInt32(params.Offset.Or(0))
	if !ok {
		return &openapi.ListLedgerEntriesBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
	}
	q := &queriesv1.ListJournalEntries{
		AccountId:        acctID,
		SourceTransferId: srcTransferID,
		Currency:         params.Currency.Or(""),
		EntryType:        entryType,
		Limit:            limit,
		Offset:           offset,
	}
	if params.From.IsSet() {
		q.From = timestamppb.New(params.From.Value.UTC())
	}
	if params.To.IsSet() {
		q.To = timestamppb.New(params.To.Value.UTC())
	}
	resp, err := query.Execute[*queriesv1.ListJournalEntriesResponse](ctx, h.queryBus, q)
	if err != nil {
		if errors.Is(err, public.ErrInvalidRequest) {
			return &openapi.ListLedgerEntriesBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		}
		h.logger.Error("listLedgerEntries failed", "error", err)
		return &openapi.ListLedgerEntriesInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
	}
	items := make([]openapi.JournalEntrySummary, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		items = append(items, toOASJournalEntrySummary(it))
	}
	return &openapi.ListJournalEntriesResponse{Items: items, Total: resp.GetTotal()}, nil
}

// GetLedgerEntry queries *queriesv1.GetJournalEntry via query.Execute.
func (h *Handler) GetLedgerEntry(ctx context.Context, params openapi.GetLedgerEntryParams) (openapi.GetLedgerEntryRes, error) {
	resp, err := query.Execute[*queriesv1.JournalEntrySummary](ctx, h.queryBus, &queriesv1.GetJournalEntry{
		EntryId: params.EntryId.String(),
	})
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.GetLedgerEntryBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.GetLedgerEntryNotFound{Code: "not_found", Message: "journal entry not found"}, nil
		default:
			h.logger.Error("getLedgerEntry failed", "error", err)
			return &openapi.GetLedgerEntryInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	out := toOASJournalEntrySummary(resp)
	return &out, nil
}

func toOASJournalEntrySummary(it *queriesv1.JournalEntrySummary) openapi.JournalEntrySummary {
	id, _ := uuid.Parse(it.GetEntryId())
	lines := make([]openapi.JournalLine, 0, len(it.GetLines()))
	for _, l := range it.GetLines() {
		acctID, _ := uuid.Parse(l.GetAccountId())
		lines = append(lines, openapi.JournalLine{
			AccountID:   acctID,
			Direction:   l.GetDirection(),
			AmountMinor: l.GetAmountMinor(),
			Currency:    l.GetCurrency(),
		})
	}
	out := openapi.JournalEntrySummary{
		EntryID:        id,
		IdempotencyKey: it.GetIdempotencyKey(),
		Currency:       it.GetCurrency(),
		TotalMinor:     it.GetTotalMinor(),
		Description:    it.GetDescription(),
		PostedBy:       it.GetPostedBy(),
		PostedAt:       it.GetPostedAt().AsTime().UTC(),
		Lines:          lines,
	}
	if it.GetSourceTransferId() != "" {
		out.SourceTransferID = openapi.NewOptString(it.GetSourceTransferId())
	}
	if it.GetEntryType() != "" {
		out.EntryType = openapi.NewOptEntryType(openapi.EntryType(it.GetEntryType()))
	}
	if it.GetReversesEntryId() != "" {
		out.ReversesEntryID = openapi.NewOptString(it.GetReversesEntryId())
	}
	return out
}
