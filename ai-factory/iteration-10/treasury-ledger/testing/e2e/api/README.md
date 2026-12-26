# Treasury E2E API Suite (Venom)

Runs end-to-end tests against the live containerized stack (`infra/docker-compose.yml`: PostgreSQL 16, NATS JetStream, mock provider/notification stub, `server`, and `worker`).

```bash
docker compose -p iter10-treasury-ledger -f infra/docker-compose.yml up -d --build --wait
venom run testing/e2e/api/treasury_e2e.yml
docker compose -p iter10-treasury-ledger -f infra/docker-compose.yml down -v
```
