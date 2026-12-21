package persistence

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/kek"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
)

// BillingKeyRotator rotates the consultation-scoped rotatable DEK.
type BillingKeyRotator struct {
	db             cqrspostgres.TxBeginner
	keyStore       *encryptionpostgres.Store
	cachingKeyring *kek.CachingKeyring
}

func NewBillingKeyRotator(
	db cqrspostgres.TxBeginner,
	keyStore *encryptionpostgres.Store,
	cachingKeyring *kek.CachingKeyring,
) *BillingKeyRotator {
	return &BillingKeyRotator{db: db, keyStore: keyStore, cachingKeyring: cachingKeyring}
}

func (r *BillingKeyRotator) Rotate(ctx context.Context, consultationID string) (int32, error) {
	id := strings.TrimSpace(consultationID)
	if id == "" {
		return 0, public.ErrInvalidRequest
	}
	var newVersion int
	err := cqrspostgres.InTx(ctx, r.db, func(txCtx context.Context, tx pgx.Tx) error {
		var marker int
		scanErr := tx.QueryRow(txCtx, `SELECT 1 FROM consultation.consultation_summaries WHERE consultation_id = $1`, id).Scan(&marker)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return public.ErrConsultationNotFound
		}
		if scanErr != nil {
			return scanErr
		}
		key, rotateErr := r.keyStore.RotateKey(txCtx, tx, "consultation", id)
		if rotateErr != nil {
			if errors.Is(rotateErr, encryption.ErrKeyNotFound) {
				return public.ErrConsultationNotFound
			}
			return rotateErr
		}
		newVersion = key.KeyVersion
		return nil
	})
	if err != nil {
		return 0, err
	}
	r.cachingKeyring.Invalidate()
	return keyVersionInt32(newVersion), nil
}

func keyVersionInt32(version int) int32 {
	if version > math.MaxInt32 {
		return math.MaxInt32
	}
	if version < math.MinInt32 {
		return math.MinInt32
	}
	return int32(version)
}
