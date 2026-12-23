package v1

import "time"

// ReturnLoan is the public v1 command contract for returning an active loan.
type ReturnLoan struct {
	LoanID     string
	Condition  string
	ReturnedAt time.Time
}
