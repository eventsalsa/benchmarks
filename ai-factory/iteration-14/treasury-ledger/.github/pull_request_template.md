## Summary

<!-- Briefly describe what changed and why. -->

## Verification

- [ ] `make check` (`gofmt`, `vet`, `lint`, `go-arch-lint`, `buf lint`, `specs-check`, `choreo-check`, `test -race`, `gosec`, `govulncheck`, `build`)
- [ ] `make test-integration` (when PostgreSQL adapters, migrations, or traced flows are affected)
- [ ] `make test-e2e` (isolated containerized Compose + Venom verification)

## Choreography Diff & Preview

<!-- Include ONLY when this PR modifies .choreo specs, domain/infra flows, messaging routes, or traced integration behavior. Delete this section on unrelated PRs. -->

- `choreo verify` / `choreo diff -base ... -head ...` / `choreo check -diff`:
- Summary markdown & visually inspected diff preview screenshot (hosted; do not commit raw HTML/PNG/JSON diff artifacts):
