# Transfer Settlement Journey

1. An operator opens source and destination treasury accounts in `ledger` (`ledger.OpenAccount`).
2. An operator initiates a transfer in `transfers` (`transfers.InitiateTransfer`), persisting encrypted banking details and returning the transfer in `pending` state.
3. The external payment provider delivers a signed settlement callback to the authenticated webhook endpoint, triggering `transfers.RecordSettlement`.
4. `transfers` commits `TransferSettled` atomically and relays `transfers.integration.transfer_settled.v1` over NATS JetStream.
5. `ledger`'s `SettlementPolicy` consumes the integration contract, atomically posts the balanced double-entry `JournalEntryPosted` (updating `account_balances` and `ledger_entries` inline in the same transaction), and relays `ledger.integration.notification_requested.v1` over NATS JetStream.
6. Duplicate settlement callbacks with the same `provider_event_id` are idempotent `noop`s at both `transfers` and `ledger`, producing no duplicate ledger entries, balance mutations, or notification events.
7. Cross-context settlement-to-ledger posting SLA: under normal local operation, ledger balances reflect settlement within 2 seconds of webhook acceptance.
