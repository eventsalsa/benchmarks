package v1

import "time"

// ClearPatronSuspension is the public v1 command contract for clearing a patron suspension hold.
type ClearPatronSuspension struct {
	PatronID  string
	ClearedAt time.Time
}
