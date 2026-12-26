package domain

import (
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

type ErasePatron struct {
	PatronID string
	ErasedAt time.Time
}

func DecideErasePatron(state Patron, cmd ErasePatron) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrPatronNotFound
	}
	if state.Erased {
		return nil, nil
	}
	return []any{
		events.PatronErased{
			PatronID: state.ID,
		},
	}, nil
}
