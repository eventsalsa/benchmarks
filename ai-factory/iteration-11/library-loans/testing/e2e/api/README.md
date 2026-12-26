# E2E API Verification Suite (Venom)

Containerized end-to-end API tests executed with `venom` against the local Docker Compose stack (`iter11-library-loans`).

## Prerequisites

- Docker Engine & Docker Compose v2+
- `venom` installed on `PATH` (or run via container)

## Host Port Allocation (`18300-18349`)

| Service | Host Port | Container Port | Notes |
| :--- | :--- | :--- | :--- |
| PostgreSQL | `18300` | `5432` | Avoids host `5432` conflict |
| NATS JetStream client | `18301` | `4222` | Broker client port |
| NATS JetStream monitoring | `18302` | `8222` | `/healthz` and JetStream stats |
| Backend HTTP API (`server`) | `18310` | `8080` | REST entrypoint |

## Usage

```bash
make up     # Start Compose stack (iter11-library-loans) and wait for healthchecks
make e2e    # Run Venom API suite against http://127.0.0.1:18310
make down   # Stop Compose stack and remove volumes
```
