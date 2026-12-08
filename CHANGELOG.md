# Changelog

## Unreleased

### Added
- Next.js task center integrated with the durable task API via same-origin server routes; supports task submission, listing, cancellation requests and 5-second refresh.
- Next.js control-plane shell with fixed navigation, global context bar, cluster empty state and honest disconnected module states.
- Initial M1 Go API and Temporal durable task workflow scaffold.
- Task create, query and cancellation endpoints.
- Safe blocked state when no approved infrastructure connector is configured.
- Docker Compose development topology.
- Go CI workflow with PostgreSQL 16-backed persistence integration test.
- Paginated task-list API and PostgreSQL readiness check.
- PostgreSQL schema migration ledger protected by a transaction-scoped advisory lock to serialize concurrent API/worker startup migrations.
- Initial project status, architecture and roadmap documents.

### Reliability
- Added a PostgreSQL integration test that starts four repository instances concurrently to exercise migration serialization.

### Security
- No infrastructure commands are executed by the M1 activity.
- Arbitrary shell execution and credential submission are not exposed.
