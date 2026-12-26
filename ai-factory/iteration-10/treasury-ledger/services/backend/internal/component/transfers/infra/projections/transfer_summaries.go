package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// NewTransferSummariesProjection returns the inline synchronous projection updating
// transfers.transfer_summaries inside the same write transaction as each Transfer event.
func NewTransferSummariesProjection(
	codec *persistence.Codec[persistence.CryptoDep],
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
	bidxHasher *hash.HMACHasher,
) cqrspostgres.Projection {
	return cqrspostgres.ProjectionFunc(func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
		sessions := persistence.NewSessionCache(env, keyStore)
		defer sessions.Close()
		dep := persistence.CryptoDep{DB: tx, Sessions: sessions}

		decoded, err := codec.Decode(ctx, dep, pe)
		if err != nil {
			return fmt.Errorf("transfer_summaries decode %s: %w", pe.EventType, err)
		}

		switch ev := decoded.(type) {
		case eventsv1.TransferInitiated:
			key, err := keyStore.GetActiveKey(ctx, tx, persistence.BankingKeyScope, ev.TransferID.String())
			if err != nil {
				return fmt.Errorf("transfer_summaries get active key: %w", err)
			}
			encName, err := env.Encrypt(ctx, key, []byte(ev.BeneficiaryName), []byte("summary:"+ev.TransferID.String()+":beneficiary_name"))
			if err != nil {
				return fmt.Errorf("transfer_summaries encrypt name: %w", err)
			}
			encAcct, err := env.Encrypt(ctx, key, []byte(ev.BeneficiaryAccountNumber), []byte("summary:"+ev.TransferID.String()+":beneficiary_account_number"))
			if err != nil {
				return fmt.Errorf("transfer_summaries encrypt account: %w", err)
			}
			encRoute, err := env.Encrypt(ctx, key, []byte(ev.BeneficiaryRoutingNumber), []byte("summary:"+ev.TransferID.String()+":beneficiary_routing_number"))
			if err != nil {
				return fmt.Errorf("transfer_summaries encrypt routing: %w", err)
			}
			var bidx *string
			canon := persistence.CanonicalizeAccountNumber(ev.BeneficiaryAccountNumber)
			if canon != "" {
				digest := bidxHasher.Hash(canon)
				bidx = &digest
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO transfers.transfer_summaries (
					transfer_id, customer_id, source_account_id, destination_account_id,
					amount_minor, currency, status, account_number_bidx,
					beneficiary_name_enc, beneficiary_account_number_enc, beneficiary_routing_number_enc,
					banking_details_erased, settlement_notified, version, initiated_at, updated_at
				) VALUES ($1,$2,$3,$4,$5,$6,'initiated',$7,$8,$9,$10,FALSE,FALSE,$11,$12,$12)
				ON CONFLICT (transfer_id) DO NOTHING
			`,
				ev.TransferID.String(), ev.CustomerID.String(), ev.SourceAccountID, ev.DestinationAccountID,
				ev.AmountMinor, ev.Currency, bidx, encName, encAcct, encRoute,
				pe.StreamVersion, ev.InitiatedAt.UTC(),
			)
			return err

		case eventsv1.TransferSubmitted:
			_, err := tx.Exec(ctx, `
				UPDATE transfers.transfer_summaries
				SET status = 'submitted', provider_reference = $2, submitted_at = $3, updated_at = $3, version = $4
				WHERE transfer_id = $1 AND version < $4
			`, ev.TransferID.String(), ev.ProviderReference, ev.SubmittedAt.UTC(), pe.StreamVersion)
			return err

		case eventsv2.TransferSettled:
			_, err := tx.Exec(ctx, `
				UPDATE transfers.transfer_summaries
				SET status = 'settled', provider_reference = $2, settled_at = $3, updated_at = $3, version = $4
				WHERE transfer_id = $1 AND version < $4
			`, ev.TransferID.String(), ev.ProviderReference, ev.SettledAt.UTC(), pe.StreamVersion)
			return err

		case eventsv1.TransferFailed:
			_, err := tx.Exec(ctx, `
				UPDATE transfers.transfer_summaries
				SET status = 'failed', failure_reason = $2, failed_at = $3, updated_at = $3, version = $4
				WHERE transfer_id = $1 AND version < $4
			`, ev.TransferID.String(), ev.Reason, ev.FailedAt.UTC(), pe.StreamVersion)
			return err

		case eventsv1.TransferCancelled:
			_, err := tx.Exec(ctx, `
				UPDATE transfers.transfer_summaries
				SET status = 'cancelled', cancel_reason = $2, cancelled_at = $3, updated_at = $3, version = $4
				WHERE transfer_id = $1 AND version < $4
			`, ev.TransferID.String(), ev.Reason, ev.CancelledAt.UTC(), pe.StreamVersion)
			return err

		case eventsv1.TransferBankingDetailsErased:
			_, err := tx.Exec(ctx, `
				UPDATE transfers.transfer_summaries
				SET account_number_bidx = NULL,
				    beneficiary_name_enc = NULL,
				    beneficiary_account_number_enc = NULL,
				    beneficiary_routing_number_enc = NULL,
				    banking_details_erased = TRUE,
				    erased_at = $2,
				    updated_at = $2,
				    version = $3
				WHERE transfer_id = $1 AND version < $3
			`, ev.TransferID.String(), ev.ErasedAt.UTC(), pe.StreamVersion)
			return err

		case eventsv1.TransferNotificationDispatched:
			_, err := tx.Exec(ctx, `
				UPDATE transfers.transfer_summaries
				SET settlement_notified = CASE WHEN $2 = 'transfer_settled' THEN TRUE ELSE settlement_notified END,
				    updated_at = $3,
				    version = $4
				WHERE transfer_id = $1 AND version < $4
			`, ev.TransferID.String(), ev.NotificationKind, ev.DispatchedAt.UTC(), pe.StreamVersion)
			return err

		default:
			return nil
		}
	})
}
