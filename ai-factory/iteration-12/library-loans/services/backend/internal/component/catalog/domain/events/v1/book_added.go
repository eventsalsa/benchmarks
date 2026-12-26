package events

type BookAdded struct {
	BookID string `json:"book_id"`
	ISBN   string `json:"isbn"`
	Title  string `json:"title"`
	Author string `json:"author"`
}
