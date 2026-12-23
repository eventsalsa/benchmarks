package v1

import "time"

type GetCopy struct {
	CopyID string
}

type CopyView struct {
	CopyID  string
	Title   string
	ISBN    *string
	Status  string
	AddedAt time.Time
}
