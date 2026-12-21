package cqrs

import "github.com/jackc/pgx/v5/pgtype"

// pgTimestamp aliases pgtype.Timestamptz for local scan readability.
type pgTimestamp = pgtype.Timestamptz
