package v1

import "time"

type BookRegistered struct {
	BookID       string    `json:"book_id"`
	ISBN         string    `json:"isbn"`
	Title        string    `json:"title"`
	Author       string    `json:"author"`
	RegisteredAt time.Time `json:"registered_at"`
}

func (BookRegistered) EventType() string { return "BookRegistered" }

type CopyAdded struct {
	CopyID  string    `json:"copy_id"`
	BookID  string    `json:"book_id"`
	Barcode string    `json:"barcode"`
	AddedAt time.Time `json:"added_at"`
}

func (CopyAdded) EventType() string { return "CopyAdded" }

type CopyCheckedOut struct {
	CopyID       string    `json:"copy_id"`
	LoanID       string    `json:"loan_id"`
	CheckedOutAt time.Time `json:"checked_out_at"`
}

func (CopyCheckedOut) EventType() string { return "CopyCheckedOut" }

type CopyRestocked struct {
	CopyID      string    `json:"copy_id"`
	LoanID      string    `json:"loan_id"`
	RestockedAt time.Time `json:"restocked_at"`
}

func (CopyRestocked) EventType() string { return "CopyRestocked" }

type CopyQuarantined struct {
	CopyID        string    `json:"copy_id"`
	LoanID        string    `json:"loan_id"`
	Reason        string    `json:"reason"`
	QuarantinedAt time.Time `json:"quarantined_at"`
}

func (CopyQuarantined) EventType() string { return "CopyQuarantined" }

type CopyReleasedFromQuarantine struct {
	CopyID     string    `json:"copy_id"`
	ReleasedAt time.Time `json:"released_at"`
}

func (CopyReleasedFromQuarantine) EventType() string { return "CopyReleasedFromQuarantine" }

type CopyRetired struct {
	CopyID    string    `json:"copy_id"`
	Reason    string    `json:"reason"`
	RetiredAt time.Time `json:"retired_at"`
}

func (CopyRetired) EventType() string { return "CopyRetired" }
