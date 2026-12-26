package domain

import (
	"strings"

	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

type AddCopy struct {
	CopyID  string
	BookID  string
	Barcode string
}

type MarkCopyCheckedOut struct {
	CopyID string
}

type RestockCopy struct {
	CopyID string
}

type QuarantineCopy struct {
	CopyID string
	Reason string
}

type ReleaseCopyFromQuarantine struct {
	CopyID string
}

type RetireCopy struct {
	CopyID string
}

func DecideAddCopy(state Copy, cmd AddCopy) ([]any, error) {
	if strings.TrimSpace(cmd.CopyID) == "" || strings.TrimSpace(cmd.BookID) == "" || strings.TrimSpace(cmd.Barcode) == "" {
		return nil, ErrInvalidBookMetadata
	}
	if state.Version > 0 {
		return nil, ErrBarcodeAlreadyExist
	}
	return []any{
		events.CopyAdded{
			CopyID:  cmd.CopyID,
			BookID:  cmd.BookID,
			Barcode: strings.TrimSpace(cmd.Barcode),
		},
	}, nil
}

func DecideMarkCopyCheckedOut(state Copy, cmd MarkCopyCheckedOut) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyStatusCheckedOut {
		return nil, nil
	}
	if state.Status != CopyStatusAvailable {
		return nil, ErrCopyUnavailable
	}
	return []any{
		events.CopyCheckedOut{CopyID: state.ID},
	}, nil
}

func DecideRestockCopy(state Copy, cmd RestockCopy) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyStatusAvailable {
		return nil, nil
	}
	if state.Status == CopyStatusRetired {
		return nil, ErrCopyUnavailable
	}
	return []any{
		events.CopyRestocked{CopyID: state.ID},
	}, nil
}

func DecideQuarantineCopy(state Copy, cmd QuarantineCopy) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "returned damaged"
	}
	if state.Status == CopyStatusQuarantined && state.QuarantineReason == reason {
		return nil, nil
	}
	return []any{
		events.CopyQuarantined{CopyID: state.ID, Reason: reason},
	}, nil
}

func DecideReleaseCopyFromQuarantine(state Copy, cmd ReleaseCopyFromQuarantine) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status != CopyStatusQuarantined {
		return nil, ErrCopyNotQuarantined
	}
	return []any{
		events.CopyRestocked{CopyID: state.ID},
	}, nil
}

func DecideRetireCopy(state Copy, cmd RetireCopy) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyStatusRetired {
		return nil, nil
	}
	if state.Status == CopyStatusCheckedOut {
		return nil, ErrCopyCheckedOut
	}
	return []any{
		events.CopyRetired{CopyID: state.ID},
	}, nil
}
