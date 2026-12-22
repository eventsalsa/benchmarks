package commands

// RegisterCopy is the public command contract for registering a library copy.
type RegisterCopy struct {
	CopyID            string
	ISBN              string
	Title             string
	DailyLateFeeCents int64
	MaxLoanDays       int64
}
