package queries

// ListCatalog is the query that lists every catalog entry.
type ListCatalog struct{}

// ListCatalogResult is the result of ListCatalog.
type ListCatalogResult struct {
	Entries []CatalogEntry
}
