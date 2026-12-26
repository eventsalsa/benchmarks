package public

import "time"

const (
	TopicCopyAdded       = "catalog.integration.copy_added.v1"
	TopicCopyRestocked   = "catalog.integration.copy_restocked.v1"
	TopicCopyQuarantined = "catalog.integration.copy_quarantined.v1"
	TopicCopyRetired     = "catalog.integration.copy_retired.v1"
)

type RegisterBook struct {
	BookID string
	ISBN   string
	Title  string
	Author string
}

type AddCopy struct {
	CopyID  string
	BookID  string
	Barcode string
}

type MarkCopyCheckedOut struct {
	CopyID string
	LoanID string
}

type RestockCopy struct {
	CopyID string
	LoanID string
}

type QuarantineCopy struct {
	CopyID string
	LoanID string
	Reason string
}

type ReleaseCopyFromQuarantine struct {
	CopyID string
}

type RetireCopy struct {
	CopyID string
	Reason string
}

type ListCatalog struct{}

type GetCopy struct {
	CopyID string
}

type CopyView struct {
	CopyID    string    `json:"copy_id"`
	BookID    string    `json:"book_id"`
	ISBN      string    `json:"isbn"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	Barcode   string    `json:"barcode"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
	AddedAt   time.Time `json:"added_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CopyStatusContract struct {
	CopyID     string    `json:"copy_id"`
	Status     string    `json:"status"`
	OccurredAt time.Time `json:"occurred_at"`
}
