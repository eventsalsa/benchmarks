# E2E API Verification (Venom)

End-to-end HTTP verification suites executed against the running Docker Compose stack (`infra/compose.yaml`, project `iter11-clinic-queue`, API on `http://127.0.0.1:18100`).

## Prerequisites

- Docker & Docker Compose v2
- `venom` CLI installed on the host (or run via `make e2e`)

## Running

```bash
make up
make e2e
make down
```
