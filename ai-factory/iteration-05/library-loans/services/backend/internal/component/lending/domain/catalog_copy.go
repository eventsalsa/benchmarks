package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// CatalogCopy registers a new physical copy in the lending catalog.
type CatalogCopy struct {
	CopyID      string
	ISBN        string
	Title       string
	CatalogedBy string
	CatalogedAt string
}

// DecideCatalogCopy validates Rule 1 and Rule 2 of the lending domain specification.
func DecideCatalogCopy(state LoanCopy, cmd CatalogCopy) ([]Event, error) {
	copyID := strings.TrimSpace(cmd.CopyID)
	isbn := strings.TrimSpace(cmd.ISBN)
	title := strings.TrimSpace(cmd.Title)
	catalogedBy := strings.TrimSpace(cmd.CatalogedBy)
	catalogedAt := strings.TrimSpace(cmd.CatalogedAt)

	if copyID == "" || isbn == "" || title == "" || catalogedBy == "" {
		return nil, ErrInvalidCopyMetadata
	}
	if _, err := parseTimestamp(catalogedAt); err != nil {
		return nil, ErrInvalidCopyMetadata
	}
	if state.Status != "" {
		return nil, ErrCopyAlreadyCataloged
	}
	return []Event{
		eventsv1.CopyCataloged{
			CopyID:      copyID,
			ISBN:        isbn,
			Title:       title,
			CatalogedBy: catalogedBy,
			CatalogedAt: catalogedAt,
		},
	}, nil
}
