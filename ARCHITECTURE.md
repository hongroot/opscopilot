# OPS AGENT 4.0 — Architecture

## Current implementation slice (M1)

The Next.js web shell is under `web/`. It establishes the fixed nine-area navigation, global context selectors, enterprise layout and explicit empty/unconnected states. The 云端任务中心 is connected to the Go task API through a same-origin Next.js rewrite; it supports task creation, listing, status polling and cancellation. A tenant-scoped Kubernetes read-only REST connector is implemented. Cluster metadata stores only a credential reference; secret bundles are mounted under a tenant-hashed directory and never stored in PostgreSQL. When a bundle is absent, the module returns an explicit disconnected/unavailable state. Cloud connectors and write-capable adapters remain disconnected.

```
Client
  |
  v
Go HTTP API
  |  POST /api/v1/tasks
  |  GET  /api/v1/tasks/{id}
  |  POST /api/v1/tasks/{id}/cancel
  v
PostgreSQL tenant-scoped task projection + append-only tenant-tagged task event timeline
  ^                 |
  |                 v
Go HTTP API <--- Temporal Workflow Service
                    |
                    v
opscopilot-tasks queue
  |
  v
Go Temporal Worker
  |
  v
Safe task activity (blocked until an approved connector is configured)
```

Temporal is the durable workflow authority for this initial slice. The Compose development server persists its SQLite state to a named volume and the E2E test restarts the server while a workflow is queued. This validates dev-server recovery only; production requires a supported Temporal deployment with durable persistence, HA, backup and restore. The task center calls the Go API through Next.js same-origin route handlers, avoiding browser CORS coupling. The API does not execute infrastructure commands. Every task API request derives tenant, subject and roles from the verified OIDC principal; role-to-action authorization denies unknown roles by default, and repository reads and writes include tenant_id in their predicates. Tenant identity is enforced in RBAC authorization and tenant-scoped repositories. Project/environment/cluster/resource ABAC rules are now stored and evaluated, but the public preview is advisory-only because resource attributes are not yet sourced from trusted inventory. Workflow inputs carry the verified tenant scope so worker activities cannot fall back to global task updates. Existing rows are isolated under a legacy-only tenant during migration. The M1 activity intentionally returns a blocked state with an explicit explanation. Change tasks can now enter a durable two-person approval workflow (requester and independent approver, L2 default, 30-minute expiry). Task intent is hashed at creation; the approval stores that digest and the decision path rechecks it transactionally. Approval is recorded but never triggers execution. Connector-generated execution plans, trusted resource policy enforcement and isolated executors remain unimplemented.

## Target architecture

- Web: Next.js / React / TypeScript / PWA.
- API/control plane: Go REST API, WebSocket/SSE.
- Agent runtime: Python / LangGraph.
- Durable workflows: Temporal.
- Data: PostgreSQL, Redis, pgvector, OpenSearch.
- Telemetry: Prometheus, Thanos/Mimir, Grafana, Loki, Tempo, OpenTelemetry.
- Infrastructure adapters: cloud APIs, Kubernetes read-only REST, GPU/DCGM, CSI/storage, Volcano.
- Trust boundary: OIDC, RBAC/ABAC, Vault/KMS, mTLS, policy engine, approval, sandboxed execution.
- Agent connectivity: MCP Gateway and A2A Federation.
- Memory and evolution: four-tier memory, compression, signed Skill Registry, evaluation and controlled promotion.

## Kubernetes connector boundary

The first Kubernetes adapter exposes only HTTPS GET operations for server version, nodes, namespaces, pods, events, Deployments, StatefulSets, DaemonSets and PVCs. Deterministic diagnostics derive findings from those live read-only objects and expose truncation when bounded list results are incomplete. The Next.js Kubernetes operations page consumes the tenant-scoped registry and these live APIs; it renders no synthetic cluster data and displays DISCONNECTED when the credential bundle is absent. It verifies the configured CA, requires a bearer token from a tenant-hashed owner-only or dedicated-fsGroup-readable mounted JSON secret bundle, disables redirects, caps response sizes and returns truncation metadata. PostgreSQL stores only `credential_ref`; API payloads cannot submit kubeconfig or bearer tokens. The cluster registry is tenant-scoped and append-only except for disable. The adapter has no create/update/patch/delete methods and is not an executor. A live cluster is DISCONNECTED until an operator provisions the matching secret bundle and read-only ServiceAccount.

## Policy engine boundary

ABAC rules are tenant-scoped and may constrain subject roles, project, environment, cluster, resource kind/name and required resource labels. Explicit deny wins over any allow; matching allows use priority; no matching allow denies by default. Only `ops_admin` may create, list or disable policy rules. Policy records cannot be edited or deleted; disabling preserves history. The policy preview endpoint accepts caller-supplied resource attributes and therefore returns `advisory_only=true`, `trusted_resource_context=false` and `execution_authorized=false`. It must never be used as an execution authorization decision. A deterministic L0–L3 task risk classifier exists; L3 requires trusted allowlist, rollback verification and single-resource scope verification, and still does not enable execution.

## Approval boundary

Change tasks may create a tenant-scoped approval request. The requester cannot approve their own request; only `ops_approver` or `ops_admin` may decide it, and an approval expires after 30 minutes. Approval records are immutable after decision and cannot be deleted. The API explicitly returns `execution_status: not_executed`; approval is not execution authorization by itself. The current approval binds to the immutable task-intent digest. Admin revocation is recorded in a separate append-only ledger and does not mutate the original approval decision. Before any future execution, the connector must produce a canonical resolved plan/resource digest, bind approval to that digest and revalidate policy immediately before execution.

## Audit ledger

Audit events are tenant-scoped and hash chained. New events persist the exact canonical payload used to calculate the SHA-256 hash, allowing the verifier to recompute hashes despite database timestamp precision. The admin-only export API uses an `after_id` cursor; the verifier streams a tenant chain and reports linkage separately from full hash validity. Historical rows created before canonical payload retention are explicitly marked unverifiable while their previous-hash linkage is still checked. External WORM storage, retention policy, key separation and an independently held trust anchor remain required for production tamper resistance.

Authenticated API requests first append a tenant-scoped audit intent before the handler is allowed to proceed. The outcome is appended after the response. Events are serialized per tenant and SHA-256 chained to the prior event; PostgreSQL rejects UPDATE/DELETE. This is tamper-evident application audit, not a substitute for external WORM storage, key separation, retention controls or independent chain verification.

## Security invariants

1. No arbitrary shell or Kubernetes write endpoint is exposed.
2. Task APIs require explicit role permissions; viewer roles cannot create or cancel tasks.
2. No cloud credential is accepted in task payloads.
3. Task descriptions and parameters are untrusted input.
4. A2A delegation must never expand the caller's permissions.
5. Production writes require policy authorization, approval/explicit policy, isolated identity, audit and post-execution verification.
6. A sandbox is not a substitute for production IAM/RBAC or network boundaries.
