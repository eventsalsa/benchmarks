package v1

// CopyCataloged records that a physical copy was cataloged and became available.
type CopyCataloged struct {
	CopyID      string `json:"copy_id"`
	ISBN        string `json:"isbn"`
	Title       string `json:"title"`
	CatalogedBy string `json:"cataloged_by"`
	CatalogedAt string `json:"cataloged_at"`
}

func (CopyCataloged) EventName() string { return "CopyCataloged" }
