package events

type PatronSuspensionLifted struct {
	PatronID string `json:"patron_id"`
	LiftedBy string `json:"lifted_by"`
	Reason   string `json:"reason"`
}
