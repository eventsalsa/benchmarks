# API End-to-End Tests (`venom`)

Containerized E2E API verification suites using [Venom](https://github.com/ovh/venom) run against the isolated `iter12-clinic-queue` Docker Compose stack (`infra/docker/compose.yaml`).

## Local Ports (`18400-18449`)

- Backend HTTP API: `http://127.0.0.1:18400`
- PostgreSQL: `127.0.0.1:18432`
- NATS JetStream client: `127.0.0.1:18422`
- NATS JetStream monitor: `http://127.0.0.1:18423`

## Running

```bash
make up          # Start PostgreSQL and NATS JetStream (iter12-clinic-queue)
make migrate-up  # Apply global goose SQL migrations
make e2e-api     # Run Venom API suites under testing/e2e/api/
make down        # Stop Compose stack (preserves volumes)
```

Suites (`*.yml` / `*.yaml`) will be added alongside API endpoints during `eventsalsa-spec-workflow` and implementation.
