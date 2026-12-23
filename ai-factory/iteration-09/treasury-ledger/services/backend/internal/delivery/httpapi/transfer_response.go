package httpapi

import (
	"errors"
	"uuid"

	transfersqueries "example.com/treasury-ledger/internal/component/transfers/public/queries/v1"
	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

func toOgenTransferSummary(summary transfersqueries.TransferSummary) (ogen.TransferSummary, error) {
	transferID, err := uuid.Parse(summary.TransferID)
	if err != nil {
		return ogen.TransferSummary{}, err
	}
	customerID, err := uuid.Parse(summary.CustomerID)
	if err != nil {
		return ogen.TransferSummary{}, err
	}
	status, ok := transferStatus(summary.Status)
	if !ok {
		return ogen.TransferSummary{}, errors.New("unsupported transfer status")
	}
	out := ogen.TransferSummary{
		TransferID:              transferID,
		CustomerID:              customerID,
		Status:                  status,
		AmountMinor:             summary.AmountMinor,
		Currency:                summary.Currency,
		SourceAccountLast4:      summary.SourceAccountLast4,
		DestinationAccountLast4: summary.DestinationAccountLast4,
		CreatedAt:               summary.CreatedAt,
		UpdatedAt:               ogen.OptDateTime{Value: summary.UpdatedAt, Set: true},
	}
	if summary.ProviderReference != nil {
		out.ProviderReference = ogen.OptNilString{Value: *summary.ProviderReference, Set: true}
	} else {
		out.ProviderReference.SetToNull()
	}
	if summary.FailureCode != nil {
		out.FailureCode = ogen.OptNilString{Value: *summary.FailureCode, Set: true}
	} else {
		out.FailureCode.SetToNull()
	}
	if summary.SettledAt != nil {
		out.SettledAt = ogen.OptNilDateTime{Value: *summary.SettledAt, Set: true}
	} else {
		out.SettledAt.SetToNull()
	}
	if summary.FailedAt != nil {
		out.FailedAt = ogen.OptNilDateTime{Value: *summary.FailedAt, Set: true}
	} else {
		out.FailedAt.SetToNull()
	}
	return out, nil
}

func transferStatus(status string) (ogen.TransferSummaryStatus, bool) {
	switch status {
	case "pending":
		return ogen.TransferSummaryStatusPending, true
	case "processing":
		return ogen.TransferSummaryStatusProcessing, true
	case "settled":
		return ogen.TransferSummaryStatusSettled, true
	case "failed":
		return ogen.TransferSummaryStatusFailed, true
	default:
		return "", false
	}
}
