package commands

import "time"

type RegisterPatronV1 struct {
	PatronID     string
	FullName     string
	Email        string
	Phone        string
	RegisteredAt time.Time
}

type UpdatePatronContactV1 struct {
	PatronID  string
	Email     string
	Phone     string
	UpdatedAt time.Time
}

type ErasePatronV1 struct {
	PatronID string
	ErasedAt time.Time
}

type LiftPatronSuspensionV1 struct {
	PatronID string
	LiftedAt time.Time
}
