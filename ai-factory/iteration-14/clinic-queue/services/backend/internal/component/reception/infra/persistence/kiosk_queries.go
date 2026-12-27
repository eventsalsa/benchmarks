package persistence

import (
	"context"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// KioskCredentialRow represents metadata returned by kiosk_credentials_view (never secrets or hashes).
type KioskCredentialRow struct {
	CredentialID   string
	KioskID        string
	Label          string
	Status         string
	ExpiresAt      time.Time
	IssuedAt       time.Time
	LastVerifiedAt *time.Time
}

// KioskCredentialQueries serves read-only queries against reception.kiosk_credentials.
type KioskCredentialQueries struct {
	roDB schemaiso.TxBeginner
}

// NewKioskCredentialQueries constructs a KioskCredentialQueries reader.
func NewKioskCredentialQueries(roDB schemaiso.TxBeginner) *KioskCredentialQueries {
	return &KioskCredentialQueries{roDB: roDB}
}

// ListKioskCredentials returns metadata only for issued kiosk credentials.
func (q *KioskCredentialQueries) ListKioskCredentials(ctx context.Context, status *string, limit, offset int) ([]KioskCredentialRow, int64, error) {
	lim, off, err := pagination.Validate(limit, offset)
	if err != nil {
		return nil, 0, err
	}
	preds := make(sq.And, 0, 1)
	if status != nil && strings.TrimSpace(*status) != "" {
		preds = append(preds, sq.Eq{"status": strings.TrimSpace(*status)})
	}

	listSQL, listArgs, err := psql.
		Select("credential_id", "kiosk_id", "label", "status", "expires_at", "issued_at", "last_verified_at").
		From("reception.kiosk_credentials").
		Where(preds).
		OrderBy("issued_at DESC", "credential_id DESC").
		Limit(lim).
		Offset(off).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build list kiosk credentials SQL: %w", err)
	}
	countSQL, countArgs, err := psql.
		Select("COUNT(*)").
		From("reception.kiosk_credentials").
		Where(preds).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("build count kiosk credentials SQL: %w", err)
	}

	var items []KioskCredentialRow
	var total int64
	err = schemaiso.InReadRepeatableTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		if cErr := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&total); cErr != nil {
			return cErr
		}
		rows, qErr := tx.Query(txCtx, listSQL, listArgs...)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		items = make([]KioskCredentialRow, 0)
		for rows.Next() {
			var r KioskCredentialRow
			if sErr := rows.Scan(&r.CredentialID, &r.KioskID, &r.Label, &r.Status, &r.ExpiresAt, &r.IssuedAt, &r.LastVerifiedAt); sErr != nil {
				return sErr
			}
			items = append(items, r)
		}
		return rows.Err()
	})
	return items, total, err
}
