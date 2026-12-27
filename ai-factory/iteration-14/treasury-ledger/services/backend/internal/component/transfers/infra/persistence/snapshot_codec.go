package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
)

// transferSnapshotDTO separates persisted snapshot schema from the domain struct.
type transferSnapshotDTO struct {
	ID                       string    `json:"id"`
	SourceAccountID          string    `json:"source_account_id"`
	DestinationAccountID     string    `json:"destination_account_id"`
	DestinationAccountNumber string    `json:"destination_account_number,omitempty"`
	DestinationRoutingNumber string    `json:"destination_routing_number,omitempty"`
	DestinationAccountLast4  string    `json:"destination_account_last4"`
	AmountMinor              int64     `json:"amount_minor"`
	Currency                 string    `json:"currency"`
	IdempotencyKey           string    `json:"idempotency_key"`
	InitiatedBy              string    `json:"initiated_by"`
	Status                   string    `json:"status"`
	ProviderRef              string    `json:"provider_ref,omitempty"`
	FailureReasonCode        string    `json:"failure_reason_code,omitempty"`
	CancelledBy              string    `json:"cancelled_by,omitempty"`
	CancelReason             string    `json:"cancel_reason,omitempty"`
	JournalEntryID           string    `json:"journal_entry_id,omitempty"`
	BankDetailsErased        bool      `json:"bank_details_erased"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`
}

// NewTransferSnapshotCodec returns a JSON codec backed by transferSnapshotDTO.
func NewTransferSnapshotCodec() snapshot.Codec[domain.Transfer] {
	return snapshot.PureCodec(
		func(s domain.Transfer) ([]byte, error) {
			dto := transferSnapshotDTO{
				ID:                       s.ID,
				SourceAccountID:          s.SourceAccountID,
				DestinationAccountID:     s.DestinationAccountID,
				DestinationAccountNumber: s.DestinationAccountNumber,
				DestinationRoutingNumber: s.DestinationRoutingNumber,
				DestinationAccountLast4:  s.DestinationAccountLast4,
				AmountMinor:              s.AmountMinor,
				Currency:                 s.Currency,
				IdempotencyKey:           s.IdempotencyKey,
				InitiatedBy:              s.InitiatedBy,
				Status:                   s.Status,
				ProviderRef:              s.ProviderRef,
				FailureReasonCode:        s.FailureReasonCode,
				CancelledBy:              s.CancelledBy,
				CancelReason:             s.CancelReason,
				JournalEntryID:           s.JournalEntryID,
				BankDetailsErased:        s.BankDetailsErased,
				CreatedAt:                s.CreatedAt,
				UpdatedAt:                s.UpdatedAt,
			}
			return json.Marshal(dto)
		},
		func(_ string, raw []byte) (domain.Transfer, error) {
			var dto transferSnapshotDTO
			if err := json.Unmarshal(raw, &dto); err != nil {
				return domain.Transfer{}, err
			}
			return domain.Transfer{
				ID:                       dto.ID,
				SourceAccountID:          dto.SourceAccountID,
				DestinationAccountID:     dto.DestinationAccountID,
				DestinationAccountNumber: dto.DestinationAccountNumber,
				DestinationRoutingNumber: dto.DestinationRoutingNumber,
				DestinationAccountLast4:  dto.DestinationAccountLast4,
				AmountMinor:              dto.AmountMinor,
				Currency:                 dto.Currency,
				IdempotencyKey:           dto.IdempotencyKey,
				InitiatedBy:              dto.InitiatedBy,
				Status:                   dto.Status,
				ProviderRef:              dto.ProviderRef,
				FailureReasonCode:        dto.FailureReasonCode,
				CancelledBy:              dto.CancelledBy,
				CancelReason:             dto.CancelReason,
				JournalEntryID:           dto.JournalEntryID,
				BankDetailsErased:        dto.BankDetailsErased,
				CreatedAt:                dto.CreatedAt,
				UpdatedAt:                dto.UpdatedAt,
			}, nil
		},
	)
}

// NewTransferSnapshotTransformers returns [Gzip, encrypt] transformers (always compressing
// plaintext before envelope encryption).
func NewTransferSnapshotTransformers(env *envelope.Envelope, keyStore *encpostgres.Store) ([]snapshot.PayloadTransformer, error) {
	if env == nil {
		return nil, errors.New("transfers snapshot: envelope must not be nil")
	}
	if keyStore == nil {
		return nil, errors.New("transfers snapshot: keyStore must not be nil")
	}
	gz, err := snapshot.Gzip()
	if err != nil {
		return nil, err
	}

	encTF := snapshot.FuncTransformer(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, plaintext []byte) ([]byte, error) {
			key, kErr := keyStore.GetActiveKey(ctx, tx, EncryptionScopeBankDetails, meta.StreamID)
			if kErr != nil {
				return nil, kErr
			}
			aad, aErr := messaging.BuildAAD(meta.StreamID, meta.StreamType+":snapshot", BoundedContextName)
			if aErr != nil {
				return nil, aErr
			}
			return env.Encrypt(ctx, key, plaintext, aad)
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, ciphertext []byte) ([]byte, error) {
			key, kErr := keyStore.GetActiveKey(ctx, tx, EncryptionScopeBankDetails, meta.StreamID)
			if errors.Is(kErr, encryption.ErrKeyNotFound) {
				// Return ErrKeyNotFound so snapshot repository falls back to replay (redacting erased fields).
				return nil, kErr
			}
			if kErr != nil {
				return nil, kErr
			}
			aad, aErr := messaging.BuildAAD(meta.StreamID, meta.StreamType+":snapshot", BoundedContextName)
			if aErr != nil {
				return nil, aErr
			}
			return env.Decrypt(ctx, key, ciphertext, aad)
		},
	)

	return []snapshot.PayloadTransformer{gz, encTF}, nil
}
