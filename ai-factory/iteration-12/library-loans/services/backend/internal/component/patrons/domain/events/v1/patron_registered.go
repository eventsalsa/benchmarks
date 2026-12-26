package events

type PatronRegistered struct {
	PatronID string `json:"patron_id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
}
