package persistence

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

const (
	// BankingKeyScope is the DEK scope name for erasable beneficiary banking details.
	BankingKeyScope = "transfer_banking"
	// StreamTypeTransfer is the event-store stream type for Transfer aggregates.
	StreamTypeTransfer = "Transfer"
)

// DBTX is the explicit database executor interface satisfied by pgx.Tx and *pgxpool.Pool.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SessionCache holds opened envelope sessions for the duration of a single batch codec call.
// Always call defer cache.Close() so all plaintext DEKs are zeroed before returning.
type SessionCache struct {
	env      *envelope.Envelope
	keyStore *encpostgres.Store
	sessions map[string]*envelope.Session
}

func NewSessionCache(env *envelope.Envelope, keyStore *encpostgres.Store) *SessionCache {
	return &SessionCache{
		env:      env,
		keyStore: keyStore,
		sessions: make(map[string]*envelope.Session),
	}
}

func (c *SessionCache) Close() {
	for k, s := range c.sessions {
		if s != nil {
			s.Close()
		}
		delete(c.sessions, k)
	}
}

func (c *SessionCache) getOrOpenActive(ctx context.Context, db DBTX, scope, scopeID string) (*envelope.Session, error) {
	cacheKey := scope + ":" + scopeID + ":active"
	if s, ok := c.sessions[cacheKey]; ok {
		return s, nil
	}
	key, err := c.keyStore.GetActiveKey(ctx, db, scope, scopeID)
	if err != nil {
		return nil, err
	}
	sess, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[cacheKey] = sess
	return sess, nil
}

// CryptoDep is the per-call dependency struct passed into generated eventmap-gen custom field codecs.
type CryptoDep struct {
	DB       DBTX
	Sessions *SessionCache
}

// NewBlindIndexHasher constructs an HMACHasher for canonicalized beneficiary account numbers.
func NewBlindIndexHasher(secret []byte) (*hash.HMACHasher, error) {
	return hash.NewHMACHasher(secret)
}

// CanonicalizeAccountNumber normalizes account numbers prior to blind-index hashing.
func CanonicalizeAccountNumber(acct string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(acct)), "")
	return strings.ReplaceAll(s, "-", "")
}

func fieldAAD(streamType, streamID, field string) []byte {
	return []byte(streamType + ":" + streamID + ":" + field)
}

// TransferUpcasters returns the compile-time upcasters upgrading historical v1 events to v2.
func TransferUpcasters() Upcasters {
	return Upcasters{
		TransferSettledV1ToV2: func(ev eventsv1.TransferSettled) (eventsv2.TransferSettled, error) {
			return eventsv2.TransferSettled{
				TransferID:           ev.TransferID,
				CustomerID:           ev.CustomerID,
				SourceAccountID:      ev.SourceAccountID,
				DestinationAccountID: ev.DestinationAccountID,
				AmountMinor:          ev.AmountMinor,
				Currency:             ev.Currency,
				ProviderReference:    ev.ProviderReference,
				SettlementRail:       "WIRE",
				SettlementBatchID:    "legacy-v1",
				SettledAt:            ev.SettledAt,
			}, nil
		},
	}
}

// NewTransferCustomCodec builds the eventmap-gen Codec encrypting all @encrypt(erasable) banking fields.
func NewTransferCustomCodec() (*Codec[CryptoDep], error) {
	encodeStr := func(field string) func(context.Context, CryptoDep, string, string, eventsv1.TransferInitiated, string) (json.RawMessage, error) {
		return func(ctx context.Context, dep CryptoDep, streamType, streamID string, _ eventsv1.TransferInitiated, val string) (json.RawMessage, error) {
			sess, err := dep.Sessions.getOrOpenActive(ctx, dep.DB, BankingKeyScope, streamID)
			if err != nil {
				return nil, fmt.Errorf("open active banking DEK for %s: %w", field, err)
			}
			ct, err := sess.Encrypt([]byte(val), fieldAAD(streamType, streamID, field))
			if err != nil {
				return nil, fmt.Errorf("encrypt %s: %w", field, err)
			}
			encoded := base64.StdEncoding.EncodeToString(ct)
			return json.Marshal(encoded)
		}
	}

	decodeStr := func(field string) func(context.Context, CryptoDep, store.PersistedEvent, json.RawMessage) (string, error) {
		return func(ctx context.Context, dep CryptoDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
			var encoded string
			if err := json.Unmarshal(raw, &encoded); err != nil {
				return "", fmt.Errorf("unmarshal ciphertext for %s: %w", field, err)
			}
			if encoded == "" {
				return "", nil
			}
			sess, err := dep.Sessions.getOrOpenActive(ctx, dep.DB, BankingKeyScope, pe.StreamID)
			if err != nil {
				if errors.Is(err, encryption.ErrKeyNotFound) {
					destroyed, derr := dep.Sessions.keyStore.IsDestroyed(ctx, dep.DB, BankingKeyScope, pe.StreamID)
					if derr != nil {
						return "", fmt.Errorf("check destroyed banking DEK for %s: %w", field, derr)
					}
					if destroyed {
						// Crypto-shredded erasable field: redact to zero value so erased streams remain replayable.
						return "", nil
					}
				}
				return "", fmt.Errorf("open active banking DEK for %s: %w", field, err)
			}
			ct, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				return "", fmt.Errorf("decode base64 ciphertext for %s: %w", field, err)
			}
			pt, err := sess.Decrypt(ct, fieldAAD(pe.StreamType, pe.StreamID, field))
			if err != nil {
				return "", fmt.Errorf("decrypt %s: %w", field, err)
			}
			return string(pt), nil
		}
	}

	return NewCodec(CustomCodecs[CryptoDep]{
		TransferInitiatedV1BeneficiaryName: FieldCodec[CryptoDep, eventsv1.TransferInitiated, string]{
			Encode: encodeStr("beneficiary_name"),
			Decode: decodeStr("beneficiary_name"),
		},
		TransferInitiatedV1BeneficiaryAccountNumber: FieldCodec[CryptoDep, eventsv1.TransferInitiated, string]{
			Encode: encodeStr("beneficiary_account_number"),
			Decode: decodeStr("beneficiary_account_number"),
		},
		TransferInitiatedV1BeneficiaryRoutingNumber: FieldCodec[CryptoDep, eventsv1.TransferInitiated, string]{
			Encode: encodeStr("beneficiary_routing_number"),
			Decode: decodeStr("beneficiary_routing_number"),
		},
	}, TransferUpcasters())
}

// NewRedactedTransferCodec returns a Codec that skips DEK/KMS lookups and returns zero strings
// for erasable banking fields. Use in non-PII projections and consumer handlers.
func NewRedactedTransferCodec() (*Codec[struct{}], error) {
	noopEnc := func(_ context.Context, _ struct{}, _, _ string, _ eventsv1.TransferInitiated, _ string) (json.RawMessage, error) {
		return nil, errors.New("redacted codec cannot encode events")
	}
	noopDec := func(_ context.Context, _ struct{}, _ store.PersistedEvent, _ json.RawMessage) (string, error) {
		return "", nil
	}
	return NewCodec(CustomCodecs[struct{}]{
		TransferInitiatedV1BeneficiaryName: FieldCodec[struct{}, eventsv1.TransferInitiated, string]{
			Encode: noopEnc, Decode: noopDec,
		},
		TransferInitiatedV1BeneficiaryAccountNumber: FieldCodec[struct{}, eventsv1.TransferInitiated, string]{
			Encode: noopEnc, Decode: noopDec,
		},
		TransferInitiatedV1BeneficiaryRoutingNumber: FieldCodec[struct{}, eventsv1.TransferInitiated, string]{
			Encode: noopEnc, Decode: noopDec,
		},
	}, TransferUpcasters())
}

// NewSnapshotEncryptTransformer returns a PayloadTransformer that envelope-encrypts
// (and decrypts) Transfer aggregate snapshots under the transfer's subject DEK.
// Always order Transformers as [gzip, encrypt].
func NewSnapshotEncryptTransformer(env *envelope.Envelope, keyStore *encpostgres.Store) snapshot.PayloadTransformer {
	snapAAD := func(meta snapshot.PayloadMeta) []byte {
		return []byte(fmt.Sprintf("snapshot:%s:%s:v%d", meta.StreamType, meta.StreamID, meta.SchemaVersion))
	}
	return snapshot.FuncTransformer(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			key, err := keyStore.GetActiveKey(ctx, tx, BankingKeyScope, meta.StreamID)
			if err != nil {
				return nil, fmt.Errorf("snapshot get active key: %w", err)
			}
			return env.Encrypt(ctx, key, payload, snapAAD(meta))
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			key, err := keyStore.GetActiveKey(ctx, tx, BankingKeyScope, meta.StreamID)
			if err != nil {
				return nil, fmt.Errorf("snapshot get active key for restore: %w", err)
			}
			return env.Decrypt(ctx, key, payload, snapAAD(meta))
		},
	)
}
