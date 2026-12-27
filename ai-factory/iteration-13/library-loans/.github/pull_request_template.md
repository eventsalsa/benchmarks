## Summary

<!-- Briefly describe what changed and why. -->

## Verification

- [ ] `make check` (`gofmt`, `go vet`, `go build`, `go test -race`, `go-arch-lint`, `buf lint`, `eventsalsa check-specs`)
- [ ] `make lint` (`golangci-lint`) & `make security` (`gosec`, `govulncheck`)
- [ ] `make test-integration` (real PostgreSQL + `CHOREO_TRACE_OUT` when `integration_test/` exists)
- [ ] `make test-e2e` (containerized Venom E2E suite when `testing/e2e/venom/*.yml` exists)

<!--
Include the Choreography section below ONLY when this PR modifies `.choreo` specs,
domain/infra flows, messaging routes, or traced integration behavior.
Omit empty sections on unrelated PRs. Keep HTML/PNG/JSON diff artifacts untracked.
-->

## Choreography Diff (include only when relevant)

- Base / Head trace command:
- `choreo check -diff <diff.json>` result:
- Summary (`choreo diff -md-out`):
- Preview screenshot (hosted URL, visually verified after layout settles):
