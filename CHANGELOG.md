# Changelog

## Unreleased

### Kubernetes diagnostics
- Add read-only Warning event, Deployment/StatefulSet/DaemonSet and PVC discovery endpoints.
- Add deterministic diagnostic findings for NotReady nodes, failed/pending pods, restart storms, critical Warning events, unready workloads and unbound PVCs; report bounded-list truncation and redact sensitive event message fragments.

### Kubernetes UI
- Add the initial Kubernetes operations page with tenant cluster registration/list/disable, live cluster summary, node/pod tables, bounded list indicators and explicit disconnected/error states.
- Connect the fixed Kubernetes navigation item to the live page.

### Kubernetes
- Add tenant-scoped Kubernetes cluster registry storing credential references only.
- Add read-only HTTPS REST adapter for cluster version, nodes, namespaces and pods with CA validation, tenant-hashed owner-only secret bundles, bounded responses and explicit truncation flags.
- Add ops_viewer/ops_operator/ops_admin read permissions and ops_admin-only cluster registration/disable operations; no Kubernetes write API is exposed.

### Added
- Next.js task center integrated with the durable task API via same-origin server routes; supports task submission, listing, cancellation requests and 5-second refresh.
- Next.js control-plane shell with fixed navigation, global context bar, cluster empty state and explicit disconnected module states.
- Initial M1 Go API and Temporal durable task workflow scaffold.
- Task create, query and cancellation endpoints.
- Safe blocked state when no approved infrastructure connector is configured.
- Docker Compose development topology and GitHub Actions workflows.
- Paginated task-list API and PostgreSQL readiness check.
- PostgreSQL schema migration ledger protected by a transaction-scoped advisory lock to serialize concurrent API/worker startup migrations.
- OIDC middleware validates issuer, token signature and audience, then extracts subject, required tenant_id and roles.
- Explicit development-only local identity mode; production OIDC mode requires issuer and audience.

### Audit verification
- Add tenant-scoped audit export and streaming SHA-256 chain verification APIs.
- Persist exact canonical event payloads for new events; report historical events without canonical payload as unverifiable instead of claiming full verification.

### Policy and ABAC
- Add tenant-scoped ABAC evaluation with role/project/environment/cluster/resource/label selectors, explicit-deny precedence and default-deny behavior.
- Add ops_admin-only policy create/list/disable APIs, immutable rule persistence and an explicitly advisory preview endpoint.

### Approval
- Add tenant-scoped change approval request/list/decision APIs with L2 default classification, separate requester/approver roles, self-approval prevention and 30-minute expiry.
- Add admin-only revocation via a separate append-only ledger; original approval decisions remain immutable.
- Hash immutable task intent at creation, bind approval records to the SHA-256 digest and recheck it transactionally before decisions.
- Add deterministic L0–L3 risk classification; L3 requires trusted allowlist, rollback and single-resource scope checks and never enables execution.
- Approval decisions are recorded only; no infrastructure execution is enabled.

### Authorization
- Add deny-by-default role-to-action policy for task read/list, create, cancellation and health access.
- Enforce tenant attribute matching in authorization and preserve tenant-scoped repository predicates; add role matrix and API denial tests.
- Add fail-closed request audit middleware, per-tenant SHA-256 hash-chained PostgreSQL audit records and append-only database trigger; test hash linkage, denied requests and audit outage behavior.

### Tenant isolation
- Add migration 002 to attach tenant ownership and creator subject to tasks and tenant IDs to task events; legacy rows are isolated under `legacy-unscoped`.
- Require tenant scope for task create/list/get/cancel and workflow activity persistence; add cross-tenant isolation integration assertions.

### Reliability
- Added PostgreSQL lifecycle integration coverage and four-starter concurrent migration test.
- Persist Temporal dev-server SQLite state in a named volume and extend Compose E2E to restart Temporal while a workflow is queued, then verify it resumes.
- Compose E2E verifies queued work resumes after worker outage, persistence survives API restart and task center remains available.

### Security
- Strict JSON decoding, bounded request payloads, parameter limits and recursive credential-like parameter key rejection.
- Baseline response security headers.
- No infrastructure commands are executed by the M1 activity.
- OIDC tenant claim extraction is enforced as the source of tenant scope for task APIs and workflow persistence; baseline RBAC, tenant-scoped ABAC management and tamper-evident audit intent/outcome records are implemented.
- Arbitrary shell execution and credential submission are not exposed.
- Change approval does not execute changes; a resource-aware policy engine and isolated executor remain mandatory.
