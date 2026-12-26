package domain

import (
	"strings"

	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

type Book struct {
	ID      string
	ISBN    string
	Title   string
	Author  string
	Version int64
}

func InitialBook(id string) Book {
	return Book{ID: id}
}

func EvolveBook(state Book, event any) Book {
	if ev, ok := event.(events.BookAdded); ok {
		state.ID = ev.BookID
		state.ISBN = ev.ISBN
		state.Title = ev.Title
		state.Author = ev.Author
		state.Version++
	}
	return state
}

type AddBook struct {
	BookID string
	ISBN   string
	Title  string
	Author string
}

func DecideAddBook(state Book, cmd AddBook) ([]any, error) {
	isbn := strings.TrimSpace(cmd.ISBN)
	title := strings.TrimSpace(cmd.Title)
	author := strings.TrimSpace(cmd.Author)
	if strings.TrimSpace(cmd.BookID) == "" || isbn == "" || title == "" || author == "" {
		return nil, ErrInvalidBookMetadata
	}
	if state.Version > 0 {
		return nil, ErrISBNAlreadyExists
	}
	return []any{
		events.BookAdded{
			BookID: cmd.BookID,
			ISBN:   isbn,
			Title:  title,
			Author: author,
		},
	}, nil
}
