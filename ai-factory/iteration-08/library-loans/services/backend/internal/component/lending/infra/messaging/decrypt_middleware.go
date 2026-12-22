package messaging

import (
	"context"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"

	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
)

// EntityDecryptor decrypts whole-payload entity-scoped outbox messages.
type EntityDecryptor interface {
	DecryptEntity(
		ctx context.Context,
		scope string,
		scopeID string,
		keyVersion int,
		ciphertext []byte,
		aad []byte,
	) ([]byte, error)
}

// NewDecryptMiddleware decrypts entity-scoped payloads, passes plaintext through, and skips destroyed keys.
func NewDecryptMiddleware(decryptor EntityDecryptor) message.HandlerMiddleware {
	return func(next message.HandlerFunc) message.HandlerFunc {
		return func(msg *message.Message) ([]*message.Message, error) {
			envelope, err := messaging.ParseFromMap(map[string]string(msg.Metadata))
			if err != nil {
				return nil, Permanent(fmt.Errorf("parse message envelope: %w", err))
			}
			switch envelope.Encryption {
			case messaging.EncryptionNone:
				return next(msg)
			case messaging.EncryptionEntity:
				if envelope.Enc.Scope != persistence.EntityScopePatron {
					return nil, Permanent(fmt.Errorf("unsupported entity encryption scope %q", envelope.Enc.Scope))
				}
				aad, err := messaging.BuildAAD(msg.UUID, envelope.Type, envelope.BC)
				if err != nil {
					return nil, Permanent(fmt.Errorf("build message aad: %w", err))
				}
				plaintext, err := decryptor.DecryptEntity(
					msg.Context(),
					envelope.Enc.Scope,
					envelope.Enc.ScopeID,
					envelope.Enc.KeyVersion,
					msg.Payload,
					aad,
				)
				if err != nil {
					if errors.Is(err, encryption.ErrKeyDestroyed) {
						return nil, nil
					}
					return nil, Permanent(fmt.Errorf("decrypt entity payload: %w", err))
				}
				decrypted := msg.Copy()
				decrypted.SetContext(msg.Context())
				decrypted.Payload = plaintext
				return next(decrypted)
			default:
				return nil, Permanent(fmt.Errorf("unsupported encryption mode %q", envelope.Encryption))
			}
		}
	}
}
