package domain

import "time"

const (
	DefaultLoanDuration = 14 * 24 * time.Hour
	LateFeeCentsPerDay  = int64(50)
	ConditionIntact     = "intact"
	ConditionDamaged    = "damaged"
	DefaultDamageReason = "damaged on return"
	dayDuration         = 24 * time.Hour
)

// CalculateOverdueDays computes whole overdue 24-hour periods rounded up (ceiling):
// returnedAt <= dueAt -> 0; strictly past dueAt -> ceil((returnedAt - dueAt) / 24h).
func CalculateOverdueDays(dueAt, returnedAt time.Time) int64 {
	if !returnedAt.After(dueAt) {
		return 0
	}
	diff := returnedAt.Sub(dueAt)
	days := int64(diff / dayDuration)
	if diff%dayDuration != 0 {
		days++
	}
	return days
}

// CalculateLateFeeCents returns overdue_days * 50 cents.
func CalculateLateFeeCents(overdueDays int64) int64 {
	if overdueDays <= 0 {
		return 0
	}
	return overdueDays * LateFeeCentsPerDay
}

// IsValidCondition returns true only for "intact" or "damaged".
func IsValidCondition(condition string) bool {
	return condition == ConditionIntact || condition == ConditionDamaged
}

// containsNul reports whether any string contains an embedded NUL byte.
func containsNul(values ...string) bool {
	for _, s := range values {
		for i := 0; i < len(s); i++ {
			if s[i] == 0 {
				return true
			}
		}
	}
	return false
}
