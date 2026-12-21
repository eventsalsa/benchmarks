package domain

const (
	lateFeeCentsPerDay int64 = 50
	lateFeeCapCents    int64 = 2500
)

// LateReturnRecordedNotice is the translated inbound integration contract
// payload evaluated by the pure late-fee policy.
type LateReturnRecordedNotice struct {
	CopyID     string
	LoanID     string
	PatronID   string
	LateDays   int64
	ReturnedAt string
}

// EvaluateLateFeePolicy computes the late fee for a returned loan and decides
// whether an AssessLateFee command should be dispatched.
func EvaluateLateFeePolicy(notice LateReturnRecordedNotice, assessedAt string) []AssessLateFee {
	if notice.LateDays <= 0 {
		return nil
	}
	fee := lateFeeCapCents
	if notice.LateDays <= lateFeeCapCents/lateFeeCentsPerDay {
		fee = notice.LateDays * lateFeeCentsPerDay
	}
	return []AssessLateFee{
		{
			PatronID:   notice.PatronID,
			LoanID:     notice.LoanID,
			CopyID:     notice.CopyID,
			LateDays:   notice.LateDays,
			FeeCents:   fee,
			AssessedAt: assessedAt,
		},
	}
}
