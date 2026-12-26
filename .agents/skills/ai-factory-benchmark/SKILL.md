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

2. **Live verbatim prompt & Q&A archival (`PROMPTS.md`):**
   - Every benchmark project **must** commit `ai-factory/iteration-XX/<project>/PROMPTS.md` alongside its code.
   - Follow a strict **live lifecycle** (the coordinator owns `PROMPTS.md`; builders and Oracles must not modify it):
     - **Before sending Wave 1:** Create `ai-factory/iteration-XX/<project>/PROMPTS.md` immediately after `eventsalsa init`, recording UTC date, CLI versions (`eventsalsa`, `choreo`, `venom`), exact `eventsalsa init` command, and the verbatim Wave 1 prompt. Do **not** pre-populate future wave prompts ahead of time. When Day-0 repository configuration (`eventsalsa-configure`) is run after `eventsalsa init`, record the verbatim Day-0 prompt, builder configuration questions, and verbatim confirmation live in `PROMPTS.md` before Wave 1 Phase A begins.
     - **During execution:** Append every Phase A proposal/questions and verbatim Product Owner confirmation **before** resuming Phase B; append each Oracle round verdict/summary as it completes; append the verbatim Wave 2 prompt **before** sending Wave 2 (and Wave 2 Q&A as it happens).
     - **Never** defer, backfill, or reconstruct `PROMPTS.md` post-hoc at the end of a run.
     - Note any environment/infra nudges separately (e.g., Docker/network retry or port allocation) so they are distinguishable from product prompts.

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

Run **Day-0 (`eventsalsa-configure`)**, then **Wave 1 (Greenfield)**, then **Wave 2 (Day-2 Evolution)** in the same project directory:

### Day-0 — Repository Configuration (`eventsalsa-configure`)
- Immediately after `eventsalsa init` (and before Wave 1 `eventsalsa-spec-workflow`), run the initialized `eventsalsa-configure` workflow to negotiate and verify the greenfield repository skeleton:
  - Repository layout, migration runner (e.g., `goose` or `golang-migrate` executed over a direct PostgreSQL connection) and distinct schema-per-BC isolation, `.go-arch-lint.yml`, `go.mod` `tool` pins, optional local Docker Compose dev stack, and the unmanaged `AGENTS.md` Project Profile.
- Keep Day-0 confirmation strictly at environment/policy level (zero SDK helper names or CLI verification checklists).
- Verify the minimal skeleton gate passes and live-append the Day-0 prompt, configuration questions, and verbatim confirmation to `PROMPTS.md` before starting Wave 1 Phase A.

### Phase A — Spec Negotiation (Gate 1 — Human / Product Owner)
- Aligned with `eventsalsa-spec-workflow`, the builder reads the project's initialized `AGENTS.md` and `.agents/` skills on its own, drafts `specs/` (`.choreo`, `domain.md`, optional `infra.md`, scenarios, and journeys), validates with `choreo lint -strict` and `eventsalsa check-specs`, and pauses before creating `go.mod`, contracts, migrations, or application code.
- The coordinator reviews **strictly as a product owner**:
  - Confirm or refine business rules, failure/rejection cases, security/privacy expectations, and deployment/infra constraints.
  - Do **not** suggest Go package layouts, SDK helpers, CLI flags, or `.choreo` keyword tricks.
  - Do **not** append CLI command lists, verification tool names, or gate checklists (such as `choreo verify`, `choreo diff`, `eventsalsa check-events`, `go-arch-lint`, or `testcontainers-go`) to product-owner confirmation replies — let the project's initialized `AGENTS.md` and `.agents/` skills drive verification organically.
  - Append the builder's proposal/questions and the verbatim confirmation to `PROMPTS.md` **before** resuming Phase B to explicitly approve and freeze Gate 1.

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
- After gates and Venom E2E pass, run a **two-session clean-room Oracle per round** aligned with `eventsalsa-oracle` §3, using isolated Compose project names and ports so runs never collide and granting zero builder chat history or access to prior iterations:
  - **Oracle A (Blind Acceptance Prober):** fresh read-only session restricted strictly to `AGENTS.md`, `.agents/`, `specs/`, `contracts/`, delivery entrypoints, Docker Compose, and `e2e/` (forbidden from reading `<ctx>/domain` or `<ctx>/infra`). Boots the live stack and executes black-box API, DB, broker, Venom, auth, opaque-error, concurrency, and poison-queue probes.
  - **Oracle B (Symbolic Gates & Clean-Room Semantic Fidelity Auditor):** fresh read-only session running all deterministic gates (including `go generate` idempotency on a temp copy, live PostgreSQL integration tests with trace capture, `choreo verify`, `choreo diff`, and Venom E2E) plus Spec Closure traceability, external-boundary production ownership, CQRS boundaries, anti-stacking, and whole-system `infra.md` drift audits.
- Both sessions must return `PASS` for the round to pass. If either Oracle returns `FAIL`, append the round summary to `PROMPTS.md` live, pass **only the verbatim Oracle report(s)** back to the builder (do not append coordinator SDK hints), re-run gates and Venom E2E, and spawn fresh Oracle sessions until `PASS` or a hard blocker.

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
- Forgetting to commit `PROMPTS.md`, or deferring/reconstructing `PROMPTS.md` after a run instead of creating it before Wave 1 and appending live at each handoff.
- Pasting CLI gate checklists (`choreo verify`, `eventsalsa check-events`, `go-arch-lint`, `testcontainers-go`, etc.) into Product Owner approval replies.
