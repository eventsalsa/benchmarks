package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publicerrors "clinicqueue.dev/backend/internal/component/reception/public/errors"
	publicqueries "clinicqueue.dev/backend/internal/component/reception/public/queries/v1"
)

func NewGetKioskCredentialHandler(bundle *recpersistence.Bundle) query.Handler[publicqueries.GetKioskCredential, publicqueries.KioskCredentialView] {
	return query.Func[publicqueries.GetKioskCredential, publicqueries.KioskCredentialView](func(ctx context.Context, q publicqueries.GetKioskCredential) (publicqueries.KioskCredentialView, error) {
		var view publicqueries.KioskCredentialView
		err := cqrspostgres.InReadTx(ctx, bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var rotatedAt pgtype.Timestamptz
			err := tx.QueryRow(ctx, `
				SELECT credential_id, kiosk_id, location_id, secret_hash, key_version, issued_at, rotated_at
				FROM reception.kiosk_credentials
				WHERE credential_id = $1`, strings.TrimSpace(q.CredentialID)).
				Scan(&view.CredentialID, &view.KioskID, &view.LocationID, &view.SecretHash, &view.KeyVersion, &view.IssuedAt, &rotatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return publicerrors.ErrKioskCredentialNotFound
			}
			if err != nil {
				return err
			}
			view.RotatedAt = timestampPtr(rotatedAt)
			return nil
		})
		if err != nil {
			return publicqueries.KioskCredentialView{}, err
		}
		return view, nil
	})
}
