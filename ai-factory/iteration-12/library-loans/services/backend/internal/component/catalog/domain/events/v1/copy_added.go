package events

type CopyAdded struct {
	CopyID  string `json:"copy_id"`
	BookID  string `json:"book_id"`
	Barcode string `json:"barcode"`
}
