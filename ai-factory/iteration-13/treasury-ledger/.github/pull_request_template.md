## Summary

<!-- Describe what changed and why. -->

## Verification

- [ ] `gofmt`, `go vet`, `go build`, `go test -race -count=1 ./...`
- [ ] `go-arch-lint check --project-path services/backend`
- [ ] `golangci-lint`, `gosec`, `govulncheck`
- [ ] `make e2e` (containerized Venom suite under isolated Compose project & `19200-19249` ports)
- [ ] Spec / event / choreography gates (when `specs/` or event contracts change)

<!--
Include choreography diff summary and visual preview ONLY when this PR modifies
.choreo specs, domain/infra flows, messaging routes, or traced integration behavior.
Omit empty choreography sections on unrelated PRs. Keep HTML/PNG/JSON diff artifacts untracked.
-->
