# Local Infrastructure

- `compose.yaml`: Isolated Docker Compose project (`iter11-clinic-queue`) exposing host ports strictly in `18100-18149`:
  - `18100` -> `server` HTTP (`:8080`)
  - `18101` -> `postgres` (`:5432`)
  - `18102` -> `nats` JetStream client (`:4222`)
  - `18103` -> `nats` HTTP monitoring (`:8222`)
- `Dockerfile`: Multi-stage static Linux binary build (`CGO_ENABLED=0`) for `services/backend/cmd/server`.
