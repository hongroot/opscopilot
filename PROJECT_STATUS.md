# OPS AGENT 4.0 — Project Status

Last updated: 2026-12-09

## Repository baseline

- Repository: hongroot/opscopilot
- Default branch: main
- Initial repository inspection found only README.md and MASTER_DEVELOPMENT_PROMPT.md.
- No pre-existing application source, UI, database schema, or service implementation was present at inspection time. Initial code and UI scaffolding are now being established on the M1 feature branch.
- The UI screenshot discussed in chat is not part of the repository and could not be inspected as source code.

## Current milestone

### M1 — Unified task foundation and durable execution

Status: IN_PROGRESS

Implemented in branch `feat/m1-durable-task-foundation`:
- Go HTTP API bootstrap.
- Temporal workflow and worker bootstrap.
- Task submission, state query, cancellation, and paginated list endpoints.
- Next.js task center connected through a same-origin API rewrite; create/list/cancel and five-second status refresh.
- Cancellation handling persists a terminal `cancelled` state using a disconnected Temporal context.
- Nested credential-like parameter keys and oversized task parameter payloads are rejected.
- Strict JSON decoding rejects trailing JSON values; malformed pagination is rejected rather than silently defaulted.
- API responses set `nosniff`, `no-store`, `no-referrer`, and frame-denial headers.
- PostgreSQL task projection with migration-managed schema and append-only task event history.
- Schema migrations are serialized across API and worker startup using a PostgreSQL advisory transaction lock and a migration ledger.
- Worker activity updates task lifecycle state in PostgreSQL; API reads persisted state after workflow completion.
- Rejects credential-like task parameter keys to keep secrets out of workflow payloads.
- Input validation and explicit safe-blocked behavior when no infrastructure connector/executor exists.
- Docker Compose development topology.
- Go CI workflow and basic unit tests.

Not yet implemented:
- Authentication-bound audit identity, tenant isolation and tamper-evident audit retention.
- Authentication, tenant isolation, RBAC/ABAC and policy engine.
- Human approval workflow.
- Real cloud/Kubernetes connectors and execution adapters.
- Next.js control-plane shell with the fixed nine navigation areas; task center is API-connected, while the other infrastructure/AI modules remain placeholders.
- Temporal in-process workflow test suite verifies registered activity execution and PostgreSQL projection updates; real Temporal server restart/recovery test remains pending.
- Compose E2E exposed a race where API and worker attempted the initial PostgreSQL DDL concurrently. Advisory-lock migration serialization and a four-starter concurrency integration test are now committed; E2E rerun is pending.
- Production-grade Temporal persistence and deployment configuration.

## Verification

- GitHub Actions Go CI passed: dependency resolution, `go test ./...`, and `go build ./cmd/opscopilot`.
- GitHub Actions Web CI passed for the task-center implementation and production build.
- Go CI and Web CI passed on commit `0ca3dbd`.
- Compose E2E on `0ca3dbd` failed during simultaneous API/worker database initialization; the failure is understood and a migration-lock fix is committed on top. New CI verification is pending.
- PostgreSQL task persistence integration test is configured to run in GitHub Actions against PostgreSQL 16.
- Docker Compose stack includes PostgreSQL, Temporal development server, Go API, Worker and Next.js web. The actual multi-container runtime/restart verification remains pending.

## Truth labels

- REAL: Go API and Temporal integration code exists in this branch; runtime verification is pending.
- DISCONNECTED: No cloud/Kubernetes connector credentials or endpoints are configured.
- TODO: Items listed above as not yet implemented.
- SIMULATED: None intentionally presented as live infrastructure data.

## Next actions

1. Verify the concurrent migration-lock fix with Go CI and Compose E2E.
2. Add authentication-bound tenant identity and audit attribution.
3. Add authentication and tenant boundary before exposing the API beyond a trusted development network.
4. Add approval/policy lifecycle before any production write execution.
5. Implement OIDC authentication, request identity propagation and tenant-scoped repository access.
