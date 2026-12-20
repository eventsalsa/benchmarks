package v1

// CatalogCopy registers a new physical copy in the lending catalog.
type CatalogCopy struct {
	CopyID      string `json:"copy_id"`
	ISBN        string `json:"isbn"`
	Title       string `json:"title"`
	CatalogedBy string `json:"cataloged_by"`
	CatalogedAt string `json:"cataloged_at"`
}
