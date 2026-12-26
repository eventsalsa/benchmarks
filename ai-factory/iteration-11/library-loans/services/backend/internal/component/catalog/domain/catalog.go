package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

type CopyStatus string

const (
	CopyAvailable   CopyStatus = "available"
	CopyCheckedOut  CopyStatus = "checked_out"
	CopyQuarantined CopyStatus = "quarantined"
	CopyRetired     CopyStatus = "retired"
)

type Event interface {
	EventType() string
}

type Book struct {
	ID           string
	ISBN         string
	Title        string
	Author       string
	Version      int64
	RegisteredAt time.Time
}

func InitialBook(id string) Book { return Book{ID: id} }

func EvolveBook(state Book, ev Event) Book {
	if e, ok := ev.(eventsv1.BookRegistered); ok {
		state.ID = e.BookID
		state.ISBN = e.ISBN
		state.Title = e.Title
		state.Author = e.Author
		state.RegisteredAt = e.RegisteredAt
	}
	return state
}

func RegisterBook(state Book, isbn, title, author string, now time.Time) ([]Event, error) {
	if state.Version > 0 {
		return nil, ErrDuplicateISBN
	}
	isbn = strings.TrimSpace(isbn)
	title = strings.TrimSpace(title)
	author = strings.TrimSpace(author)
	if isbn == "" || title == "" || author == "" {
		return nil, ErrInvalidBook
	}
	return []Event{eventsv1.BookRegistered{
		BookID:       state.ID,
		ISBN:         isbn,
		Title:        title,
		Author:       author,
		RegisteredAt: now.UTC(),
	}}, nil
}

type Copy struct {
	ID        string
	BookID    string
	Barcode   string
	Status    CopyStatus
	Reason    string
	Version   int64
	AddedAt   time.Time
	UpdatedAt time.Time
}

func InitialCopy(id string) Copy { return Copy{ID: id} }

func EvolveCopy(state Copy, ev Event) Copy {
	switch e := ev.(type) {
	case eventsv1.CopyAdded:
		state.ID = e.CopyID
		state.BookID = e.BookID
		state.Barcode = e.Barcode
		state.Status = CopyAvailable
		state.Reason = ""
		state.AddedAt = e.AddedAt
		state.UpdatedAt = e.AddedAt
	case eventsv1.CopyCheckedOut:
		state.Status = CopyCheckedOut
		state.Reason = ""
		state.UpdatedAt = e.CheckedOutAt
	case eventsv1.CopyRestocked:
		state.Status = CopyAvailable
		state.Reason = ""
		state.UpdatedAt = e.RestockedAt
	case eventsv1.CopyQuarantined:
		state.Status = CopyQuarantined
		state.Reason = e.Reason
		state.UpdatedAt = e.QuarantinedAt
	case eventsv1.CopyReleasedFromQuarantine:
		state.Status = CopyAvailable
		state.Reason = ""
		state.UpdatedAt = e.ReleasedAt
	case eventsv1.CopyRetired:
		state.Status = CopyRetired
		state.Reason = e.Reason
		state.UpdatedAt = e.RetiredAt
	}
	state.Version++
	return state
}

func AddCopy(state Copy, bookID, barcode string, now time.Time) ([]Event, error) {
	if state.Version > 0 {
		return nil, ErrDuplicateBarcode
	}
	bc := strings.TrimSpace(barcode)
	if bc == "" {
		return nil, ErrInvalidBarcode
	}
	if strings.TrimSpace(bookID) == "" {
		return nil, ErrBookNotFound
	}
	return []Event{eventsv1.CopyAdded{
		CopyID:  state.ID,
		BookID:  bookID,
		Barcode: bc,
		AddedAt: now.UTC(),
	}}, nil
}

func MarkCheckedOut(state Copy, loanID string, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyCheckedOut {
		// Idempotent replay of the same checkout event.
		return nil, nil
	}
	if state.Status != CopyAvailable {
		return nil, ErrCopyNotAvailable
	}
	return []Event{eventsv1.CopyCheckedOut{
		CopyID:       state.ID,
		LoanID:       loanID,
		CheckedOutAt: now.UTC(),
	}}, nil
}

func Restock(state Copy, loanID string, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyRetired {
		return nil, ErrCopyRetired
	}
	return []Event{eventsv1.CopyRestocked{
		CopyID:      state.ID,
		LoanID:      loanID,
		RestockedAt: now.UTC(),
	}}, nil
}

func Quarantine(state Copy, loanID, reason string, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyRetired {
		return nil, ErrCopyRetired
	}
	r := strings.TrimSpace(reason)
	if r == "" {
		r = "returned_damaged"
	}
	return []Event{eventsv1.CopyQuarantined{
		CopyID:        state.ID,
		LoanID:        loanID,
		Reason:        r,
		QuarantinedAt: now.UTC(),
	}}, nil
}

func ReleaseFromQuarantine(state Copy, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status != CopyQuarantined {
		return nil, ErrCopyNotQuarantined
	}
	return []Event{eventsv1.CopyReleasedFromQuarantine{
		CopyID:     state.ID,
		ReleasedAt: now.UTC(),
	}}, nil
}

func Retire(state Copy, reason string, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyCheckedOut {
		return nil, ErrCopyCheckedOut
	}
	if state.Status == CopyRetired {
		return nil, ErrCopyRetired
	}
	r := strings.TrimSpace(reason)
	if r == "" {
		r = "retired"
	}
	return []Event{eventsv1.CopyRetired{
		CopyID:    state.ID,
		Reason:    r,
		RetiredAt: now.UTC(),
	}}, nil
}
