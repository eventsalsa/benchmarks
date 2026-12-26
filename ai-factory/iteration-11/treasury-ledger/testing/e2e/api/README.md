# E2E API Verification (Venom)

Cross-surface API verification suite executed with [Venom](https://github.com/ovh/venom) against the isolated local Compose stack (`iter11-treasury-ledger`).

## Prerequisites

- Docker Compose stack running: `make up`
- `venom` CLI installed on host
- API server listening on `http://127.0.0.1:18200` (PostgreSQL on `127.0.0.1:18201`, NATS JetStream on `127.0.0.1:18202`, NATS monitor on `127.0.0.1:18203`)

## Usage

```bash
make e2e
```

Venom test suites (`*.yml`) will be added here alongside locked `specs/` during `eventsalsa-spec-workflow`.
