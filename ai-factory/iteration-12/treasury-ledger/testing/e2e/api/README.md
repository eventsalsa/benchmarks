# API E2E Tests (Venom)

Cross-surface HTTP E2E suites targeting the containerized `treasury-ledger` stack (`infra/compose.yaml`, project `iter12-treasury-ledger`).

## Prerequisites

- Docker Engine with Compose v2
- `venom` CLI installed on host

## Running

```bash
make e2e
```

Default host ports (all within `18500-18549`):

- Backend HTTP: `http://127.0.0.1:18500`
- PostgreSQL: `127.0.0.1:18501`
- NATS JetStream: `nats://127.0.0.1:18502`
- NATS monitoring: `http://127.0.0.1:18503`
