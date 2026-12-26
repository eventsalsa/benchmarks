package domain

import (
	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

type CopyStatus string

const (
	CopyStatusAvailable   CopyStatus = "available"
	CopyStatusCheckedOut  CopyStatus = "checked_out"
	CopyStatusQuarantined CopyStatus = "quarantined"
	CopyStatusRetired     CopyStatus = "retired"
)

type Copy struct {
	ID               string
	BookID           string
	Barcode          string
	Status           CopyStatus
	QuarantineReason string
	Version          int64
}

func InitialCopy(id string) Copy {
	return Copy{ID: id}
}

func EvolveCopy(state Copy, event any) Copy {
	switch ev := event.(type) {
	case events.CopyAdded:
		state.ID = ev.CopyID
		state.BookID = ev.BookID
		state.Barcode = ev.Barcode
		state.Status = CopyStatusAvailable
		state.QuarantineReason = ""
		state.Version++
	case events.CopyCheckedOut:
		state.Status = CopyStatusCheckedOut
		state.QuarantineReason = ""
		state.Version++
	case events.CopyRestocked:
		state.Status = CopyStatusAvailable
		state.QuarantineReason = ""
		state.Version++
	case events.CopyQuarantined:
		state.Status = CopyStatusQuarantined
		state.QuarantineReason = ev.Reason
		state.Version++
	case events.CopyRetired:
		state.Status = CopyStatusRetired
		state.QuarantineReason = ""
		state.Version++
	}
	return state
}
