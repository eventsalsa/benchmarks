## Summary

<!-- Briefly describe what changed and why. -->

## Verification

- [ ] `make check` (`fmt`, `vet`, `lint`, `arch`, `build`, `test`, `security`, `buf-lint`, `check-specs`, `check-events`)
- [ ] `make test-integration` (when real PostgreSQL integration suites exist)
- [ ] `make test-e2e` (containerized Venom suite against PostgreSQL + NATS JetStream)

<!--
Include the Choreography Diff section below ONLY when this PR modifies .choreo specs,
domain/infra flows, messaging routes, or traced integration behavior. Omit it on unrelated PRs.

## Choreography Diff

- Summary: (paste Markdown summary from `choreo diff -md-out ...`)
- Visual preview: (attach hosted PNG inspected at desktop resolution; do not commit HTML/PNG/JSON artifacts)
- `choreo check -diff <diff.json>`: passed
-->
