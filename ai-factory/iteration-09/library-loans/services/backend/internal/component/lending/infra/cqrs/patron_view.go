package cqrs

import (
	"time"

	"example.com/library-lending/backend/internal/component/lending/domain"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

func patronView(state domain.PatronState) publicqueries.PatronView {
	email := state.Email
	phone := state.Phone
	if state.ContactErased {
		email = ""
		phone = ""
	}
	var suspendedAt *time.Time
	if state.Suspended {
		at := state.SuspendedAt
		suspendedAt = &at
	}
	return publicqueries.PatronView{
		PatronID:      state.ID,
		FullName:      state.FullName,
		Email:         email,
		Phone:         phone,
		ContactErased: state.ContactErased,
		Suspended:     state.Suspended,
		SuspendedAt:   suspendedAt,
		RegisteredAt:  state.RegisteredAt,
		UpdatedAt:     state.UpdatedAt,
	}
}
