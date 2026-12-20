# OPS AGENT 4.0 — Project Status

Last updated: 2026-12-09

## Repository baseline
- Repository: hongroot/opscopilot
- Default branch: main
- M1 foundation is merged to main; current active development is M7 Kubernetes read-only integration and UI.

## Current milestone

### M1 — Unified task foundation and durable execution
Status: IN_PROGRESS

Implemented on `feat/m1-durable-task-foundation`:
- Go HTTP API, Temporal workflow and worker bootstrap.
- Task submission, state query, cancellation and paginated listing.
- Next.js task center with create/list/cancel and five-second refresh through same-origin API routing.
- PostgreSQL task projection and append-only task event timeline.
- Transaction-scoped PostgreSQL advisory lock and migration ledger to serialize concurrent API/worker schema initialization.
- Worker activity persists running and terminal task states.
- Strict JSON decoding, request-size and parameter limits, recursive credential-like key rejection, pagination validation and baseline security headers.
- Safe blocked result when no approved connector/executor exists; no infrastructure mutation is performed.
- Docker Compose development topology and CI workflows.
- OIDC authentication middleware using issuer discovery, signature/issuer validation and audience verification via the OIDC verifier.
- Required `tenant_id` claim extraction and subject/roles propagation into a request principal.
- Explicit `AUTH_MODE=development` local identity for Compose only; unknown or unset modes fail closed. Production mode requires OIDC issuer and audience configuration.

Implemented in the current tenant-isolation slice:
- Tenant ID and creator subject are persisted with each task; task events carry tenant ID.
- Task create/list/get/cancel and worker activity updates require and apply tenant scope; cross-tenant reads and writes return not-found.
- Existing pre-tenant records are explicitly backfilled into the isolated `legacy-unscoped` tenant rather than exposed to authenticated tenants.
- RBAC role-to-action authorization is enforced for health, task create, task read/list and task cancellation; unknown/missing roles are denied.
- API requests are fail-closed on audit-ledger write failure; tenant-scoped audit entries record request attempts and outcomes.
- Audit events are serialized per tenant, SHA-256 hash-chained and protected by a PostgreSQL trigger against UPDATE/DELETE.
- Fine-grained ABAC rules support tenant, role, project, environment, cluster, resource kind/name and required resource-label selectors. Explicit deny overrides allow; allow rules are prioritized; no match defaults to deny.
- Policy administration (ops_admin only) supports create/list/disable; rule definitions are immutable and disabled rules are retained. Policy preview is marked advisory-only because resource attributes are caller-supplied, and is never an execution authorization.

Not yet implemented:
- Trusted inventory-backed execution-time ABAC, connector-resolved execution-plan digest binding and verified L3 allowlist enforcement.
- External WORM archival, retention policy, external trust anchors and key separation.
- Production-grade Temporal cluster persistence/HA, backup/restore and deployment hardening; Compose SQLite persistence is development-only.
- Live Kubernetes credential provisioning and acceptance against a real cluster; broader K8s resources, events/metrics correlation and multi-cluster diagnostics.
- Cloud provider connectors, GPU/DCGM, CSI/storage, Volcano and isolated execution adapters.
## Current M7 slice
Status: IN_PROGRESS
- PR #9 merged: tenant-scoped read-only Kubernetes REST connector, credential-reference registry and API; Go CI and Compose E2E passed.
- PR #10 merged: Next.js Kubernetes operations page consumes the live read-only APIs.
- M7 diagnostics branch in progress: events, workloads, PVCs, deterministic findings and PodScheduled/Unschedulable evidence; latest Go CI and Compose E2E passed before the current incremental commits.

## Verification
- PR #8 adds persistent Temporal dev-server SQLite state and a queued-workflow server-restart E2E; final-head Go CI and Compose E2E passed.
- PR #9 adds the tenant-scoped read-only Kubernetes connector; final-head Go CI and Compose E2E passed.
- PR #10 adds the Kubernetes operations page; merged to main.
- M7 diagnostics incremental checks: Go CI and Compose E2E passed at commit `4304c84`; additional scheduling evidence and UI commits are awaiting the next CI run.
- PR #7 adds approval revocation and canonical-payload audit verification/export; Go CI and Compose E2E passed on its final head.
- Compose development mode is explicitly set in docker-compose.yml; it is not suitable for production exposure.

## Truth labels
- REAL: API, Temporal integration, PostgreSQL persistence, task UI, OIDC middleware, tenant-scoped Kubernetes registry and read-only connector, Kubernetes operations page, events/workloads/PVC read APIs and deterministic diagnostics. No live cluster credentials are provisioned.
- DEVELOPMENT ONLY: fixed local developer principal when AUTH_MODE=development.
- DISCONNECTED: no Kubernetes credential bundles or cloud credentials are provisioned; the K8s connector is available but has no live cluster configured.
- TODO: trusted inventory-backed execution-time policy enforcement and execution-plan digest binding; external WORM archival/retention and trust anchors; production Temporal HA/backup; live Kubernetes acceptance; Services/Ingress/HPA/PDB analyzers; Prometheus/log/trace correlation; GPU/DCGM, CSI and Volcano adapters.
- REAL: tenant-scoped change approval APIs bind decisions to immutable SHA-256 task-intent digests; independent approver role, expiry, L2 classification and admin-only append-only revocation are enforced. Approval does not execute changes.
- REAL: admin-only audit export and hash-chain verification APIs; new audit events persist canonical hash payloads. Legacy events without canonical payload are reported as unverifiable, not falsely marked valid.
- DEVELOPMENT ONLY: Temporal dev server uses a persistent SQLite file volume so workflow history survives a container restart; this is not a production Temporal deployment.
- SIMULATED: no live infrastructure metrics or cloud state are presented as real.

## Next actions
1. Bind policy evaluation to connector-verified inventory and canonical execution-plan digests; add L3 allowlist registry and pre-execution policy revalidation.
2. Add external WORM archival, retention policy, key separation and independently held audit trust anchors.
3. Bind approval to the connector-resolved execution-plan/resource digest; revalidate policy immediately before execution and keep writes blocked until then.
4. Replace development Temporal SQLite with a production-supported Temporal deployment and validate HA, persistence, backups and recovery.
5. Provision a real tenant-scoped Kubernetes read-only credential bundle and validate against a live cluster; expand resource/event diagnostics and add cloud/GPU/storage/Volcano connectors.
