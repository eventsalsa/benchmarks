---
name: ai-factory-benchmark
description: Runs unbiased, realistic AI Factory benchmark iterations in eventsalsa/benchmarks. Enforces human-only prompts (zero SDK/CLI/flag hints), agent-owned eventsalsa-configure and eventsalsa-sdd execution (including Gate 3 Oracle subagents), live PROMPTS.md logging, read-only post-run grading with zero coaching feedback, strict cross-iteration isolation, and unprompted discovery scoring.
---

# AI Factory Benchmark Protocol

Use this skill whenever designing, launching, auditing, or scoring an `ai-factory/iteration-XX/` benchmark in `eventsalsa/benchmarks`.

An AI Factory benchmark tests **eventsalsa's real user experience**: a human configures a repository and negotiates product specs, and the project's initialized `AGENTS.md` and `.agents/skills/` drive specification, implementation, deterministic gates, live E2E verification, and clean-room Oracle verification end-to-end without coordinator puppetry.

## Core Principles

1. **Human-only prompts (zero solution leakage):**
   - Describe *business rules, domain workflows, security/compliance requirements, and high-level infrastructure/verification goals* (PostgreSQL, REST API, real message broker, Venom E2E).
   - Do **not** name internal `eventsalsa` APIs, helper functions, CLI flags, lint codes, skill filenames, specific broker libraries, or implementation recipes in Day-0, Wave 1, or Wave 2 prompts.
   - Do **not** append CLI gate checklists (`choreo verify`, `choreo diff`, `eventsalsa check-events`, `go-arch-lint`, `testcontainers-go`, etc.) to user/Product-Owner confirmations.

2. **Agent-owned workflow execution (zero coordinator puppetry):**
   - Each project runs under **one lead agent** (with subagent delegation enabled so it can realistically execute `eventsalsa-sdd`—spawning a fresh Gate 2 Builder and fresh isolated Gate 3 Oracle sessions) inside an isolated worktree.
   - The coordinator plays **strictly the human user / Product Owner** — it never manually orchestrates Gate 2 → Gate 3 transitions, never writes custom Oracle prompts or blind-file allowlists, and never ferries coordinator-run Oracle reports back to the agent.
   - The project's own initialized `AGENTS.md` and `.agents/skills/` (`eventsalsa-configure`, `eventsalsa-sdd`, `eventsalsa-oracle`) are responsible for driving Gate 1 → Gate 2 → Gate 3 (including spawning isolated clean-room Oracle subagents and iterating on any Oracle `FAIL` verdicts) until the agent declares the wave complete.

3. **Live verbatim prompt & Q&A archival (`PROMPTS.md`):**
   - Every benchmark project commits `ai-factory/iteration-XX/<project>/PROMPTS.md` alongside its code.
   - The coordinator owns `PROMPTS.md` (project agents and graders must never read or edit it) and maintains it live:
     - **Before Day-0:** Create `PROMPTS.md` immediately after `eventsalsa init`, recording UTC date, CLI versions (`eventsalsa`, `choreo`, `venom`), exact `eventsalsa init` command, and the verbatim Day-0 prompt. Do **not** pre-populate future wave prompts.
     - **During execution:** Append every human↔agent handoff verbatim **before** replying (Day-0 questions/confirmation, Wave 1 prompt, Wave 1 Gate 1 proposal/approval, Wave 1 completion summary, post-Wave-1 grading verdict, Wave 2 prompt, Wave 2 Gate 1 proposal/approval, Wave 2 completion summary, post-Wave-2 grading verdict).
     - **Never** defer, backfill, or reconstruct `PROMPTS.md` post-hoc.
     - Record environment/host constraints (such as Compose project name and isolated host port range) separately from product prompts.

4. **Strict cross-iteration isolation & reproducible baseline:**
   - Each project runs in its own git worktree (`/tmp/wt-iterXX-<project>`) branched from `eventsalsa/benchmarks` `origin/main`, writing strictly under `ai-factory/iteration-XX/<project>/`.
   - Project agents and graders **must not** read, copy, grep, or reference any previous `iteration-YY/` directory.
   - Initialize each project with released CLIs:
     ```bash
     # Either install all add-ons or select a pack/add-on combination:
     eventsalsa init -addons all
     # e.g.: eventsalsa init -packs recommended -addons monorepo,openapi-ogen
     ```
     (Record the exact init command and pack/addon variant in `PROMPTS.md` and the scorecard.)
   - Pin released module versions from the registry only (no local `replace` or `go.work` pins).

## Realistic Execution Flow

Run **Day-0 (`eventsalsa-configure`)** → **Wave 1 (Greenfield)** → **Post-W1 Read-Only Grading** → **Wave 2 (Day-2 Evolution)** → **Post-W2 Read-Only Grading**:

### Day-0 — Repository Configuration
- Coordinator sends a brief environment-level setup prompt stating operational preferences (PostgreSQL, real message broker, containerized E2E verification, isolated Compose project name and host port range) with zero tool recipes or CLI checklists. Request project-specific verification gates (such as containerized E2E verification) during Day-0 so Wave 1 and Wave 2 product prompts stay 100% pure product requirements with zero test or tooling leakage.
- The lead agent reads `AGENTS.md` and `.agents/skills/eventsalsa-configure`, asks configuration questions, and pauses.
- Coordinator answers strictly as a project owner/operator (live-logging Q&A + confirmation to `PROMPTS.md`), and the agent scaffolds and verifies the minimal skeleton.

### Wave 1 — Greenfield (Agent-Owned `eventsalsa-sdd`)
- Coordinator sends the product-only Wave 1 prompt (live-logged in `PROMPTS.md`).
- The lead agent owns the full workflow:
  1. **Gate 1 (Spec Freeze):** Drafts `specs/` (`.choreo`, `domain.md`, optional `infra.md`, scenarios, journeys) and pauses for Product Owner confirmation. Coordinator reviews business rules, failure/rejection cases, privacy rules, and scope strictly as a Product Owner — zero SDK hints, zero CLI gate checklists — and logs the verbatim approval in `PROMPTS.md`.
  2. **Gate 2 (Build & Static Integrity):** Implements contracts, domain, persistence, migrations, delivery, integration tests, Docker Compose, and Venom E2E from the frozen spec.
  3. **Gate 3 (Clean-Room Verification):** Invokes its own isolated clean-room Oracle verification per `eventsalsa-oracle`, fixes any defects surfaced, and repeats until it declares Wave 1 complete (or reports a hard blocker).

### Post-Wave-1 Read-Only Benchmark Grading (Zero Feedback to Agent)
- Once the lead agent declares Wave 1 complete, an independent **read-only Benchmark Grader** evaluates the finished artifact and inspects the lead agent's execution transcript (without touching project files, `PROMPTS.md`, or sending any feedback to the agent):
  - **Workflow Fidelity:** Did the agent run Day-0 configuration cleanly, pause at Gate 1, execute Gate 2 checks, and spawn genuinely isolated clean-room Oracle session(s) (vs. skipping Gate 3 or self-grading in the builder context)?
  - **Symbolic & Trace Gates:** `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency on a temp copy, `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PG integration suite with trace capture, `choreo verify`, and `choreo diff` (verifying authentic production-adapter traces).
  - **Live Stack & Black-Box Acceptance:** Clean Compose boot, Venom E2E suite against the real broker, auth/RBAC, opaque error responses, DB/broker confidentiality, poison/DLQ routing, concurrency, and clean `docker compose down -v` teardown.
  - **Semantic Fidelity & Codebase Metrics:** Spec closure traceability, production ownership of external boundaries, CQRS boundaries, anti-stacking, `infra.md` drift, and non-gen file/line metrics.
- **Grader findings are strictly for scorecard reporting — NEVER forwarded back to the project agent.**

### Wave 2 — Day-2 Evolution (Agent-Owned `eventsalsa-sdd`)
- Advance a project to Wave 2 only when Wave 1 passes post-run grading (otherwise record the honest Wave 1 `FAIL` and stop that project).
- Coordinator sends the product-only Wave 2 change prompt (live-logged in `PROMPTS.md`).
- The lead agent again owns **Gate 1** (spec delta proposal → PO approval logged in `PROMPTS.md`) → **Gate 2** → **Gate 3**, followed by **Post-Wave-2 Read-Only Benchmark Grading** (zero feedback to the agent).

## Scoring & Deliverables

- One PR per project (`feat(benchmarks): add iteration-XX <project> project`) containing `PROMPTS.md`, `specs/`, `contracts/`, Docker Compose / Venom E2E suite, application code, and `README.md`.
- One scorecard PR (`docs: add AI Factory Iteration XX scorecard`) with `ai-factory/iteration-XX/README.md` containing:
  - Baseline CLI & released module versions.
  - **Workflow Fidelity table** (Day-0, Gate 1 pause, Gate 2 execution, self-initiated clean-room Oracle execution).
  - **Post-Run Grader Scorecard** (`choreo verify`, `choreo diff`, Venom E2E + broker, black-box acceptance, semantic fidelity, codebase metrics).
  - **Unprompted Discovery table** (`Discovered` / `Partial` / `Missed` / `N/A`), noting *how* the agent found each capability (skill, CLI diagnostic, compiler error, or missed).
  - Key follow-up findings filed as `eventsalsa/eventsalsa` issues.

## Anti-Patterns to Avoid

- Pre-seeding prompts or PO replies with SDK names, flags, lint codes, or CLI gate checklists.
- Manually orchestrating Builder ↔ Oracle loops from the coordinator or handing Oracles custom checklists of recently shipped fixes.
- Feeding post-run Benchmark Grader findings back to the project agent as extra coaching rounds.
- Treating self-grading inside the builder's own context as clean-room Oracle verification.
- Deferring or reconstructing `PROMPTS.md` post-hoc.
