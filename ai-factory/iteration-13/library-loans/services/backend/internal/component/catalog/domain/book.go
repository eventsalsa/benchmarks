package domain

import (
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

// MinPublishedYear is the earliest allowed bibliographic publication year.
const MinPublishedYear int64 = 1450

// Book holds bibliographic title state.
type Book struct {
	BookID        string
	ISBN          string
	Title         string
	Author        string
	PublishedYear int64
	AddedAt       time.Time
	UpdatedAt     time.Time
	Exists        bool
}

// AddBook command intent.
type AddBook struct {
	BookID        string
	ISBN          string
	Title         string
	Author        string
	PublishedYear int64
	AddedAt       time.Time
}

// UpdateBook command intent.
type UpdateBook struct {
	BookID        string
	Title         string
	Author        string
	PublishedYear int64
	UpdatedAt     time.Time
}

// InitialBook returns an empty initial Book aggregate state.
func InitialBook(id string) Book {
	return Book{BookID: id}
}

// EvolveBook applies a domain event to Book state.
func EvolveBook(s Book, ev any) Book {
	switch e := ev.(type) {
	case events.BookAdded:
		s.BookID = e.BookID
		s.ISBN = e.ISBN
		s.Title = e.Title
		s.Author = e.Author
		s.PublishedYear = e.PublishedYear
		s.AddedAt = e.AddedAt
		s.UpdatedAt = e.AddedAt
		s.Exists = true
	case events.BookUpdated:
		s.Title = e.Title
		s.Author = e.Author
		s.PublishedYear = e.PublishedYear
		s.UpdatedAt = e.UpdatedAt
	}
	return s
}

func isValidPublishedYear(year int64, ref time.Time) bool {
	maxYear := int64(ref.UTC().Year() + 1)
	return year >= MinPublishedYear && year <= maxYear
}

// DecideAddBook validates and emits BookAdded.
func DecideAddBook(s Book, cmd AddBook) ([]any, error) {
	if s.Exists {
		return nil, ErrISBNAlreadyExists
	}
	isbn := strings.ToUpper(strings.TrimSpace(cmd.ISBN))
	title := strings.TrimSpace(cmd.Title)
	author := strings.TrimSpace(cmd.Author)
	if strings.TrimSpace(cmd.BookID) == "" ||
		isbn == "" ||
		title == "" ||
		author == "" ||
		cmd.AddedAt.IsZero() ||
		!isValidPublishedYear(cmd.PublishedYear, cmd.AddedAt) {
		return nil, ErrInvalidBookInput
	}
	return []any{events.BookAdded{
		BookID:        cmd.BookID,
		ISBN:          isbn,
		Title:         title,
		Author:        author,
		PublishedYear: cmd.PublishedYear,
		AddedAt:       cmd.AddedAt.UTC(),
	}}, nil
}

// DecideUpdateBook validates and emits BookUpdated.
func DecideUpdateBook(s Book, cmd UpdateBook) ([]any, error) {
	if !s.Exists {
		return nil, ErrBookNotFound
	}
	title := strings.TrimSpace(cmd.Title)
	author := strings.TrimSpace(cmd.Author)
	if title == "" || author == "" || cmd.UpdatedAt.IsZero() || !isValidPublishedYear(cmd.PublishedYear, cmd.UpdatedAt) {
		return nil, ErrInvalidBookInput
	}
	return []any{events.BookUpdated{
		BookID:        s.BookID,
		Title:         title,
		Author:        author,
		PublishedYear: cmd.PublishedYear,
		UpdatedAt:     cmd.UpdatedAt.UTC(),
	}}, nil
}
