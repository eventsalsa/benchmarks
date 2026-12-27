package bootstrap

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"

	ledgermessaging "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/messaging"
	transfersmessaging "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
)

// NewSchemaDLQ returns the schema-qualified DLQ client for "transfers" or "ledger".
func NewSchemaDLQ(schema string) (*dlqpostgres.DLQ, error) {
	switch schema {
	case "transfers":
		return transfersmessaging.NewDLQ()
	case "ledger":
		return ledgermessaging.NewDLQ()
	default:
		return nil, fmt.Errorf("invalid schema %q: must be transfers or ledger", schema)
	}
}

// NewSchemaRedriver returns the NATS JetStream redriver for "transfers" or "ledger".
func NewSchemaRedriver(schema string, pub message.Publisher) (dlq.Redriver, error) {
	switch schema {
	case "transfers":
		return transfersmessaging.NewWatermillRedriver(pub), nil
	case "ledger":
		return ledgermessaging.NewWatermillRedriver(pub), nil
	default:
		return nil, fmt.Errorf("invalid schema %q: must be transfers or ledger", schema)
	}
}
