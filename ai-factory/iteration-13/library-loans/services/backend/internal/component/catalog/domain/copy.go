package domain

import (
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

// Copy status values.
const (
	CopyStatusAvailable   = "available"
	CopyStatusCheckedOut  = "checked_out"
	CopyStatusQuarantined = "quarantined"
	CopyStatusRetired     = "retired"
)

// Loan fence states tracked in catalog.processed_loans.
const (
	LoanFenceCheckedOut = "checked_out"
	LoanFenceReturned   = "returned"
)

// DefaultDamageReason is used when a damaged return omits notes.
const DefaultDamageReason = "returned damaged"

// Copy holds physical copy inventory state.
type Copy struct {
	CopyID           string
	BookID           string
	Barcode          string
	Status           string
	StatusReason     string
	ActiveLoanID     string
	LastCheckedOutAt time.Time
	LastLoanID       string
	AddedAt          time.Time
	UpdatedAt        time.Time
	Exists           bool
}

// AddCopy command intent.
type AddCopy struct {
	CopyID  string
	BookID  string
	Barcode string
	AddedAt time.Time
}

// MarkCopyCheckedOut internal policy command intent.
type MarkCopyCheckedOut struct {
	CopyID         string
	LoanID         string
	CheckedAt      time.Time
	PriorLoanState string
}

// RestockCopy internal policy command intent.
type RestockCopy struct {
	CopyID         string
	LoanID         string
	RestockedAt    time.Time
	PriorLoanState string
}

// QuarantineCopy internal policy command intent.
type QuarantineCopy struct {
	CopyID         string
	LoanID         string
	Reason         string
	QuarantinedAt  time.Time
	PriorLoanState string
}

// ReleaseQuarantine command intent.
type ReleaseQuarantine struct {
	CopyID     string
	ReleasedAt time.Time
}

// RetireCopy command intent.
type RetireCopy struct {
	CopyID    string
	Reason    string
	RetiredAt time.Time
}

// InitialCopy returns an empty initial Copy aggregate state.
func InitialCopy(id string) Copy {
	return Copy{CopyID: id}
}

// EvolveCopy applies a domain event to Copy state.
func EvolveCopy(s Copy, ev any) Copy {
	switch e := ev.(type) {
	case events.CopyAdded:
		s.CopyID = e.CopyID
		s.BookID = e.BookID
		s.Barcode = e.Barcode
		s.Status = CopyStatusAvailable
		s.StatusReason = ""
		s.ActiveLoanID = ""
		s.AddedAt = e.AddedAt
		s.UpdatedAt = e.AddedAt
		s.Exists = true
	case events.CopyCheckedOut:
		s.Status = CopyStatusCheckedOut
		s.StatusReason = ""
		s.ActiveLoanID = e.LoanID
		s.LastCheckedOutAt = e.CheckedAt
		s.LastLoanID = e.LoanID
		s.UpdatedAt = e.CheckedAt
	case events.CopyRestocked:
		s.Status = CopyStatusAvailable
		s.StatusReason = ""
		s.ActiveLoanID = ""
		s.UpdatedAt = e.RestockedAt
	case events.CopyQuarantined:
		s.Status = CopyStatusQuarantined
		s.StatusReason = e.Reason
		s.ActiveLoanID = ""
		s.UpdatedAt = e.QuarantinedAt
	case events.CopyQuarantineReleased:
		s.Status = CopyStatusAvailable
		s.StatusReason = ""
		s.ActiveLoanID = ""
		s.UpdatedAt = e.ReleasedAt
	case events.CopyRetired:
		s.Status = CopyStatusRetired
		s.StatusReason = e.Reason
		s.ActiveLoanID = ""
		s.UpdatedAt = e.RetiredAt
	}
	return s
}

// EventName returns the canonical domain event name matching catalog.choreo.
func EventName(ev any) string {
	switch ev.(type) {
	case events.BookAdded:
		return "BookAdded"
	case events.BookUpdated:
		return "BookUpdated"
	case events.CopyAdded:
		return "CopyAdded"
	case events.CopyCheckedOut:
		return "CopyCheckedOut"
	case events.CopyRestocked:
		return "CopyRestocked"
	case events.CopyQuarantined:
		return "CopyQuarantined"
	case events.CopyQuarantineReleased:
		return "CopyQuarantineReleased"
	case events.CopyRetired:
		return "CopyRetired"
	default:
		return ""
	}
}

// DecideAddCopy validates and emits CopyAdded.
func DecideAddCopy(s Copy, cmd AddCopy) ([]any, error) {
	if s.Exists {
		return nil, ErrBarcodeExists
	}
	barcode := strings.TrimSpace(cmd.Barcode)
	if strings.TrimSpace(cmd.CopyID) == "" || strings.TrimSpace(cmd.BookID) == "" || barcode == "" || cmd.AddedAt.IsZero() {
		return nil, ErrInvalidCopyInput
	}
	return []any{events.CopyAdded{
		CopyID:  cmd.CopyID,
		BookID:  cmd.BookID,
		Barcode: barcode,
		AddedAt: cmd.AddedAt.UTC(),
	}}, nil
}

// DecideMarkCopyCheckedOut handles LoanCheckedOut idempotently and safely across out-of-order deliveries.
func DecideMarkCopyCheckedOut(s Copy, cmd MarkCopyCheckedOut) ([]any, error) {
	if !s.Exists {
		return nil, ErrCopyNotFound
	}
	if strings.TrimSpace(cmd.LoanID) == "" || cmd.CheckedAt.IsZero() {
		return nil, ErrInvalidCopyInput
	}
	at := cmd.CheckedAt.UTC()

	// Already returned (out-of-order return arrived first) or duplicate checkout: safe no-op.
	if cmd.PriorLoanState == LoanFenceReturned || cmd.PriorLoanState == LoanFenceCheckedOut {
		return nil, nil
	}
	if s.Status == CopyStatusCheckedOut && s.ActiveLoanID == cmd.LoanID {
		return nil, nil
	}
	// Retired copies stay permanently retired; stale checkout racing with retirement is ignored.
	if s.Status == CopyStatusRetired {
		return nil, nil
	}
	// Producer-clock causal watermark: never compare lending's checked_out_at against
	// catalog's consumer processing timestamp (updated_at). Preserves same-timestamp
	// AddCopy(now) -> MarkCopyCheckedOut(now) because LastCheckedOutAt is zero initially.
	if !s.LastCheckedOutAt.IsZero() &&
		(at.Before(s.LastCheckedOutAt) || (at.Equal(s.LastCheckedOutAt) && s.LastLoanID != "" && cmd.LoanID < s.LastLoanID)) {
		return nil, nil
	}
	// Quarantine or another active loan: keep quarantined if checkout is stale/racing.
	if s.Status == CopyStatusQuarantined {
		if !at.After(s.UpdatedAt) {
			return nil, nil
		}
		return nil, ErrCopyCannotCheckout
	}
	return []any{events.CopyCheckedOut{
		CopyID:    s.CopyID,
		LoanID:    cmd.LoanID,
		CheckedAt: at,
	}}, nil
}

// DecideRestockCopy moves a non-retired copy back to available without clobbering newer loans or quarantines.
func DecideRestockCopy(s Copy, cmd RestockCopy) ([]any, error) {
	if !s.Exists {
		return nil, ErrCopyNotFound
	}
	if s.Status == CopyStatusRetired {
		return nil, ErrCopyRetired
	}
	if cmd.PriorLoanState == LoanFenceReturned {
		return nil, nil
	}
	at := cmd.RestockedAt.UTC()
	trimmedLoan := strings.TrimSpace(cmd.LoanID)
	// Do not release a copy that is currently checked out under a DIFFERENT active loan.
	if s.Status == CopyStatusCheckedOut && trimmedLoan != "" && s.ActiveLoanID != "" && s.ActiveLoanID != trimmedLoan {
		return nil, nil
	}
	// Do not un-quarantine a copy whose quarantine is newer than or equal to this intact return.
	if s.Status == CopyStatusQuarantined && !at.After(s.UpdatedAt) {
		return nil, nil
	}
	if s.Status == CopyStatusAvailable && s.ActiveLoanID == "" {
		return nil, nil
	}
	var loanID *string
	if trimmedLoan != "" {
		loanID = &trimmedLoan
	}
	return []any{events.CopyRestocked{
		CopyID:      s.CopyID,
		LoanID:      loanID,
		RestockedAt: at,
	}}, nil
}

// DecideQuarantineCopy moves a non-retired copy to quarantined.
func DecideQuarantineCopy(s Copy, cmd QuarantineCopy) ([]any, error) {
	if !s.Exists {
		return nil, ErrCopyNotFound
	}
	if s.Status == CopyStatusRetired {
		return nil, ErrCopyRetired
	}
	if cmd.PriorLoanState == LoanFenceReturned {
		return nil, nil
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = DefaultDamageReason
	}
	if s.Status == CopyStatusQuarantined && s.StatusReason == reason {
		return nil, nil
	}
	trimmedLoan := strings.TrimSpace(cmd.LoanID)
	var loanID *string
	if trimmedLoan != "" {
		loanID = &trimmedLoan
	}
	return []any{events.CopyQuarantined{
		CopyID:        s.CopyID,
		LoanID:        loanID,
		Reason:        reason,
		QuarantinedAt: cmd.QuarantinedAt.UTC(),
	}}, nil
}

// DecideReleaseQuarantine moves a quarantined copy back to available.
func DecideReleaseQuarantine(s Copy, cmd ReleaseQuarantine) ([]any, error) {
	if !s.Exists {
		return nil, ErrCopyNotFound
	}
	if s.Status != CopyStatusQuarantined {
		return nil, ErrCopyNotQuarantined
	}
	if cmd.ReleasedAt.IsZero() {
		return nil, ErrInvalidCopyInput
	}
	return []any{events.CopyQuarantineReleased{
		CopyID:     s.CopyID,
		ReleasedAt: cmd.ReleasedAt.UTC(),
	}}, nil
}

// DecideRetireCopy permanently retires a non-retired copy.
func DecideRetireCopy(s Copy, cmd RetireCopy) ([]any, error) {
	if !s.Exists {
		return nil, ErrCopyNotFound
	}
	if s.Status == CopyStatusRetired {
		return nil, ErrCopyAlreadyRetired
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" || cmd.RetiredAt.IsZero() {
		return nil, ErrInvalidCopyInput
	}
	return []any{events.CopyRetired{
		CopyID:    s.CopyID,
		Reason:    reason,
		RetiredAt: cmd.RetiredAt.UTC(),
	}}, nil
}
