package v1

// GetCopy fetches a single cataloged copy read model.
type GetCopy struct {
	CopyID string
}

// ListCopies fetches all cataloged copy read models ordered by copy_id.
type ListCopies struct{}

// CopyView is the presentation view of lending.catalog_copies.
type CopyView struct {
	CopyID              string `json:"copy_id"`
	ISBN                string `json:"isbn"`
	Title               string `json:"title"`
	Status              string `json:"status"`
	ActiveLoanID        string `json:"active_loan_id,omitempty"`
	BorrowerID          string `json:"borrower_id,omitempty"`
	LastReturnCondition string `json:"last_return_condition,omitempty"`
	QuarantineReason    string `json:"quarantine_reason,omitempty"`
	CatalogedBy         string `json:"cataloged_by"`
	Version             int64  `json:"version"`
	UpdatedAt           string `json:"updated_at"`
}
