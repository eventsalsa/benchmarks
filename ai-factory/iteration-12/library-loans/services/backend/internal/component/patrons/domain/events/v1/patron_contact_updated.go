package events

type PatronContactUpdated struct {
	PatronID string `json:"patron_id"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
}
