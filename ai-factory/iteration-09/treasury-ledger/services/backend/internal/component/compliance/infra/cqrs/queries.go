package cqrs

import (
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5/pgxpool"

	queries "example.com/treasury-ledger/internal/component/compliance/public/queries/v1"
)

// RegisterQueries binds compliance public queries onto the query bus.
func RegisterQueries(bus *query.Bus, pool *pgxpool.Pool) error {
	return query.Register[queries.GetComplianceReview, queries.ComplianceReview](bus, &GetComplianceReviewHandler{pool: pool})
}
