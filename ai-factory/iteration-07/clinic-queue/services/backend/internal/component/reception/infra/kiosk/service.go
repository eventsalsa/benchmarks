package kiosk

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

const (
	scopeKioskToken = "kiosk_token"
	tokenAAD        = "reception:kiosk_token:token"
)

type kioskEnvelope struct {
	CT         string `json:"ct"`
	Scope      string `json:"scope"`
	ScopeID    string `json:"sid"`
	KeyVersion int    `json:"kv"`
}

// DB combines transaction and direct query capabilities required by the kiosk token service.
type DB interface {
	cqrspostgres.TxBeginner
	cqrspostgres.DBTX
}

// Service manages reusable, non-tombstoned kiosk intake tokens.
type Service struct {
	db             DB
	keyStore       *encryptionpostgres.Store
	env            *envelope.Envelope
	cachingKeyring *kek.CachingKeyring
}

var _ public.KioskTokenService = (*Service)(nil)

func NewService(
	db DB,
	keyStore *encryptionpostgres.Store,
	env *envelope.Envelope,
	cachingKeyring *kek.CachingKeyring,
) *Service {
	return &Service{db: db, keyStore: keyStore, env: env, cachingKeyring: cachingKeyring}
}

func (s *Service) Issue(ctx context.Context, req *public.IssueKioskTokenRequest) (*public.IssueKioskTokenResponse, error) {
	id, err := kioskID(req.GetKioskId())
	if err != nil {
		return nil, err
	}
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	var response *public.IssueKioskTokenResponse
	err = cqrspostgres.InTx(ctx, s.db, func(txCtx context.Context, tx pgx.Tx) error {
		var marker int
		scanErr := tx.QueryRow(txCtx, `SELECT 1 FROM reception.kiosk_tokens WHERE kiosk_id = $1`, id).Scan(&marker)
		if scanErr == nil {
			return public.ErrKioskTokenExists
		}
		if !errors.Is(scanErr, pgx.ErrNoRows) {
			return scanErr
		}
		key, createErr := s.keyStore.CreateKey(txCtx, tx, scopeKioskToken, id)
		if createErr != nil {
			if errors.Is(createErr, encryption.ErrKeyExists) {
				return public.ErrKioskTokenExists
			}
			return createErr
		}
		rawEnvelope, sealErr := s.sealToken(txCtx, key, id, token)
		if sealErr != nil {
			return sealErr
		}
		if _, execErr := tx.Exec(txCtx, `
			INSERT INTO reception.kiosk_tokens (kiosk_id, token_envelope, key_version, updated_at)
			VALUES ($1, $2, $3, NOW())`,
			id, rawEnvelope, key.KeyVersion); execErr != nil {
			return execErr
		}
		response = &public.IssueKioskTokenResponse{
			KioskId:    id,
			Token:      token,
			KeyVersion: keyVersionInt32(key.KeyVersion),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return response, nil
}

func (s *Service) Rotate(ctx context.Context, req *public.RotateKioskTokenRequest) (*public.RotateKioskTokenResponse, error) {
	id, err := kioskID(req.GetKioskId())
	if err != nil {
		return nil, err
	}
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	var response *public.RotateKioskTokenResponse
	err = cqrspostgres.InTx(ctx, s.db, func(txCtx context.Context, tx pgx.Tx) error {
		if _, rowErr := s.ensureTokenRow(txCtx, tx, id); rowErr != nil {
			return rowErr
		}
		key, rotateErr := s.keyStore.RotateKey(txCtx, tx, scopeKioskToken, id)
		if rotateErr != nil {
			if errors.Is(rotateErr, encryption.ErrKeyNotFound) {
				return public.ErrKioskTokenNotFound
			}
			return rotateErr
		}
		rawEnvelope, sealErr := s.sealToken(txCtx, key, id, token)
		if sealErr != nil {
			return sealErr
		}
		if _, execErr := tx.Exec(txCtx, `
			UPDATE reception.kiosk_tokens
			SET token_envelope = $2, key_version = $3, updated_at = NOW()
			WHERE kiosk_id = $1`,
			id, rawEnvelope, key.KeyVersion); execErr != nil {
			return execErr
		}
		response = &public.RotateKioskTokenResponse{
			KioskId:    id,
			Token:      token,
			KeyVersion: keyVersionInt32(key.KeyVersion),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.cachingKeyring.Invalidate()
	return response, nil
}

func (s *Service) Get(ctx context.Context, req *public.GetKioskTokenRequest) (*public.GetKioskTokenResponse, error) {
	id, err := kioskID(req.GetKioskId())
	if err != nil {
		return nil, err
	}
	var rawEnvelope string
	var storedVersion int
	err = s.db.QueryRow(ctx, `
		SELECT token_envelope, key_version
		FROM reception.kiosk_tokens
		WHERE kiosk_id = $1`, id).Scan(&rawEnvelope, &storedVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, public.ErrKioskTokenNotFound
	}
	if err != nil {
		return nil, err
	}
	var envelopeDoc kioskEnvelope
	if err := json.Unmarshal([]byte(rawEnvelope), &envelopeDoc); err != nil {
		return nil, err
	}
	if envelopeDoc.Scope != scopeKioskToken || envelopeDoc.ScopeID != id || envelopeDoc.KeyVersion != storedVersion {
		return nil, public.ErrKioskTokenValidation
	}
	key, err := s.keyStore.GetKey(ctx, s.db, scopeKioskToken, id, envelopeDoc.KeyVersion)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			return nil, public.ErrKioskTokenNotFound
		}
		return nil, err
	}
	session, err := s.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	token, err := session.DecryptString(envelopeDoc.CT, []byte(tokenAAD))
	if err != nil {
		return nil, err
	}
	return &public.GetKioskTokenResponse{
		KioskId:    id,
		Token:      token,
		KeyVersion: keyVersionInt32(envelopeDoc.KeyVersion),
	}, nil
}

func (s *Service) Revoke(ctx context.Context, req *public.RevokeKioskTokenRequest) (*public.RevokeKioskTokenResponse, error) {
	id, err := kioskID(req.GetKioskId())
	if err != nil {
		return nil, err
	}
	err = cqrspostgres.InTx(ctx, s.db, func(txCtx context.Context, tx pgx.Tx) error {
		if _, rowErr := s.ensureTokenRow(txCtx, tx, id); rowErr != nil {
			return rowErr
		}
		if deleteErr := s.keyStore.DeleteKeys(txCtx, tx, scopeKioskToken, id); deleteErr != nil {
			return deleteErr
		}
		_, execErr := tx.Exec(txCtx, `DELETE FROM reception.kiosk_tokens WHERE kiosk_id = $1`, id)
		return execErr
	})
	if err != nil {
		return nil, err
	}
	s.cachingKeyring.Invalidate()
	return &public.RevokeKioskTokenResponse{KioskId: id, Revoked: true}, nil
}

func (s *Service) ensureTokenRow(ctx context.Context, tx pgx.Tx, id string) (int, error) {
	var marker int
	err := tx.QueryRow(ctx, `SELECT 1 FROM reception.kiosk_tokens WHERE kiosk_id = $1`, id).Scan(&marker)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, public.ErrKioskTokenNotFound
	}
	return marker, err
}

func (s *Service) sealToken(ctx context.Context, key *encryption.EncryptedKey, id, token string) (string, error) {
	session, err := s.env.OpenSession(ctx, key)
	if err != nil {
		return "", err
	}
	defer session.Close()
	ciphertext, err := session.EncryptString(token, []byte(tokenAAD))
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(kioskEnvelope{
		CT:         ciphertext,
		Scope:      scopeKioskToken,
		ScopeID:    id,
		KeyVersion: key.KeyVersion,
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func kioskID(value string) (string, error) {
	id := strings.TrimSpace(value)
	if id == "" {
		return "", public.ErrKioskTokenValidation
	}
	return id, nil
}

func newToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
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
