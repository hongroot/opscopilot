# Changelog

## Unreleased

### Added
- Next.js task center integrated with the durable task API via same-origin server routes; supports task submission, listing, cancellation requests and 5-second refresh.
- Next.js control-plane shell with fixed navigation, global context bar, cluster empty state and explicit disconnected module states.
- Initial M1 Go API and Temporal durable task workflow scaffold.
- Task create, query and cancellation endpoints.
- Safe blocked state when no approved infrastructure connector is configured.
- Docker Compose development topology and GitHub Actions workflows.
- Paginated task-list API and PostgreSQL readiness check.
- PostgreSQL schema migration ledger protected by a transaction-scoped advisory lock to serialize concurrent API/worker startup migrations.
- Initial project status, architecture and roadmap documents.

### Reliability
- Added PostgreSQL lifecycle integration coverage.
- Added a four-starter concurrent repository initialization test for migration serialization.
- Compose E2E now verifies a queued workflow resumes after worker outage, task persistence survives API restart, and the web task center remains available.

### Security
- Strict JSON decoding, bounded request payloads, parameter limits and recursive credential-like parameter key rejection.
- Baseline response security headers.
- No infrastructure commands are executed by the M1 activity.
- Arbitrary shell execution and credential submission are not exposed.
- Authentication, tenant isolation, authorization and approval remain required before exposing the control plane or enabling production writes.
