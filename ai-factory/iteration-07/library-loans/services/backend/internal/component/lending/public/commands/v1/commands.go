// Package v1 defines versioned lending command contracts.
package v1

// RegisterCopy registers a physical library copy.
type RegisterCopy struct {
	CopyID       string `json:"copy_id"`
	ISBN         string `json:"isbn"`
	Title        string `json:"title"`
	RegisteredAt string `json:"registered_at"`
}

// CheckoutCopy loans an available copy to a patron.
type CheckoutCopy struct {
	CopyID       string `json:"copy_id"`
	LoanID       string `json:"loan_id"`
	PatronID     string `json:"patron_id"`
	LoanDays     int    `json:"loan_days"`
	CheckedOutAt string `json:"checked_out_at"`
}

// ReturnCopy returns a checked-out copy to the library.
type ReturnCopy struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	PatronID   string `json:"patron_id"`
	ReturnedAt string `json:"returned_at"`
}
