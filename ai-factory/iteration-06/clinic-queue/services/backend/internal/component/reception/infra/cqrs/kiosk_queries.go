package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/queries"
)

// KioskQueries serves the kiosk session read query from reception.kiosk_sessions.
type KioskQueries struct {
	db   cqrspostgres.TxBeginner
	keys *encryptionpostgres.Store
	env  *envelope.Envelope
}

// NewKioskQueries constructs the reception kiosk query handler.
func NewKioskQueries(
	db cqrspostgres.TxBeginner,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
) *KioskQueries {
	if db == nil || keys == nil || env == nil {
		panic("reception cqrs: db, keys, and envelope are required")
	}
	return &KioskQueries{db: db, keys: keys, env: env}
}

// GetKioskSession returns kiosk operational metadata and the decrypted secret
// while active. A revoked session returns an empty secret.
func (h *KioskQueries) GetKioskSession(
	ctx context.Context,
	q *queries.GetKioskSession,
) (*queries.GetKioskSessionResponse, error) {
	kioskID, ok := canonicalUUID(q.GetKioskId())
	if !ok {
		return nil, public.ErrKioskSessionNotFound
	}
	resp := &queries.GetKioskSessionResponse{}
	err := cqrspostgres.InReadTx(ctx, h.db, func(ctx context.Context, tx pgx.Tx) error {
		sessions := persistence.NewSessionCache()
		defer sessions.Close()

		var (
			kioskIDScan     string
			tokenSecretEnc  []byte
			tokenKeyVersion int
			active          bool
			version         int64
			issuedAt        pgTimestamp
			revokedAt       pgTimestamp
		)
		err := tx.QueryRow(ctx, `
			SELECT kiosk_id::text,
				COALESCE(token_secret_enc, ''::bytea),
				COALESCE(token_key_version, 0),
				active, version, issued_at, revoked_at
			FROM reception.kiosk_sessions
			WHERE kiosk_id = $1::uuid
		`, kioskID).Scan(
			&kioskIDScan,
			&tokenSecretEnc,
			&tokenKeyVersion,
			&active,
			&version,
			&issuedAt,
			&revokedAt,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrKioskSessionNotFound
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return public.ErrKioskSessionNotFound
			}
			return err
		}

		var secret string
		if active && len(tokenSecretEnc) > 0 {
			secret, err = persistence.DecryptStringWithKeyVersion(
				ctx,
				tx,
				h.keys,
				h.env,
				sessions,
				persistence.KioskTokenScope,
				kioskIDScan,
				tokenKeyVersion,
				string(tokenSecretEnc),
			)
			if err != nil {
				return err
			}
		}

		resp.KioskId = kioskIDScan
		resp.TokenSecret = secret
		resp.Active = active
		if active {
			resp.TokenKeyVersion = int32(tokenKeyVersion)
		}
		if issuedAt.Valid {
			resp.IssuedAt = timestampOrNil(issuedAt.Time)
		}
		if revokedAt.Valid {
			resp.RevokedAt = timestampOrNil(revokedAt.Time)
		}
		return nil
	})
	if err != nil {
		return nil, MapError(err)
	}
	return resp, nil
}
