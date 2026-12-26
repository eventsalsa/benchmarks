package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

// DeterministicID derives a repeatable UUID-shaped identifier for idempotent
// policy-triggered commands (audit entries and late fees).
func DeterministicID(prefix, key string) string {
	sum := sha256.Sum256([]byte(prefix + ":" + key))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}

// LoanCheckoutPolicy reacts to LoanOpened by marking the copy borrowed.
func LoanCheckoutPolicy(ev eventsv1.LoanOpened) []any {
	return []any{
		MarkCopyBorrowed{
			CopyID:     ev.CopyID,
			LoanID:     ev.LoanID,
			BorrowedAt: ev.BorrowedAt,
		},
	}
}

const (
	LateFeeSuspensionThreshold       = int64(2)
	SuspensionReasonRepeatedLateFees = "repeated late fees"
)

// PatronStandingPolicy reacts to LateFeeAssessed by suspending the patron once
// they reach the repeated late fee threshold (>= 2 assessed late fees since
// registration or the last suspension lift).
func PatronStandingPolicy(ev eventsv1.LateFeeAssessed, lateFeeCount int64) []any {
	if lateFeeCount < LateFeeSuspensionThreshold {
		return nil
	}
	return []any{
		SuspendPatron{
			PatronID:     ev.PatronID,
			Reason:       SuspensionReasonRepeatedLateFees,
			LateFeeCount: lateFeeCount,
			SuspendedAt:  ev.AssessedAt,
		},
	}
}

// LoanReturnPolicy reacts to LoanReturned:
//   - Always dispatches RecordAuditEntry
//   - When condition == "intact": dispatches RestockCopy
//   - When condition == "damaged": dispatches QuarantineCopy
//   - When overdue_days > 0: dispatches AssessLateFee
//
// A copy that is both damaged and overdue produces RecordAuditEntry,
// QuarantineCopy, and AssessLateFee.
func LoanReturnPolicy(ev eventsv1.LoanReturned) []any {
	cmds := []any{
		RecordAuditEntry{
			AuditID:     DeterministicID("audit", ev.LoanID),
			LoanID:      ev.LoanID,
			CopyID:      ev.CopyID,
			PatronID:    ev.PatronID,
			Condition:   ev.Condition,
			OverdueDays: ev.OverdueDays,
			RecordedAt:  ev.ReturnedAt,
		},
	}
	switch ev.Condition {
	case ConditionIntact:
		cmds = append(cmds, RestockCopy{
			CopyID:      ev.CopyID,
			LoanID:      ev.LoanID,
			RestockedAt: ev.ReturnedAt,
		})
	case ConditionDamaged:
		cmds = append(cmds, QuarantineCopy{
			CopyID:        ev.CopyID,
			LoanID:        ev.LoanID,
			Reason:        DefaultDamageReason,
			QuarantinedAt: ev.ReturnedAt,
		})
	}
	if ev.OverdueDays > 0 {
		cmds = append(cmds, AssessLateFee{
			LateFeeID:   DeterministicID("late_fee", ev.LoanID),
			LoanID:      ev.LoanID,
			PatronID:    ev.PatronID,
			OverdueDays: ev.OverdueDays,
			AmountCents: CalculateLateFeeCents(ev.OverdueDays),
			AssessedAt:  ev.ReturnedAt,
		})
	}
	return cmds
}
