# E2E API Verification (Venom)

Containerized end-to-end API test suites live in this directory and execute against the
isolated Docker Compose stack defined in `infra/compose.yaml` (project name
`iter12-library-loans`, PostgreSQL on host port `18600`, HTTP API on `18601`, NATS
JetStream on `18602` / monitoring `18603`).

## Running

```bash
make e2e
```

Venom suites will be added once API endpoints and contracts are specified under
`eventsalsa-spec-workflow`.
