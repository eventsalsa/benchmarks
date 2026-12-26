---
name: ai-factory-benchmark
description: Runs unbiased, reproducible AI Factory benchmark iterations in eventsalsa/benchmarks. Enforces product-only prompts (no SDK/CLI/flag hints), verbatim PROMPTS.md logging, two-phase spec negotiation, live real-broker Venom E2E API verification, Oracle-driven execution, strict cross-iteration isolation, and unprompted discovery scoring.
---

# AI Factory Benchmark Protocol

Use this skill whenever designing, launching, auditing, or scoring an `ai-factory/iteration-XX/` benchmark in `eventsalsa/benchmarks`.

The goal of an AI Factory benchmark is to test **eventsalsa's real promise**: a user negotiates and pins a spec with an agent, and the initialized `eventsalsa` skills, tooling, and deterministic gates drive the implementation to completion with an independent Oracle loop. It is **not** a test of whether a builder obeys a pre-baked SDK cheat sheet.

## Core Principles

1. **Product-only prompts (zero solution leakage):**
   - Describe *business rules, domain workflows, security/compliance requirements, and high-level infrastructure/verification choices* (e.g., PostgreSQL, REST API, event-sourced vs. state-based, live PostgreSQL integration tests, and a Venom E2E API test suite against a running stack with a real message broker).
   - Do **not** name internal `eventsalsa` APIs, helper functions, CLI flags, lint codes, skill filenames, specific broker libraries, or implementation recipes in Wave 1 or Wave 2 prompts (for example: no `eventmap-gen -upcast`, `trace.WithPolicy`, `context.WithoutCancel`, `SealedPayload`, `envelope.Seal`, `IsDestroyed`, `TxReactor`, `CHOREO105`, or `on ... when`).
   - If a builder fails to discover a newer capability on its own, **do not coach them toward it**. That miss is primary benchmark signal that skills, diagnostics, or docs need improvement.

2. **Verbatim prompt & Q&A archival (`PROMPTS.md`):**
   - Every benchmark project **must** commit `ai-factory/iteration-XX/<project>/PROMPTS.md` alongside its code.
   - Record:
     - Date, CLI versions (`eventsalsa version`, `choreo version`), and exact `eventsalsa init` command.
     - Verbatim Wave 1 prompt.
     - Every spec-negotiation question from the builder and the coordinator's verbatim product-owner answer (plus confirmation that the spec was pinned).
     - Verbatim Wave 2 evolution prompt (and any Wave 2 Q&A).
     - Note any environment/infra nudges separately (e.g., Docker/network retry) so they are distinguishable from product prompts.

3. **Strict cross-iteration isolation:**
   - Each project runs in its own git worktree (`/tmp/wt-iterXX-<project>`) branched from `eventsalsa/benchmarks` `origin/main`, writing strictly under `ai-factory/iteration-XX/<project>/`.
   - Builders and Oracles **must not** read, copy, grep, or reference any previous `iteration-YY/` directory.

4. **Reproducible baseline initialization:**
   - Initialize each project using the latest installed released CLIs:
     ```bash
     eventsalsa init -packs recommended -addons monorepo,openapi-ogen
     ```
     (Adjust packs/addons only when explicitly testing a pack/addon variant, and record the exact command in `PROMPTS.md` and the iteration scorecard.)
   - Pin released module versions from the registry (no local `replace` or `go.work` pins).

## Two-Phase Execution Loop

Run **Wave 1 (Greenfield)**, then **Wave 2 (Day-2 Evolution)** in the same project directory:

### Phase A — Spec Negotiation (Gate 1 — Human / Product Owner)
- Aligned with `eventsalsa-spec-workflow`, the builder reads the project's initialized `AGENTS.md` and `.agents/` skills on its own, drafts `specs/` (`.choreo`, `domain.md`, optional `infra.md`, scenarios, and journeys), validates with `choreo lint -strict` and `eventsalsa check-specs`, and pauses before creating `go.mod`, contracts, migrations, or application code.
- The coordinator reviews **strictly as a product owner**:
  - Confirm or refine business rules, failure/rejection cases, security/privacy expectations, and deployment/infra constraints.
  - Do **not** suggest Go package layouts, SDK helpers, CLI flags, or `.choreo` keyword tricks.
  - Log every Q&A exchange verbatim in `PROMPTS.md`, then explicitly approve and freeze Gate 1.

### Phase B — Spec-Driven Build & Independent Oracle Loop (Gate 2 & Gate 3)
- The builder implements from the pinned spec and runs the deterministic gates:
  - `gofmt`, `go vet`, `go vet -tags=integration`
  - `go generate` idempotency
  - `go test -race ./...`
  - `go-arch-lint check`
  - `buf lint`
  - `eventsalsa check-specs`, `eventsalsa check-events`
  - `choreo lint -strict`
  - Live PostgreSQL integration suite (`testcontainers-go`) with trace capture
  - `choreo verify`
  - `choreo diff -base ./specs -head <trace>` (target: `+0 / -0 / ~0`)
- **Live E2E API Suite (`venom`):**
  - Run the compiled or containerized application stack alongside PostgreSQL, a real message broker (e.g., via Docker Compose with project-isolated names and ports), and local mock external endpoints where applicable.
  - Execute a committed Venom E2E test suite (`venom run`) covering API happy paths, authentication and opaque error responses, asynchronous cross-context flows over the real broker, and Day-2 evolution regressions.
  - Tear down the stack cleanly after execution (`docker compose down -v`).
- After gates and Venom E2E pass, spawn a **fresh, read-only Oracle** with:
  - Access only to `ai-factory/iteration-XX/<project>/` (no prior iterations, no builder chat history).
  - No custom leaked feature checklist — instruct it to audit strictly using the project's own `AGENTS.md`, `.agents/` skills, pinned specs/contracts, and test/E2E evidence (covering Spec Closure traceability, blind acceptance probes, semantic fidelity, and whole-system `infra.md` drift).
- If the Oracle returns `FAIL`, pass **only the Oracle's own report** back to the builder (do not append coordinator SDK hints), re-run gates and Venom E2E, and invoke a **fresh** Oracle until `PASS` or a hard blocker.

## Scoring & Deliverables

- One PR per project (`feat(benchmarks): add iteration-XX <project> project`) containing `PROMPTS.md`, `specs/`, `contracts/`, Docker Compose / Venom E2E suite, application code, and `README.md`.
- One scorecard PR (`docs: add AI Factory Iteration XX scorecard`) with `ai-factory/iteration-XX/README.md` containing:
  - Baseline CLI & released module versions.
  - Standard scorecard table (`choreo verify`, `choreo diff`, **Venom E2E (`W1 / W2`) + Broker**, Oracle W1 → W2, file count / max prod file size, and run metrics).
  - **Unprompted Discovery table:** track each recently released capability under evaluation as `Discovered` / `Partial` / `Missed` / `N/A`, noting *how* the builder found it (skill, CLI diagnostic, compiler error, or missed entirely).
  - Key follow-up findings fed back into `eventsalsa/eventsalsa` issues/skills.

## Anti-Patterns to Avoid

- Pre-seeding Wave 1/2 prompts with target helper names, flags, or lint codes you just shipped.
- Coaching a stuck builder with the answer instead of recording the gap as a benchmark finding.
- Reusing the same Oracle instance across review rounds or handing it a custom cheat sheet of expected implementation details.
- Forgetting to commit `PROMPTS.md` (an iteration without saved prompts cannot be audited for bias).
